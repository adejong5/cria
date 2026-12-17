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

package taskevents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/builder"
	"xorm.io/xorm"
)

const (
	// DefaultLength is how long the event of a task without an end date is.
	DefaultLength = 30 * time.Minute
	// DoneMark begins the title of the event of a task that is done.
	DoneMark = "✓ "
	// MaxTries is how often in a row a write is tried before it waits for
	// the task's next change.
	MaxTries = 12

	// How much of a task's description an event carries, in characters.
	maxDescription = 4000
	// syncTime bounds the work for one task, workTime one run of Work.
	syncTime = time.Minute
	workTime = 50 * time.Second
	// How many events one run of Work takes up, and how many tasks a new
	// link queues.
	workAtOnce    = 200
	enqueueAtOnce = 500
	// How many pages of that size a new link reads at most, to get past
	// the tasks of its last day or so.
	enqueuePages = 4
	// The longest wait between two tries.
	maxWait = 6 * time.Hour
)

// One Sync for a task at a time in this process, so that an older state of
// the task is never written after a newer one.
var locks = struct {
	sync.Mutex
	of map[int64]*taskLock
}{of: map[int64]*taskLock{}}

type taskLock struct {
	sync.Mutex
	users int
}

func lock(taskID int64) (unlock func()) {
	locks.Lock()
	l := locks.of[taskID]
	if l == nil {
		l = &taskLock{}
		locks.of[taskID] = l
	}
	l.users++
	locks.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		locks.Lock()
		if l.users--; l.users == 0 {
			delete(locks.of, taskID)
		}
		locks.Unlock()
	}
}

// state is what Sync reads of a task.
type state struct {
	// nil for a task that is gone or in the trash.
	task     *models.Task
	schedule *schedule.Schedule
	rows     []*Event
	// Whether the task's creator may still read it: its event is in
	// their calendar.
	readable bool
	// The task's other assignees who have a link and may read the task,
	// and the links of them and of its creator.
	assignees []int64
	links     map[int64]*google.Link
}

func load(taskID int64) (*state, error) {
	s := db.NewReadSession()
	defer s.Close()

	st := &state{}
	task := &models.Task{}
	has, err := s.Where("id = ?", taskID).Get(task)
	if err != nil {
		return nil, err
	}
	if err := s.Where("task_id = ?", taskID).Asc("id").Find(&st.rows); err != nil {
		return nil, err
	}
	if !has {
		return st, nil
	}
	st.task = task
	if st.schedule, _, err = schedule.Find(s, taskID); err != nil {
		return nil, err
	}
	// Most tasks have no time and no event: nothing more to read for them.
	if len(st.rows) == 0 && (!st.schedule.HasTime || task.DueDate.IsZero()) {
		return st, nil
	}
	if st.readable, err = mayRead(s, task.CreatedByID, task); err != nil {
		return nil, err
	}
	var assigned []int64
	if err := s.Table(&models.TaskAssginee{}).Where("task_id = ?", taskID).Cols("user_id").Find(&assigned); err != nil {
		return nil, err
	}
	if st.links, err = google.Links(s, append([]int64{task.CreatedByID}, assigned...)); err != nil {
		return nil, err
	}
	// Of those with a link, only who may read the task: a task that moves
	// to another project keeps its assignees.
	for _, userID := range assigned {
		if st.links[userID] == nil || userID == task.CreatedByID {
			continue
		}
		reads, err := mayRead(s, userID, task)
		if err != nil {
			return nil, err
		}
		if reads {
			st.assignees = append(st.assignees, userID)
		}
	}
	return st, nil
}

// mayRead is whether the user may read the task now. Its creator or an
// assignee may not after leaving its project, or after the task moved to
// one they can't see.
func mayRead(s *xorm.Session, userID int64, task *models.Task) (bool, error) {
	readable, err := models.CriaReadableProjects(s, &user.User{ID: userID}, []int64{task.ProjectID})
	return readable[task.ProjectID], err
}

