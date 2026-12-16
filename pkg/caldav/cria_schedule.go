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
	"strconv"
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

// criaDue is the DUE line: a date for an all-day task, in the schedule's
// time zone, and upstream's date-time otherwise.
func criaDue(t *Todo, due time.Time) string {
	if t.Cria != nil && !t.Cria.HasTime {
		return "\nDUE;VALUE=DATE:" + due.In(t.Cria.Location).Format("20060102")
	}
	return "\nDUE:" + makeCalDavTimeFromTimeStamp(due)
}

// criaParsed is what a VTODO says about the schedule.
type criaParsed struct {
	// rule is the RRULE's value, empty without one.
	rule string
	// hasDue is true with a DUE, dueIsDate when it is a date without a time.
	hasDue, dueIsDate bool
}

func criaParse(task map[string]ics.IANAProperty) criaParsed {
	due, hasDue := task["DUE"]
	return criaParsed{
		rule:      task["RRULE"].Value,
		hasDue:    hasDue && due.Value != "",
		dueIsDate: len(due.Value) == len("20060102"),
	}
}

// criaRenderedRule is the RRULE value a task is written with: Cria's rule,
// or else upstream's repeat as upstream has always written it, or empty.
func criaRenderedRule(t *Todo, dates TodoDates) string {
	if rule := criaRule(t); rule != "" {
		return rule
	}
	if !dates.Repeats {
		return ""
	}
	if t.RepeatMode == models.TaskRepeatModeMonth {
		return "FREQ=MONTHLY;BYMONTHDAY=" + t.DueDate.Format("02") // Day of the month
	}
	freq, interval := getRruleFromInterval(t.RepeatAfter)
	return "FREQ=" + freq + ";INTERVAL=" + strconv.FormatInt(interval, 10)
}

// criaBeforeReplace runs before a PUT's values replace the stored task's. It
// returns the RRULE the client was last given, to tell a changed rule from
// one sent back untouched.
//
// It also settles an all-day DUE. The parser reads a date as midnight in the
// server's time zone; an all-day task's day is in its schedule's zone. And
// an all-day task sent back with the same date keeps its stored time, so a
// PUT that changes nothing changes nothing.
func criaBeforeReplace(stored *models.Task, parsed *ParsedTodo) (renderedRule string) {
	todo := taskTodo(stored)
	renderedRule = criaRenderedRule(todo, todoDates(todo))
	if !parsed.cria.dueIsDate || parsed.unreadable.due || parsed.DueDate.IsZero() {
		return renderedRule
	}
	loc := config.GetTimeZone()
	if stored.CriaSchedule != nil {
		loc = stored.CriaSchedule.Location
	}
	year, month, day := parsed.DueDate.In(config.GetTimeZone()).Date()
	parsed.DueDate = time.Date(year, month, day, 0, 0, 0, 0, loc)
	if stored.CriaSchedule != nil && !stored.CriaSchedule.HasTime && !stored.DueDate.IsZero() {
		y, m, d := stored.DueDate.In(loc).Date()
		if y == year && m == month && d == day {
			parsed.DueDate = stored.DueDate
		}
	}
	return renderedRule
}

// criaStoreSchedule runs after a PUT's task is stored, in the same
// transaction. It saves what the VTODO says about the schedule:
//
//   - A DUE with a time makes the task timed; a DUE date makes it all-day.
//   - An RRULE that differs from renderedRule, the one the client was last
//     given, becomes the task's rule. Sent back untouched it changes nothing,
//     which also leaves upstream's own repeat alone.
//   - No RRULE removes a Cria rule: a PUT replaces what was written.
//
// A rule Cria doesn't support (hourly, BYHOUR) is not stored. The PUT still
// succeeds and the old rule stays: refusing would leave the client retrying
// the same object forever, and its next read shows what the server kept.
func criaStoreSchedule(s *xorm.Session, a web.Auth, task *models.Task, parsed criaParsed, dueReadable bool, renderedRule string) error {
	// Nothing about the schedule in the VTODO, and none written to the
	// client before: the common case for a task that doesn't repeat.
	saysTime := parsed.hasDue && dueReadable
	if !saysTime && parsed.rule == "" && renderedRule == "" {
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
		if hasTime := !parsed.dueIsDate; !exists || stored.HasTime != hasTime {
			withTime.HasTime = hasTime
			timeChanged = true
		}
	}
	withRule := withTime
	ruleChanged := false
	// Compared in one normal form: a client may reorder a rule's parts.
	if rule := schedule.NormalRule(parsed.rule); rule != schedule.NormalRule(renderedRule) && rule != schedule.NormalRule(stored.Rule) {
		withRule.Rule = rule
		ruleChanged = true
	}

	var taskUpdated time.Time
	saved := false
	if ruleChanged {
		taskUpdated, err = schedule.SaveTouching(s, a, &withRule)
		var invalid *schedule.ErrInvalidRule
		switch {
		case err == nil:
			saved = true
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
	}
	// Saving the schedule moved the task's updated time, which the rendered
	// object and so its ETag carry.
	if !taskUpdated.IsZero() {
		task.Updated = taskUpdated
	}
	// The stored schedule may differ from the one the task was read with:
	// saved just now, or counted down by a completion.
	return models.CriaLoadSchedules(s, task)
}

// criaWithSchedules attaches stored schedules to tasks CalDAV has just read,
// for writing them out. It wraps a call that returns tasks and an error.
func criaWithSchedules(s *xorm.Session) func([]*models.Task, error) ([]*models.Task, error) {
	return func(tasks []*models.Task, err error) ([]*models.Task, error) {
		if err != nil {
			return nil, err
		}
		return tasks, models.CriaLoadSchedules(s, tasks...)
	}
}
