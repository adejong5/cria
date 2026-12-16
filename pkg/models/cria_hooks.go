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

package models

import (
	"time"

	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

// Cria's hooks into the task lifecycle. pkg/cria registers them, so upstream's
// code never imports Cria's; each call site in an upstream file is one line
// marked // cria: and listed in CRIA.md.

// CriaOccurrence is the next occurrence of a task repeated by a Cria rule.
type CriaOccurrence struct {
	// The task's new due date.
	Next time.Time
	// The time that moves to Next: the old due date, or the completion time
	// for a task without one. Start, end and reminders move by the same amount.
	From time.Time
}

// CriaTaskHooks are functions pkg/cria runs at points in a task's life. Any may be nil.
type CriaTaskHooks struct {
	// NextOccurrence runs, in the update's transaction, when an open task is
	// marked done. hasRule is false when the task has no Cria recurrence.
	// With a rule, a nil next means the rule has run out: the task completes.
	NextOccurrence func(s *xorm.Session, task *Task, now time.Time) (hasRule bool, next *CriaOccurrence, err error)
	// Duplicated runs after tasks are duplicated: old task id to new task id.
	Duplicated func(s *xorm.Session, newTaskIDs map[int64]int64) error
	// Purged runs when a task is deleted for good, before its row goes.
	Purged func(s *xorm.Session, taskID int64) error
	// Schedules sets Task.CriaSchedule on the tasks that have a stored
	// schedule. It runs when CriaLoadSchedules is called.
	Schedules func(s *xorm.Session, tasks map[int64]*Task) error
}

// CriaTaskSchedule is what a task's stored Cria schedule says about its
// dates, for code that shows a task without asking pkg/cria/schedule: CalDAV.
type CriaTaskSchedule struct {
	// HasTime is false for an all-day due date.
	HasTime bool
	// Rule is the RFC 5545 recurrence rule, or empty.
	Rule string
	// Location is the time zone the rule and the all-day date are read in.
	Location *time.Location
}

// CriaLoadSchedules sets CriaSchedule on tasks: nil without a stored
// schedule. Only code that needs the schedule calls it (CalDAV), so other
// task reads don't pay for the query.
func CriaLoadSchedules(s *xorm.Session, tasks ...*Task) error {
	if len(tasks) == 0 {
		return nil
	}
	byID := make(map[int64]*Task, len(tasks))
	for _, task := range tasks {
		task.CriaSchedule = nil
		byID[task.ID] = task
	}
	for _, hooks := range criaTaskHooks {
		if hooks.Schedules == nil {
			continue
		}
		if err := hooks.Schedules(s, byID); err != nil {
			return err
		}
	}
	return nil
}

var criaTaskHooks []CriaTaskHooks

// AddCriaTaskHooks registers hooks. Call it only from an init() function.
func AddCriaTaskHooks(h CriaTaskHooks) {
	criaTaskHooks = append(criaTaskHooks, h)
}

var criaTestSetups []func(x *xorm.Engine) error

// AddCriaTestSetup registers a function SetupTests runs once on the test
// database after creating upstream's tables. pkg/migration uses it to add
// Cria's tables, so any test binary that links Cria's code has them. Call it
// only from an init() function.
func AddCriaTestSetup(f func(x *xorm.Engine) error) {
	criaTestSetups = append(criaTestSetups, f)
}

// criaRepeat is set on a task while an update repeats it by a Cria rule.
type criaRepeat struct {
	CriaOccurrence
}

// criaPrepareRepeat runs before an update decides how to treat a done task.
// A Cria rule replaces upstream's repeat_after/repeat_mode, which are cleared.
func criaPrepareRepeat(s *xorm.Session, old, t *Task) error {
	if old.Done || !t.Done {
		return nil
	}
	for _, h := range criaTaskHooks {
		if h.NextOccurrence == nil {
			continue
		}
		hasRule, next, err := h.NextOccurrence(s, old, time.Now())
		if err != nil {
			return err
		}
		if !hasRule {
			continue
		}
		old.RepeatAfter, old.RepeatMode = 0, TaskRepeatModeDefault
		t.RepeatAfter, t.RepeatMode = 0, TaskRepeatModeDefault
		if next != nil {
			r := &criaRepeat{CriaOccurrence: *next}
			old.cria, t.cria = r, r
		}
		return nil
	}
	return nil
}

// criaPrepareRepeatOnDone is criaPrepareRepeat for callers that hold only the
// task itself, already marked done, like a move into a Kanban done bucket.
func criaPrepareRepeatOnDone(s *xorm.Session, t *Task) error {
	old := *t
	old.Done = false
	return criaPrepareRepeat(s, &old, t)
}

// apply moves t to the next occurrence and reopens it, as upstream's
// setTaskDates* do for its own repeat modes.
func (r *criaRepeat) apply(old, t *Task) {
	t.DueDate = r.Next
	t.Reminders = old.Reminders
	for _, reminder := range t.Reminders {
		if !reminder.Reminder.IsZero() {
			reminder.Reminder = shiftTime(reminder.Reminder, r.From, r.Next)
		}
	}
	if !old.StartDate.IsZero() {
		t.StartDate = shiftTime(old.StartDate, r.From, r.Next)
	}
	if !old.EndDate.IsZero() {
		t.EndDate = shiftTime(old.EndDate, r.From, r.Next)
	}
	t.Done = false
}

// criaTasksDuplicated runs the Duplicated hooks: old task id to new task id.
func criaTasksDuplicated(s *xorm.Session, newTaskIDs map[int64]int64) error {
	for _, h := range criaTaskHooks {
		if h.Duplicated == nil {
			continue
		}
		if err := h.Duplicated(s, newTaskIDs); err != nil {
			return err
		}
	}
	return nil
}

func criaTaskPurged(s *xorm.Session, taskID int64) error {
	for _, h := range criaTaskHooks {
		if h.Purged == nil {
			continue
		}
		if err := h.Purged(s, taskID); err != nil {
			return err
		}
	}
	return nil
}

// CriaReadableProjects reports which of the given projects a can read. It is
// the batch form of Project.CanRead and runs the same check, so the two can't
// disagree. A project that doesn't exist, or is in the trash, is not readable.
func CriaReadableProjects(s *xorm.Session, a web.Auth, projectIDs []int64) (map[int64]bool, error) {
	permissions, err := checkReadPermissionsForProjects(s, a, projectIDs)
	if IsErrProjectDoesNotExist(err) {
		// The batch check fails as a whole when one project is gone, so ask
		// for each on its own. Rare: a task normally goes with its project.
		readable := make(map[int64]bool, len(projectIDs))
		for _, id := range projectIDs {
			one, err := checkReadPermissionsForProjects(s, a, []int64{id})
			if IsErrProjectDoesNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			readable[id] = one[id] != nil && one[id].canRead
		}
		return readable, nil
	}
	if err != nil {
		return nil, err
	}
	readable := make(map[int64]bool, len(permissions))
	for id, permission := range permissions {
		readable[id] = permission.canRead
	}
	return readable, nil
}
