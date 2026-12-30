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

// Job is one piece of work in the queue.
type Job struct {
	ID int64 `xorm:"bigint autoincr not null pk"`
	// Kind names what is to be done, and Subject what it is to be done
	// about: a task's id, for most. There is one job of a kind about a thing.
	Kind    string `xorm:"varchar(50) not null unique(job)"`
	Subject int64  `xorm:"bigint not null unique(job)"`
	// Tries is how often it failed.
	Tries int `xorm:"int not null default 0"`
	// NextTry is when it may be done: at once, or later after a failure.
	NextTry time.Time `xorm:"not null index"`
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
// quiet time. Any other error counts as a try: the job is tried again
// later, MaxTries times in all.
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
	jobs := make([]*Job, 0, len(subjects))
	for _, subject := range subjects {
		if !seen[subject] {
			seen[subject] = true
			jobs = append(jobs, &Job{Kind: kind, Subject: subject, NextTry: now})
		}
	}
	// A few hundred at a time: a database takes only so many values in one statement.
	for part := range slices.Chunk(jobs, atOnce) {
		ids := make([]int64, 0, len(part))
		for _, job := range part {
			ids = append(ids, job.Subject)
		}
		if _, err := s.Where("kind = ?", kind).In("subject", ids).Delete(&Job{}); err != nil {
			return err
		}
		if _, err := s.Insert(&part); err != nil {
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

// workTime is how long one run works the queue at most: the next run goes on.
const workTime = 50 * time.Second

// Work does the jobs that are due, one after another, the oldest first,
// for as long as no person asks the model. It runs every minute; a second
// run at the same time does nothing.
func Work() {
	if !Enabled() || !working.CompareAndSwap(false, true) {
		return
	}
	defer working.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), workTime)
	defer cancel()
	for ctx.Err() == nil && ai.Quiet() {
		job, err := next(time.Now())
		if err != nil {
			log.Errorf("[Cria background] Reading the queue: %s", err)
			return
		}
		if job == nil || !do(ctx, job) {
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

// do does one job and says whether the run goes on to the next.
func do(ctx context.Context, job *Job) (goOn bool) {
	handler := handlerOf(job.Kind)
	if handler == nil {
		// A kind of an older or a newer version: nothing here does it.
		log.Warningf("[Cria background] No handler for a job of kind %s: it is removed", job.Kind)
		return finish(job) == nil
	}
	err := handler(ctx, job.Subject)
	var unavailable *ai.ErrUnavailable
	var notConfigured *ai.ErrNotConfigured
	switch {
	case err == nil:
		return finish(job) == nil
	case errors.Is(err, ai.ErrNotQuiet), errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil, errors.As(err, &notConfigured):
		// A person asked, the run's time is up or the model was turned
		// off meanwhile: the job is as it was.
		return false
	case errors.As(err, &unavailable):
		// The model gives no answer: the next job would get none either.
		log.Errorf("[Cria background] Job %d of kind %s got no answer from the model", job.ID, job.Kind)
		_ = failed(job)
		return false
	default:
		log.Errorf("[Cria background] Job %d of kind %s about %d: %s", job.ID, job.Kind, job.Subject, err)
		return failed(job) == nil
	}
}

// finish takes a job that is done out of the queue: unless it was added
// anew meanwhile, which is another row.
func finish(job *Job) error {
	err := cria.InWriteSession(func(s *xorm.Session) error {
		_, err := s.ID(job.ID).Delete(&Job{})
		return err
	})
	if err != nil {
		log.Errorf("[Cria background] Removing job %d: %s", job.ID, err)
	}
	return err
}

// failed counts a try, and sets when the next one is or gives the job up.
func failed(job *Job) error {
	err := cria.InWriteSession(func(s *xorm.Session) error {
		tries := job.Tries + 1
		if tries >= MaxTries {
			log.Errorf("[Cria background] Job %d of kind %s about %d failed %d times: it is given up", job.ID, job.Kind, job.Subject, tries)
			_, err := s.ID(job.ID).Delete(&Job{})
			return err
		}
		_, err := s.ID(job.ID).Cols("tries", "next_try").Update(&Job{Tries: tries, NextTry: time.Now().Add(retryAfter[min(tries, len(retryAfter))-1])})
		return err
	})
	if err != nil {
		log.Errorf("[Cria background] Counting a try of job %d: %s", job.ID, err)
	}
	return err
}

// Waiting is how many jobs of a kind are in the queue.
func Waiting(s *xorm.Session, kind string) (int64, error) {
	return s.Where("kind = ?", kind).Count(&Job{})
}