// wanted is whether the task is one that has an event: it has a due date
// with a time, and its creator, whose calendar the event is in, may read
// it.
func wanted(task *models.Task, sch *schedule.Schedule, creatorReads bool) bool {
	return task != nil && sch.HasTime && !task.DueDate.IsZero() && creatorReads
}

// Sync makes Google match the task: it makes, changes or removes the
// task's event in its creator's primary calendar, and marks the event of a
// repeating task's finished occurrence as done. It reads the task as it is
// now, so it can run at any time and any number of times. It fails only
// when the database does; what Google didn't take is noted on the event
// and tried again by Work.
func Sync(ctx context.Context, taskID int64) error {
	if !google.Enabled() {
		return nil
	}
	defer lock(taskID)()
	err := syncTask(ctx, taskID)
	if errors.Is(err, errChanged) {
		// The row is marked for Work, which starts over from how it is.
		return nil
	}
	return err
}

func syncTask(ctx context.Context, taskID int64) error {

	st, err := load(taskID)
	if err != nil {
		return err
	}
	task := st.task
	var current *Event
	for _, row := range st.rows {
		switch {
		case row.Past:
			err = finish(ctx, row, st)
		case current == nil:
			current = row
		default: // never more than one follows the task; a second goes
			err = remove(ctx, row)
		}
		if err != nil {
			return err
		}
	}

	// A repeating task that was completed is open again, with a later
	// done_at: its event stays for what was done, and the next occurrence
	// gets its own.
	if current != nil && task != nil && !task.Done && !task.DoneAt.IsZero() && task.DoneAt.Unix() > current.Occurrence.Unix() {
		current.Past = true
		if err := finish(ctx, current, st); err != nil {
			return err
		}
		current = nil
	}

	if !wanted(task, st.schedule, st.readable) {
		if current != nil {
			return remove(ctx, current)
		}
		return nil
	}
	if current != nil && current.UserID != task.CreatedByID {
		if err := remove(ctx, current); err != nil {
			return err
		}
		current = nil
	}
	owner := st.links[task.CreatedByID]
	if current == nil {
		// No event for a task that is done already, or without a calendar
		// to put it in.
		if task.Done || owner == nil {
			return nil
		}
		if current, err = ensure(task); err != nil || current == nil {
			return err
		}
	}
	switch {
	case owner == nil:
		// The creator unlinked: the event stays at Google as it is.
		return settle(current, FailureNotLinked)
	case owner.NeedsRelink:
		return settle(current, FailureNeedsRelink)
	}
	return write(ctx, current, st)
}

