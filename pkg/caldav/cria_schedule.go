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

package caldav

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web"

	ics "github.com/arran4/golang-ical"
	"xorm.io/xorm"
)

// Cria's schedule over CalDAV. A task's recurrence rule is written as RRULE
// and read back from a PUT, and an all-day due date is DUE;VALUE=DATE both
// ways. A task without a stored schedule is written as upstream writes it.

// criaRule is the task's Cria recurrence rule, or empty.
func criaRule(t *Todo) string {
	if t.Cria == nil {
		return ""
	}
	return t.Cria.Rule
}

// criaAllDay is true for a task that is due on a day: stored as all-day, and
// with a due date. "All-day" is about the due date; a task without one keeps
// the time of its start, which is also what its DURATION counts from. A task
// with a due date is never written with a DURATION (TodoDates.Duration), so
// a date-only DTSTART never stands next to one.
//
// A task that still repeats by upstream's interval in other than whole days
// (every six hours) is written with its time whatever its schedule says: the
// repeat counts on from that time, and RFC 5545 has no hourly rule on a date.
func criaAllDay(t *Todo) bool {
	return t.Cria != nil && !t.Cria.HasTime && t.DueDate.Unix() > 0 && !criaRepeatsWithinADay(t)
}

const criaDay = 24 * 60 * 60 // seconds, as upstream's repeat_after counts

func criaRepeatsWithinADay(t *Todo) bool {
	return criaRule(t) == "" && t.RepeatMode != models.TaskRepeatModeMonth && t.RepeatAfter%criaDay != 0
}

// criaDate is a DUE or DTSTART line: a date for an all-day task, in the
// schedule's time zone, and upstream's date-time otherwise. Both lines follow
// the task, because RFC 5545 wants DUE and DTSTART to be of one type.
func criaDate(t *Todo, name string, at time.Time) string {
	if criaAllDay(t) {
		return "\n" + name + ";VALUE=DATE:" + at.In(t.Cria.Location).Format(criaDateFormat)
	}
	return "\n" + name + ":" + makeCalDavTimeFromTimeStamp(at)
}

const criaDateFormat = "20060102"

// criaParsed is what a VTODO says about the schedule.
type criaParsed struct {
	// rule is the RRULE's value, empty without one.
	rule string
	// hasDue is true with a DUE, dueIsDate when it is a date without a time.
	hasDue, dueIsDate bool
	// startIsDate is true when DTSTART is a date without a time.
	startIsDate bool
}

func criaParse(task map[string]ics.IANAProperty) criaParsed {
	due, hasDue := task["DUE"]
	return criaParsed{
		rule:        task["RRULE"].Value,
		hasDue:      hasDue && due.Value != "",
		dueIsDate:   len(due.Value) == len(criaDateFormat),
		startIsDate: len(task["DTSTART"].Value) == len(criaDateFormat),
	}
}

// criaWrittenRule is the task's Cria rule as it is written, or empty: for an
// all-day task its UNTIL is a date.
func criaWrittenRule(t *Todo) string {
	rule := criaRule(t)
	if rule != "" && criaAllDay(t) {
		return criaUntilAsDate(rule, t.Cria.Location)
	}
	return rule
}

var criaUntil = regexp.MustCompile(`UNTIL=(\d{8}T\d{6}Z)`)

// criaUntilAsDate writes a rule's UNTIL as a date in loc, for an all-day
// task: RFC 5545 wants UNTIL to be of the same type as the task's dates. For
// such a task UNTIL names a last day, so nothing is lost.
func criaUntilAsDate(rule string, loc *time.Location) string {
	return criaUntil.ReplaceAllStringFunc(rule, func(until string) string {
		at, err := time.Parse("20060102T150405Z", strings.TrimPrefix(until, "UNTIL="))
		if err != nil {
			return until
		}
		return "UNTIL=" + at.In(loc).Format(criaDateFormat)
	})
}

