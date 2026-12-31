// Cria: Built on Vikunja.
// Copyright 2026-present Cria contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

// Package background is a queue of work for the language model that nobody
// waits for: an estimate for every task, say. A job is of a kind and about
// one thing, by its id. The queue is worked one job at a time, only while
// no person has asked the model for a while (ai.QuietTime), and a job
// that is being done is dropped the moment a person asks: it stays in the
// queue and is done later.
//
// Nothing a job is about is written to the log but its kind and id.
package background

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

// keyDisabled turns the queue off, see docs/cria/config.md.
const keyDisabled = config.Key("cria.ai.background.disabled")

const (
	// MaxTries is how often a job is tried before it is given up.
	MaxTries = 3
	// maxKind is the most characters of a kind's name.
	maxKind = 50
	// atOnce is how many jobs one statement adds or removes.
	atOnce = 500
)

// retryAfter is how long a job that failed waits for its next try, by how
// often it has been tried.
var retryAfter = []time.Duration{5 * time.Minute, time.Hour}

// Job is one piece of work in the queue. There is one row of a kind about
// a thing, but for two changes of the thing at the very same time, which
// may leave two: no unique key holds them apart, so that a change can't
// fail on another's row. The newest is the job then, and the older ones
// go when it is looked at.
type Job struct {
	ID int64 `xorm:"bigint autoincr not null pk"`
	// Kind names what is to be done, and Subject what it is to be done
	// about: a task's id, for most.
	Kind    string `xorm:"varchar(50) not null index(job)"`
	Subject int64  `xorm:"bigint not null index(job)"`
	// Tries is how often it failed.
	Tries int `xorm:"int not null default 0"`
	// NextTry is when it may be done: at once, or later after a failure.
	NextTry time.Time `xorm:"not null index"`
	// Added counts how often it started anew: a job that did while it
	// was being done is not done with.
	Added   int64     `xorm:"bigint not null default 0"`
	Created time.Time `xorm:"created not null"`
}

// TableName is the table's name.
func (*Job) TableName() string { return "cria_ai_jobs" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261230180000",
		Description: "Create cria_ai_jobs",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Job{}) //nolint:forbidigo // brand-new table
		},
	}})

	db.AddCriaTable(&Job{})

	models.AddCriaCron("* * * * *", Work)
}

// Handler does a job of its kind about a thing. Its questions to the model
// are asked with ai.Request.Background, so that they give way to people.
//
// Without an error the job is done, and so it is when the thing is gone.
// An error that is ai.ErrNotQuiet leaves the job as it is, for the next
// quiet time, and so does a model that can't be reached. Any other error
// counts as a try, also a model that doesn't answer in time: the job is
// tried again later, MaxTries times in all.
// The error's text is not logged: it may say what the job is about.
type Handler func(ctx context.Context, subject int64) error

var (
	mu       sync.Mutex
	handlers = map[string]Handler{}
)

// Register names the handler of a kind of job. Call it from an init()
// function. A kind's name is kept in the database: don't change it.
func Register(kind string, handler Handler) {
	if kind == "" || len(kind) > maxKind || handler == nil {
		panic("background: a kind needs a name of at most 50 characters and a handler")
	}
	mu.Lock()
	defer mu.Unlock()
	if _, has := handlers[kind]; has {
		panic("background: the kind " + kind + " is registered twice")
	}
	handlers[kind] = handler
}

func handlerOf(kind string) Handler {
	mu.Lock()
	defer mu.Unlock()
	return handlers[kind]
}

// Enabled says whether the queue is worked: there is a model, and the
// queue isn't turned off.
func Enabled() bool { return ai.Enabled() && !keyDisabled.GetBool() }

// Add puts jobs of a kind in the queue, one about each thing, in the
// transaction of s. A job that is there already starts anew: what it is
// about has changed. Without a model, or with the queue turned off,
// nothing is added: nothing would ever do it.
func Add(s *xorm.Session, kind string, subjects ...int64) error {
	if !Enabled() || len(subjects) == 0 {
		return nil
	}
	now := time.Now()
	seen := make(map[int64]bool, len(subjects))
	once := make([]int64, 0, len(subjects))
	for _, subject := range subjects {
		if !seen[subject] {
			seen[subject] = true
			once = append(once, subject)
		}
	}
	// A few hundred at a time: a database takes only so many values in one statement.
	for part := range slices.Chunk(once, atOnce) {
		// The jobs that are there start anew, and only the others are
		// added: the table has a row for each thing, not for each change.
		there := s.Where("kind = ?", kind).In("subject", part)
		if _, err := there.Incr("added").Cols("tries", "next_try").Update(&Job{NextTry: now}); err != nil {
			return err
		}
		var has []int64
		if err := s.Table(&Job{}).Where("kind = ?", kind).In("subject", part).Cols("subject").Find(&has); err != nil {
			return err
		}
		known := make(map[int64]bool, len(has))
		for _, subject := range has {
			known[subject] = true
		}
		jobs := make([]*Job, 0, len(part))
		for _, subject := range part {
			if !known[subject] {
				jobs = append(jobs, &Job{Kind: kind, Subject: subject, NextTry: now})
			}
		}
		if len(jobs) == 0 {
			continue
		}
		if _, err := s.Insert(&jobs); err != nil {
			return err
		}
	}
	return nil
}