// ensure returns the event that follows the task, made if there is none.
// Nothing is written to Google yet. nil for a task that is gone by now.
func ensure(task *models.Task) (*Event, error) {
	id, err := google.NewEventID()
	if err != nil {
		return nil, err
	}
	s, err := db.NewWriteSession()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	// One at a time for a task, also across servers.
	if _, err := cria.LockTask(s, task.ID); err != nil {
		if models.IsErrTaskDoesNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	row := &Event{}
	has, err := s.Where("task_id = ? AND past = ?", task.ID, false).Asc("id").Get(row)
	if err != nil {
		return nil, err
	}
	if has {
		return row, s.Commit()
	}
	row = &Event{
		TaskID:     task.ID,
		UserID:     task.CreatedByID,
		CalendarID: PrimaryCalendar,
		EventID:    id,
		Occurrence: task.DoneAt,
		Pending:    true,
		NextTry:    time.Now(),
	}
	if _, err := s.Insert(row); err != nil {
		return nil, err
	}
	return row, s.Commit()
}

// eventOf is the event a task should have.
func eventOf(row *Event, st *state) *google.OwnEvent {
	task := st.task
	e := &google.OwnEvent{
		ID:       row.EventID,
		Title:    task.Title,
		Start:    task.DueDate,
		End:      task.EndDate,
		TimeZone: st.schedule.Timezone,
		TaskID:   task.ID,
	}
	if task.Done {
		e.Title = DoneMark + e.Title
	}
	if !e.End.After(e.Start) {
		e.End = e.Start.Add(DefaultLength)
	}
	var parts []string
	if text := cria.PlainText(task.Description); text != "" {
		if runes := []rune(text); len(runes) > maxDescription {
			text = string(runes[:maxDescription-1]) + "…"
		}
		// Google reads a description as HTML: the text is to stay text.
		parts = append(parts, html.EscapeString(text))
	}
	if base := google.PublicURL(); base != "" {
		parts = append(parts, base+"tasks/"+strconv.FormatInt(task.ID, 10))
	}
	e.Description = strings.Join(parts, "\n\n")
	return e
}

// invitees are the addresses of the task's assignees with a linked Google
// account, without the creator's own, in order.
func invitees(st *state) []string {
	out := []string{}
	own := ""
	if owner := st.links[st.task.CreatedByID]; owner != nil {
		own = strings.ToLower(owner.Email)
	}
	for _, userID := range st.assignees {
		link := st.links[userID]
		if userID == st.task.CreatedByID || link == nil {
			continue
		}
		if email := strings.ToLower(link.Email); email != "" && email != own && !slices.Contains(out, email) {
			out = append(out, email)
		}
	}
	slices.Sort(out)
	return out
}

// sumOf is a hash of what an event says, whatever its id.
func sumOf(e *google.OwnEvent, invite []string) (string, error) {
	said := *e
	said.ID, said.Quiet = "", false
	plain, err := json.Marshal(struct {
		Event  google.OwnEvent
		Invite []string
	}{said, invite})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(plain)
	return hex.EncodeToString(sum[:]), nil
}

// write makes the event at Google what the task says, if it isn't.
func write(ctx context.Context, row *Event, st *state) error {
	want := eventOf(row, st)
	invite := invitees(st)
	sum, err := sumOf(want, invite)
	if err != nil {
		return err
	}
	if row.Made && row.Sum == sum && row.LastError == "" {
		if !row.Pending {
			return nil
		}
		row.Pending = false
		return store(row)
	}
	// The same without the mark of a done task: when only that changed,
	// the guests are not mailed.
	unmarked := *want
	unmarked.Title = st.task.Title
	plain, err := sumOf(&unmarked, invite)
	if err != nil {
		return err
	}
	want.Quiet = row.Made && row.Plain == plain
	// Tries are counted for one state of the task: a new one starts over.
	if row.Tried != sum {
		row.Tried, row.Tries = sum, 0
	}

	insert := func() (*google.Written, error) {
		return google.InsertEvent(ctx, row.UserID, want, invite)
	}
	// With a new id: Google keeps the id of a deleted event taken.
	insertAnew := func() (*google.Written, error) {
		id, err := google.NewEventID()
		if err != nil {
			return nil, err
		}
		row.EventID, row.Made, row.Invited = id, false, ""
		if err := store(row); err != nil {
			return nil, err
		}
		want.ID = id
		return insert()
	}
	// Who Cria invited is kept as marks of their addresses, not the
	// addresses: enough to take them off the guests again.
	was := strings.Fields(row.Invited)
	marks := make([]string, 0, len(invite))
	for _, email := range invite {
		mark, err := google.AddressMark(email)
		if err != nil {
			return err
		}
		marks = append(marks, mark)
	}
	update := func(invites bool) (*google.Written, error) {
		var guests *google.GuestChange
		if invites {
			guests = &google.GuestChange{Invite: invite, Leave: func(email string) bool {
				mark, err := google.AddressMark(email)
				return err == nil && slices.Contains(was, mark) && !slices.Contains(marks, mark)
			}}
		}
		written, err := google.UpdateEvent(ctx, row.UserID, want, guests)
		if errors.Is(err, google.ErrEventGone) {
			// Not in this calendar: another account is linked now.
			return insertAnew()
		}
		return written, err
	}

	var written *google.Written
	if row.Made {
		written, err = update(!slices.Equal(was, marks))
	} else {
		written, err = insert()
		if errors.Is(err, google.ErrEventExists) {
			// Made by a try whose answer never came.
			written, err = update(true)
		}
	}
	if errors.Is(err, errChanged) {
		return err // not a failed write: the row is looked at again
	}
	if err != nil {
		return failed(row, err)
	}
	row.Made, row.Sum, row.Plain, row.Invited = true, sum, plain, strings.Join(marks, " ")
	row.Etag, row.Link = written.Etag, written.Link
	row.Synced = time.Now()
	row.Pending, row.Tries, row.LastError = false, 0, ""
	return store(row)
}

// finish marks the event of a finished occurrence as done at Google. After
// that Cria forgets the event: it stays in the calendar as a record. The
// title is written only for a task its creator may still read.
func finish(ctx context.Context, row *Event, st *state) error {
	if !maybeMade(row) || st.task == nil || !st.readable {
		return drop(row)
	}
	err := google.RetitleEvent(ctx, row.UserID, row.EventID, DoneMark+st.task.Title)
	if err == nil || errors.Is(err, google.ErrEventGone) || notLinked(err) {
		return drop(row)
	}
	return failed(row, err)
}

// remove deletes the event at Google, and then the row.
func remove(ctx context.Context, row *Event) error {
	if maybeMade(row) {
		// Without a link there is nothing to delete with: the event stays
		// at Google. With one that is to be made again, the row waits for
		// that.
		if err := google.DeleteEvent(ctx, row.UserID, row.EventID); err != nil && !notLinked(err) {
			return failed(row, err)
		}
	}
	return drop(row)
}

// maybeMade is whether Google may have the row's event: it said so, or a
// try to make it failed, and may have failed only to answer.
func maybeMade(row *Event) bool {
	return row.Made || row.Tries > 0 || row.LastError != ""
}

func notLinked(err error) bool {
	var is *google.ErrNotLinked
	return errors.As(err, &is)
}

// failed notes on the row that a write didn't work, and when to try again.
func failed(row *Event, err error) error {
	var unreachable *google.ErrUnreachable
	var noLink *google.ErrNotLinked
	var needsRelink *google.ErrNeedsRelink
	again := true
	switch {
	case errors.As(err, &unreachable):
		row.LastError = FailureUnreachable
	case errors.As(err, &noLink):
		row.LastError, again = FailureNotLinked, false
	case errors.As(err, &needsRelink):
		row.LastError, again = FailureNeedsRelink, false
	default:
		log.Errorf("[Cria task events] Task %d: %s", row.TaskID, err)
		row.LastError = FailureInternal
	}
	row.Tries++
	// A minute, then twice as long each time, up to maxWait.
	wait := maxWait
	if doublings := row.Tries - 1; doublings < 16 {
		wait = min(time.Minute<<doublings, maxWait)
	}
	row.Pending = again && row.Tries < MaxTries
	row.NextTry = time.Now().Add(wait)
	return store(row)
}

// settle notes on the row why nothing is written for now, without a try.
func settle(row *Event, failure string) error {
	if !row.Pending && row.LastError == failure {
		return nil
	}
	row.Pending, row.LastError = false, failure
	return store(row)
}

// errChanged is store's error for a row that changed since it was read.
var errChanged = errors.New("the event's row changed since it was read")

// store saves the row as Sync made it, unless it changed since Sync read
// it: a new link or the task's deletion marked it meanwhile. Then nothing
// is stored over that, the row is marked for Work, and errChanged ends the
// Sync. What Sync wrote to Google by then is written again, to the same
// event.
func store(row *Event) error {
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()
	// The row's own count moves only when it is stored: a row that lost
	// stays behind, and can't be stored later either.
	next := *row
	next.Rev++
	stored, err := s.Where("id = ? AND rev = ?", row.ID, row.Rev).AllCols().Update(&next)
	if err != nil {
		return err
	}
	if stored == 0 {
		if err := queue(s.Where("id = ?", row.ID)); err != nil {
			return err
		}
		if err := s.Commit(); err != nil {
			return err
		}
		return errChanged
	}
	if err := s.Commit(); err != nil {
		return err
	}
	row.Rev, row.Updated = next.Rev, next.Updated
	return nil
}

func drop(row *Event) error {
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()
	if _, err := s.ID(row.ID).Delete(&Event{}); err != nil {
		return err
	}
	return s.Commit()
}

var working atomic.Bool

// Work syncs the tasks whose events have something to write: what failed
// before and is due for another try, and what a new link queued. It runs
// every minute; a second run at the same time does nothing.
func Work() {
	if !google.Enabled() || !working.CompareAndSwap(false, true) {
		return
	}
	defer working.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), workTime)
	defer cancel()

	// Times are compared here, not by the database: how a time is stored
	// depends on the database and its time zone.
	s := db.NewReadSession()
	var waiting []*Event
	err := s.Where("pending = ?", true).Asc("next_try").Limit(workAtOnce).Cols("task_id", "next_try").Find(&waiting)
	s.Close()
	if err != nil {
		log.Errorf("[Cria task events] Reading what to write: %s", err)
		return
	}
	now := time.Now()
	done := map[int64]bool{}
	for _, row := range waiting {
		if ctx.Err() != nil || row.NextTry.After(now) {
			return // the rest is due later still
		}
		taskID := row.TaskID
		if done[taskID] {
			continue
		}
		done[taskID] = true
		// Its own time, so that the end of this run is not taken for
		// Google failing.
		taskCtx, cancel := context.WithTimeout(context.Background(), syncTime)
		err := Sync(taskCtx, taskID)
		cancel()
		if err != nil {
			log.Errorf("[Cria task events] Task %d: %s", taskID, err)
		}
	}
}