// criaBeforeReplace runs before a PUT's values replace the stored task's. It
// returns what criaStoreSchedule needs of the task as it was: above all the
// RRULE the client was last given, to tell a changed rule from one sent back
// untouched. It changes nothing.
func criaBeforeReplace(stored *models.Task, parsed *ParsedTodo) criaBefore {
	before := criaBefore{
		dueWasADate: criaAllDay(taskTodo(stored)),
		// Compared here, not after the update: completing a repeating task
		// moves its due date on.
		dueUnchanged: parsed.DueDate.Equal(stored.DueDate),
		hadSchedule:  stored.CriaSchedule != nil,
	}
	if parsed.cria.rule == "" {
		return before // nothing to compare a rule with
	}
	// The rule is read back from the task as it is written, so that upstream's
	// way of writing its own repeat is not repeated here.
	written, err := ParseTaskFromVTODO(RenderTask(stored))
	if err != nil {
		// Without it, a rule sent back untouched can't be told from a new one.
		log.Errorf("[CALDAV] Not reading the RRULE of a PUT for task %d: could not read back the stored task: %s", stored.ID, err)
		before.ruleUnknown = true
		return before
	}
	before.renderedRule = written.cria.rule
	return before
}

// criaBefore is what criaBeforeReplace keeps of the stored task for
// criaStoreSchedule. The task's update replaces the whole task with a fresh
// copy from the database, which carries no schedule.
type criaBefore struct {
	// renderedRule is the RRULE the client was last given, Cria's or
	// upstream's, or empty.
	renderedRule string
	// ruleUnknown is true when renderedRule could not be worked out.
	ruleUnknown bool
	// dueWasADate is true when the stored due date was written as a date
	// without a time, dueUnchanged when the PUT's DUE is the stored one.
	dueWasADate, dueUnchanged bool
	// hadSchedule is true when the task had a stored schedule.
	hadSchedule bool
}

// criaSettleDates runs before a PUT's values replace the stored task's. It
// settles the DUE and DTSTART the parser read as dates without a time (see
// criaSettleDate), changing parsed.
func criaSettleDates(stored *models.Task, parsed *ParsedTodo) {
	if parsed.cria.dueIsDate && !parsed.unreadable.due {
		parsed.DueDate = criaSettleDate(stored, parsed.DueDate, stored.DueDate)
	}
	if parsed.cria.startIsDate && !parsed.unreadable.start {
		parsed.StartDate = criaSettleDate(stored, parsed.StartDate, stored.StartDate)
	}
}

// criaSettleDate turns a date the parser read into the time to store. The
// parser reads a date as midnight in the server's time zone; an all-day
// task's day is in its schedule's zone. And an all-day task sent back with
// the date it was written with keeps its stored time, so a PUT that changes
// nothing leaves the task's dates as they were.
func criaSettleDate(stored *models.Task, parsed, storedAt time.Time) time.Time {
	if parsed.IsZero() {
		return parsed
	}
	loc := config.GetTimeZone()
	if stored.CriaSchedule != nil {
		loc = stored.CriaSchedule.Location
	}
	year, month, day := parsed.In(config.GetTimeZone()).Date()
	if stored.CriaSchedule != nil && !stored.CriaSchedule.HasTime && !storedAt.IsZero() {
		if y, m, d := storedAt.In(loc).Date(); y == year && m == month && d == day {
			return storedAt
		}
	}
	return time.Date(year, month, day, 0, 0, 0, 0, loc)
}