// Remove takes the jobs of a kind about some things out of the queue, in
// the transaction of s: for things that are gone.
func Remove(s *xorm.Session, kind string, subjects ...int64) error {
	if len(subjects) == 0 {
		return nil
	}
	for part := range slices.Chunk(subjects, atOnce) {
		if _, err := s.Where("kind = ?", kind).In("subject", part).Delete(&Job{}); err != nil {
			return err
		}
	}
	return nil
}

var working atomic.Bool

const (
	// workTime is how long one run starts jobs for: the next run goes on.
	workTime = 50 * time.Second
	// spareTime is what a job has over the time the model may take for
	// one answer, for its reading and writing.
	spareTime = time.Minute
	// leastJobTime is the least a job has, however short the model's time.
	leastJobTime = 5 * time.Minute
)

// jobTime is how long one job may take. It is the job's own time, not
// what is left of the run's: a model that has to be loaded first takes
// longer than a run, and a job cut short every minute would hold up all
// the others for good. It is more than the model has for an answer, so
// that a model that is too slow is told by the model's time running out.
func jobTime() time.Duration { return max(leastJobTime, ai.Timeout()+spareTime) }

// Work does the jobs that are due, one after another, the oldest first,
// for as long as no person asks the model. It runs every minute; a second
// run at the same time does nothing, and a run starts no job after
// workTime.
func Work() {
	if !Enabled() || !working.CompareAndSwap(false, true) {
		return
	}
	defer working.Store(false)
	started := time.Now()
	if started.Before(down.until) {
		return
	}
	for time.Since(started) < workTime && ai.Quiet() {
		job, err := next(time.Now())
		if err != nil {
			log.Errorf("[Cria background] Reading the queue: %s", err)
			return
		}
		if job == nil || !do(job) {
			return
		}
	}
}

// next is the job to do now: the one that has been due the longest.
func next(now time.Time) (*Job, error) {
	s := db.NewReadSession()
	defer s.Close()
	// The time is compared here, not by the database: how a time is stored
	// depends on the database and its time zone.
	job := &Job{}
	has, err := s.Asc("next_try", "id").Get(job)
	if err != nil || !has || job.NextTry.After(now) {
		return nil, err
	}
	return job, nil
}

// slow is set while the model's last answer to the queue didn't come in time.
var slow atomic.Bool

// down is how the queue waits for a model that can't be reached: longer
// each time, from a few minutes to an hour, and with one line in the log
// for the whole of it. Only a run reads and writes it, one at a time.
var down struct {
	// wait is how long the queue last waited, or 0 while the model answers.
	wait time.Duration
	// until is when the model is asked again.
	until time.Time
}

const (
	firstWait = 5 * time.Minute
	mostWait  = time.Hour
)

// unreachable has the queue wait before it asks a model again that
// couldn't be reached.
func unreachable() {
	if down.wait == 0 {
		log.Errorf("[Cria background] The model can't be reached or doesn't answer: the queue waits until it does")
	}
	down.wait = min(max(2*down.wait, firstWait), mostWait)
	down.until = time.Now().Add(down.wait)
}

// newest makes a job the one row of its kind about its thing: the newest,
// which is how the thing was last changed, without the older ones.
func newest(job *Job) (*Job, error) {
	latest := &Job{}
	err := cria.InWriteSession(func(s *xorm.Session) error {
		has, err := s.Where("kind = ? AND subject = ?", job.Kind, job.Subject).Desc("id").Get(latest)
		if err != nil {
			return err
		}
		if !has {
			// Removed since it was read.
			latest = nil
			return nil
		}
		_, err = s.Where("kind = ? AND subject = ? AND id < ?", job.Kind, job.Subject, latest.ID).Delete(&Job{})
		return err
	})
	return latest, err
}