// enqueue marks what a user's new link changes, for Work: their own events
// are written again (the link may be to another account), the events of
// tasks they are assigned to invite them, and their open timed tasks from
// now on get events, the soonest first.
func enqueue(userID int64, now time.Time) error {
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()

	// Also what waits to be marked done or deleted.
	if _, err := s.Where("user_id = ?", userID).Incr("rev").
		Cols("pending", "next_try", "tries", "last_error", "sum").
		Update(&Event{Pending: true, NextTry: now}); err != nil {
		return err
	}
	assigned := builder.Select("task_id").From("task_assignees").Where(builder.Eq{"user_id": userID})
	if err := queue(s.Where("past = ?", false).And(builder.In("task_id", assigned))); err != nil {
		return err
	}

	// By due date, the soonest first. The database leaves out what is
	// clearly over: a day's margin, because how it stores a time depends
	// on the database and its time zone (see Work). The exact line is
	// drawn here.
	has := builder.Select("task_id").From((&Event{}).TableName()).Where(builder.Eq{"past": false})
	over := now.UTC().Add(-24 * time.Hour).Format("2006-01-02 15:04:05")
	var coming []*models.Task
	for page := 0; page < enqueuePages && len(coming) < enqueueAtOnce; page++ {
		var tasks []*models.Task
		err = s.Table("tasks").
			Join("INNER", "cria_task_schedules", "cria_task_schedules.task_id = tasks.id").
			Where("tasks.created_by_id = ? AND tasks.done = ? AND cria_task_schedules.has_time = ?", userID, false, true).
			And("tasks.due_date >= ?", over).
			And(builder.NotIn("tasks.id", has)).
			Asc("tasks.due_date", "tasks.id").Limit(enqueueAtOnce, page*enqueueAtOnce).
			Cols("tasks.id", "tasks.project_id", "tasks.due_date", "tasks.done_at").Find(&tasks)
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if !task.DueDate.Before(now) && len(coming) < enqueueAtOnce {
				coming = append(coming, task)
			}
		}
		if len(tasks) < enqueueAtOnce {
			break
		}
	}
	// Only tasks the user may still read.
	var projects []int64
	for _, task := range coming {
		if !slices.Contains(projects, task.ProjectID) {
			projects = append(projects, task.ProjectID)
		}
	}
	readable, err := models.CriaReadableProjects(s, &user.User{ID: userID}, projects)
	if err != nil {
		return err
	}
	var rows []*Event
	for _, task := range coming {
		if !readable[task.ProjectID] {
			continue
		}
		id, err := google.NewEventID()
		if err != nil {
			return err
		}
		rows = append(rows, &Event{TaskID: task.ID, UserID: userID, CalendarID: PrimaryCalendar, EventID: id, Occurrence: task.DoneAt, Pending: true, NextTry: now})
	}
	if len(rows) > 0 {
		if _, err := s.Insert(&rows); err != nil {
			return err
		}
	}
	return s.Commit()
}