// criaStoreSchedule runs after a PUT's task is stored, in the same
// transaction. It saves what the VTODO says about the schedule:
//
//   - A DUE with a time makes the task timed; a DUE date makes it all-day.
//     Some all-day tasks are written with their time: one without a stored
//     schedule, as upstream writes it, and one with an hourly upstream repeat
//     (criaAllDay). Such a DUE sent back as written says nothing new and
//     stores nothing: only a date, or another time, does.
//   - An RRULE that differs from before.renderedRule, the one the client was last
//     given, becomes the task's rule. Sent back untouched it changes nothing,
//     which also leaves upstream's own repeat alone.
//   - No RRULE changes nothing. Many clients complete a task by sending
//     back little more than its STATUS, so a missing RRULE can't be read as
//     "remove the repeat": that would end every repeating task such a client
//     checks off. Upstream keeps its own repeat for the same reason. A repeat
//     is removed in Cria itself.
//
// A rule Cria doesn't support (hourly, BYHOUR) is not stored. The PUT still
// succeeds and the old rule stays: refusing would leave the client retrying
// the same object forever, and its next read shows what the server kept.
func criaStoreSchedule(s *xorm.Session, a web.Auth, task *models.Task, parsed criaParsed, dueReadable bool, before criaBefore) error {
	// Nothing about the schedule in the VTODO and none stored: the common
	// case. With one stored it is read below even when the VTODO says nothing,
	// because the task no longer carries it, and a completion may have counted
	// its rule down.
	saysTime := parsed.hasDue && dueReadable
	if !saysTime && parsed.rule == "" && !before.hadSchedule {
		task.CriaSchedule = nil
		return nil
	}
	stored, exists, err := schedule.Find(s, task.ID)
	if err != nil {
		return err
	}

	// What the VTODO asks for: the time and the rule, each only when it says
	// something new.
	withTime := *stored
	timeChanged := false
	if saysTime {
		withTime.HasTime = !parsed.dueIsDate
		switch {
		case exists && stored.HasTime == withTime.HasTime:
		case withTime.HasTime && !before.dueWasADate:
			// An all-day task that was written with its time.
			timeChanged = !before.dueUnchanged
		default:
			timeChanged = true
		}
	}
	withRule := withTime
	ruleChanged := false
	// Compared in one normal form, read in the schedule's time zone: a client
	// may reorder a rule's parts, and a local UNTIL means a moment there.
	loc := stored.Location()
	if rule := schedule.NormalRule(parsed.rule, loc); rule != "" && !before.ruleUnknown && rule != schedule.NormalRule(before.renderedRule, loc) && rule != schedule.NormalRule(stored.Rule, loc) {
		// As the client wrote it: the save reads and checks it.
		withRule.Rule = parsed.rule
		ruleChanged = true
	}

	// now is the schedule as stored, which may differ from the one the task
	// was read with: saved below, or counted down by a completion.
	now := stored
	var taskUpdated time.Time
	saved := false
	if ruleChanged {
		taskUpdated, err = schedule.SaveTouching(s, a, &withRule)
		var invalid *schedule.ErrInvalidRule
		switch {
		case err == nil:
			now, saved = &withRule, true
		case errors.As(err, &invalid):
			log.Warningf("[CALDAV] Keeping the stored rule of task %d: the client's RRULE is not supported: %s", task.ID, invalid.Reason)
		default:
			return err
		}
	}
	if !saved && timeChanged {
		if taskUpdated, err = schedule.SaveTouching(s, a, &withTime); err != nil {
			return err
		}
		now, saved = &withTime, true
	}
	// Saving the schedule moved the task's updated time, which the rendered
	// object and so its ETag carry.
	if !taskUpdated.IsZero() {
		task.Updated = taskUpdated
	}
	task.CriaSchedule = nil
	if exists || saved {
		task.CriaSchedule = schedule.OnTask(now)
	}
	if now.Rule != "" {
		// Saving a rule cleared upstream's repeat in the database.
		task.RepeatAfter, task.RepeatMode = 0, models.TaskRepeatModeDefault
	}
	return nil
}

// criaWithSchedules attaches stored schedules to tasks CalDAV has just read,
// for writing them out. It wraps a call that returns tasks and an error, so
// each place upstream reads tasks changes by one line and keeps its shape.
func criaWithSchedules(s *xorm.Session) func([]*models.Task, error) ([]*models.Task, error) {
	return func(tasks []*models.Task, err error) ([]*models.Task, error) {
		if err != nil {
			return nil, err
		}
		return tasks, schedule.Attach(s, tasks...)
	}
}

// criaAttachSchedules is schedule.Attach for upstream's files here, which
// don't import Cria's packages.
func criaAttachSchedules(s *xorm.Session, tasks []*models.Task) error {
	return schedule.Attach(s, tasks...)
}