// do does one job and says whether the run goes on to the next.
func do(job *Job) (goOn bool) {
	job, err := newest(job)
	if err != nil {
		log.Errorf("[Cria background] Reading the queue: %s", err)
		return false
	}
	if job == nil {
		return true
	}
	handler := handlerOf(job.Kind)
	if handler == nil {
		// A kind of an older or a newer version: nothing here does it.
		log.Warningf("[Cria background] No handler for a job of kind %s: it is removed", job.Kind)
		return finish(job) == nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), jobTime())
	err = handler(ctx, job.Subject)
	cancel()
	var unavailable *ai.ErrUnavailable
	var notConfigured *ai.ErrNotConfigured
	// Out of time: the model's for an answer, or the job's own.
	late := errors.As(err, &unavailable) && unavailable.Slow || errors.Is(err, context.DeadlineExceeded)
	// Only an answer and a missing one say how the model is doing: a
	// person who asks in between doesn't.
	was := slow.Load()
	if err == nil || late {
		slow.Store(late)
	}
	// Whatever else came of it, the model server was there.
	if !errors.Is(err, ai.ErrNotQuiet) && !isUnreachable(err) && !late {
		down.wait = 0
	}
	switch {
	case err == nil:
		return finish(job) == nil
	case errors.Is(err, ai.ErrNotQuiet), errors.As(err, &notConfigured):
		// A person asked, or the model was turned off meanwhile: the job
		// is as it was.
		return false
	case late:
		// The model was asked and its time ran out. That may be this
		// job's doing, which asks more than the model does in the time:
		// it counts as a try, or the job would hold up the others for
		// good. It may as well be a server that says nothing, and then
		// the next job gets no answer either: a second time in a row
		// counts for nothing, or a stall would give up job after job.
		// Either way the job waits, so that another is asked about next,
		// and the run ends here.
		if was {
			// The server is there and says nothing: the queue waits for
			// it as for one that can't be reached.
			unreachable()
			_ = later(job, job.Tries)
		} else {
			log.Errorf("[Cria background] Job %d of kind %s about %d got no answer in time", job.ID, job.Kind, job.Subject)
			_ = failed(job)
		}
		return false
	case isUnreachable(err):
		// The model can't be reached. That is not the job's doing and no
		// try of it: an hour without the model would give up one job
		// after another. The next would get no answer either.
		unreachable()
		return false
	default:
		// The job's own failure, also where the model failed at what this
		// job asked or wrote on past its limit. Only the kind and the ids
		// are logged: the error may say what the job is about.
		log.Errorf("[Cria background] Job %d of kind %s about %d failed", job.ID, job.Kind, job.Subject)
		return failed(job) == nil
	}
}

// remove takes a job out of the queue and says whether it was there:
// unless it was added again meanwhile, which started it anew.
func remove(job *Job) (removed bool, err error) {
	err = cria.InWriteSession(func(s *xorm.Session) error {
		rows, err := s.Where("id = ? AND added = ?", job.ID, job.Added).Delete(&Job{})
		removed = rows > 0
		return err
	})
	if err != nil {
		log.Errorf("[Cria background] Removing job %d: %s", job.ID, err)
	}
	return removed, err
}

// finish takes a job that is done out of the queue.
func finish(job *Job) error {
	_, err := remove(job)
	return err
}

// failed counts a try, and sets when the next one is or gives the job up.
func failed(job *Job) error {
	tries := job.Tries + 1
	if tries < MaxTries {
		return later(job, tries)
	}
	removed, err := remove(job)
	if removed {
		log.Errorf("[Cria background] Job %d of kind %s about %d failed %d times: it is given up", job.ID, job.Kind, job.Subject, tries)
	}
	return err
}

// later has a job wait for its next try, with so many tries counted.
func later(job *Job, tries int) error {
	wait := retryAfter[min(max(tries, 1), len(retryAfter))-1]
	err := cria.InWriteSession(func(s *xorm.Session) error {
		// Not one that was added again meanwhile: that one started anew.
		_, err := s.Where("id = ? AND added = ?", job.ID, job.Added).Cols("tries", "next_try").Update(&Job{Tries: tries, NextTry: time.Now().Add(wait)})
		return err
	})
	if err != nil {
		log.Errorf("[Cria background] Setting the next try of job %d: %s", job.ID, err)
	}
	return err
}

// isUnreachable says whether an error is the model server's not being
// there: not its failing at what it was asked, and not its being slow.
func isUnreachable(err error) bool {
	var unavailable *ai.ErrUnavailable
	return errors.As(err, &unavailable) && !unavailable.Failed && !unavailable.Cut && !unavailable.Slow
}