// Status is what a task's readers see of its event.
type Status struct {
	State  string    `json:"state" enum:"none,unlinked,pending,failed,synced" doc:"\"none\": the task has no event: it has no due date with a time, it was done or due before it could get one, or its creator can no longer read it. \"unlinked\": the task has a time, but its creator has no working Google link, so nothing is written; an event made before stays as it was. \"pending\": the event is about to be written. \"failed\": the last write didn't work; it is tried again for about a day, and at the task's next change. \"synced\": the event is as the task says. Only the task's creator is told \"unlinked\" and \"failed\": everyone else gets \"none\" and \"pending\" for them. That a task has an event, and when it was last written, is told to everyone who can read the task."`
	UserID int64     `json:"user_id" doc:"The task's creator: the event is in their Google calendar."`
	Link   string    `json:"link" doc:"The event in Google Calendar's web UI. Only for the task's creator; empty for everyone else and without an event."`
	Synced time.Time `json:"synced" doc:"When the event was last written. Zero value before the first time."`
}

// States of a task's event.
const (
	StateNone     = "none"
	StateUnlinked = "unlinked"
	StatePending  = "pending"
	StateFailed   = "failed"
	StateSynced   = "synced"
)

// StatusOf reads how the task's event stands, for the given reader.
// Permissions are the caller's to check.
func StatusOf(s *xorm.Session, task *models.Task, readerID int64) (*Status, error) {
	status := &Status{State: StateNone, UserID: task.CreatedByID}
	if !google.Enabled() {
		return status, nil
	}
	sch, _, err := schedule.Find(s, task.ID)
	if err != nil {
		return nil, err
	}
	row := &Event{}
	has, err := s.Where("task_id = ? AND past = ?", task.ID, false).Asc("id").Get(row)
	if err != nil {
		return nil, err
	}
	links, err := google.Links(s, []int64{task.CreatedByID})
	if err != nil {
		return nil, err
	}
	link := links[task.CreatedByID]
	readable, err := mayRead(s, task.CreatedByID, task)
	if err != nil {
		return nil, err
	}
	wants := wanted(task, sch, readable)
	switch {
	case !has && (!wants || task.Done):
	case link == nil || link.NeedsRelink:
		status.State = StateUnlinked
	case !has:
		// One is on its way only for a task that changed since the
		// link: what a new link queues has a row.
		if task.Updated.After(link.LinkedAt) {
			status.State = StatePending
		}
	case row.LastError != "":
		status.State = StateFailed
	case row.Pending || !row.Made:
		status.State = StatePending
	default:
		status.State = StateSynced
	}
	// How the creator's link stands, and whether Google takes their
	// writes, is theirs to know.
	if readerID != task.CreatedByID {
		switch status.State {
		case StateUnlinked:
			status.State = StateNone
		case StateFailed:
			status.State = StatePending
		}
	}
	if has && row.Made {
		status.Synced = row.Synced
		if readerID == row.UserID {
			status.Link = row.Link
		}
	}
	return status, nil
}
