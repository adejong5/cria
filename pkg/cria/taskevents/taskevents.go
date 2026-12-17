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

// Package taskevents keeps a Google Calendar event for each task with a
// time: in the calendar of the task's creator, with the other assignees
// invited. It goes one way, from the task to the event.
package taskevents

import (
	"context"
	"encoding/json"
	"time"

	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"

	"github.com/ThreeDotsLabs/watermill/message"
	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// Event is the Google event of a task: the one that follows the task, or
// (Past) one of an earlier occurrence of a repeating task, kept until it is
// marked done at Google.
type Event struct {
	ID     int64 `xorm:"bigint autoincr not null pk"`
	TaskID int64 `xorm:"bigint not null index"`
	// Whose calendar the event is in: the task's creator.
	UserID     int64  `xorm:"bigint not null index"`
	CalendarID string `xorm:"varchar(255) not null"`
	// Chosen here, so that making the event twice makes it once.
	EventID string `xorm:"varchar(64) not null"`
	Etag    string `xorm:"varchar(255) not null default ''"`
	Link    string `xorm:"varchar(512) not null default ''"`
	// Whether Google has the event.
	Made bool `xorm:"bool not null default false"`
	Past bool `xorm:"bool not null default false"`
	// The task's done_at when the event was first wanted: a repeating task
	// that was completed since has a later one, and is at its next
	// occurrence.
	Occurrence time.Time `xorm:"datetime null"`
	// Marks (google.AddressMark) of the addresses Cria invited, separated
	// by spaces: enough to take those guests off again, without keeping
	// their addresses.
	Invited string `xorm:"text null"`
	// A hash of what was last written, to write only changes; the same
	// without the mark of a done task, to tell a change of only that; and
	// of what was last tried, to count the tries of one state.
	Sum   string `xorm:"varchar(64) not null default ''"`
	Plain string `xorm:"varchar(64) not null default ''"`
	Tried string `xorm:"varchar(64) not null default ''"`
	// Whether there is something to write, when to try (again), how often
	// it failed in a row and how, see the Failure constants.
	Pending   bool      `xorm:"bool not null default false index(pending_next_try)"`
	NextTry   time.Time `xorm:"datetime null index(pending_next_try)"`
	Tries     int       `xorm:"int not null default 0"`
	LastError string    `xorm:"varchar(50) not null default ''"`
	Synced    time.Time `xorm:"datetime null"`
	// Counts the row's changes, so that one made from an older reading
	// of the row is not stored over a newer one.
	Rev int `xorm:"int not null default 0"`

	Created time.Time `xorm:"created not null"`
	Updated time.Time `xorm:"updated not null"`
}

func (*Event) TableName() string { return "cria_task_events" }

// PrimaryCalendar is Google's name for an account's own calendar.
const PrimaryCalendar = "primary"

// How a write failed, in Event.LastError.
const (
	FailureUnreachable = "unreachable"
	FailureNeedsRelink = "needs_relink"
	FailureNotLinked   = "not_linked"
	FailureInternal    = "internal"
)

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261217150000",
		Description: "Create cria_task_events",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Event{}) //nolint:forbidigo // brand-new table
		},
	}})

	db.AddCriaTestTable((&Event{}).TableName())

	for _, name := range []string{
		(&models.TaskCreatedEvent{}).Name(),
		(&models.TaskUpdatedEvent{}).Name(),
		(&models.TaskDeletedEvent{}).Name(),
		(&models.TaskRestoredEvent{}).Name(),
		(&models.TaskPurgedEvent{}).Name(),
		// A change of assignees comes as a task update too, but for
		// the one below.
		(&AssigneesSetEvent{}).Name(),
		(&schedule.ChangedEvent{}).Name(),
		(&google.LinkedEvent{}).Name(),
	} {
		events.RegisterListener(name, &Listener{On: name})
	}

	models.AddCriaTaskHooks(models.CriaTaskHooks{
		// However a task goes for good, with an event or without: its
		// event is to be removed.
		Purged: func(s *xorm.Session, taskID int64) error {
			return queue(s.Where("task_id = ?", taskID))
		},
		AssigneesSet: func(s *xorm.Session, taskID int64) error {
			events.DispatchOnCommit(s, &AssigneesSetEvent{TaskID: taskID})
			return nil
		},
	})
	// A deleted user's link is revoked: their events stay at Google, and
	// nothing more is written to them.
	models.AddCriaUserDeleted(func(s *xorm.Session, userID int64) error {
		_, err := s.Where("user_id = ?", userID).Delete(&Event{})
		return err
	})
	// Someone whose link goes is no longer invited: the events that
	// invited their address are written again.
	google.OnUnlinking(func(s *xorm.Session, userID int64, email string) error {
		// Without the server's key there are no marks to find, and
		// nothing to hold up the unlinking for.
		mark, err := google.AddressMark(email)
		if err != nil || email == "" {
			return nil //nolint:nilerr // see above
		}
		// Only among the events of tasks they are assigned to, found by
		// index: the marks have none, and the table is everyone's. An
		// event of a task they were taken off is written again for that
		// already, and loses the guest then.
		assigned := builder.Select("task_id").From("task_assignees").Where(builder.Eq{"user_id": userID})
		return queue(s.Where("past = ?", false).And(builder.In("task_id", assigned)).And(builder.Like{"invited", mark}))
	})
	models.AddCriaCron("* * * * *", Work)
}

// AssigneesSetEvent tells that a task's assignees were replaced as a
// whole: upstream sends no event when that only removes some.
type AssigneesSetEvent struct {
	TaskID int64 `json:"task_id"`
}

// Name defines the name for AssigneesSetEvent
func (*AssigneesSetEvent) Name() string { return "cria.task.assignees.set" }

// Listener syncs a task's event when the task, its assignees or its
// schedule changed. It runs on upstream's event queue, so Google never
// slows down or fails a save.
type Listener struct {
	// The name of the event it listens to.
	On string
}

// Name defines the name for the listener
func (l *Listener) Name() string { return "cria.taskevents." + l.On }

// Handle is executed when a task changed, or a user linked a Google
// account. A write that Google didn't take is not an error here: it is
// noted on the event, and Work tries again.
func (l *Listener) Handle(msg *message.Message) error {
	if !google.Enabled() {
		return nil
	}
	var event struct {
		Task *struct {
			ID int64 `json:"id"`
		} `json:"task"`
		TaskID int64 `json:"task_id"`
		UserID int64 `json:"user_id"`
	}
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return err
	}
	if l.On == (&google.LinkedEvent{}).Name() {
		// Their timed tasks get events, and events of tasks they are
		// assigned to invite them. Work writes them, within a minute.
		return enqueue(event.UserID, time.Now())
	}
	taskID := event.TaskID
	if event.Task != nil {
		taskID = event.Task.ID
	}
	if taskID == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), syncTime)
	defer cancel()
	return Sync(ctx, taskID)
}

// queue marks the events of a query for Work, to be written again now.
func queue(events *xorm.Session) error {
	_, err := events.Incr("rev").Cols("pending", "next_try").Update(&Event{Pending: true, NextTry: time.Now()})
	return err
}
