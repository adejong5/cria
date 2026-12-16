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

package schedule

import (
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// Where a repeating task's next occurrence is counted from.
const (
	// RepeatFromDue: the next occurrence after the old due date, skipping any
	// missed while the task was overdue.
	RepeatFromDue = "due"
	// RepeatFromCompletion: the next occurrence counted from when the task was
	// done, like Todoist's "every!".
	RepeatFromCompletion = "completion"
)

// ParseRule validates an RFC 5545 RRULE ("FREQ=WEEKLY;BYDAY=MO,TH", with or
// without "RRULE:") and returns it normalised. The time of day always comes
// from the task's due date, so sub-daily frequencies and BYHOUR, BYMINUTE and
// BYSECOND are refused, and so is DTSTART. An UNTIL without a zone is read in
// loc and stored in UTC.
//
// anchor is the date the rule will count from: the task's due date, or now for
// a task without one. A rule that never produces a date from there is refused.
func ParseRule(rule string, loc *time.Location, anchor time.Time) (string, error) {
	rule = strings.TrimPrefix(strings.TrimSpace(rule), "RRULE:")
	if strings.ContainsAny(rule, "\r\n") || strings.Contains(rule, "DTSTART") {
		return "", &ErrInvalidRule{Reason: "only a single RRULE line is allowed, without DTSTART"}
	}
	opt, err := rrule.StrToROptionInLocation(rule, loc)
	if err != nil {
		return "", &ErrInvalidRule{Reason: err.Error()}
	}
	if opt.Freq > rrule.DAILY {
		return "", &ErrInvalidRule{Reason: "repeating more often than daily is not supported"}
	}
	if len(opt.Byhour) > 0 || len(opt.Byminute) > 0 || len(opt.Bysecond) > 0 {
		return "", &ErrInvalidRule{Reason: "BYHOUR, BYMINUTE and BYSECOND are not supported: the time comes from the due date"}
	}
	if opt.Count < 0 || opt.Interval < 0 {
		return "", &ErrInvalidRule{Reason: "COUNT and INTERVAL must be positive"}
	}
	if _, err := rrule.NewRRule(*opt); err != nil {
		return "", &ErrInvalidRule{Reason: err.Error()}
	}
	if !producesADate(*opt, anchor.In(loc)) {
		return "", &ErrInvalidRule{Reason: "the rule never produces a date from the task's due date"}
	}
	return opt.RRuleString(), nil
}

// The check below searches from this year: early enough that 400 years fit
// before rrule-go's MAXYEAR (9999), where its search stops.
const patternCheckYear = 9199

// producesADate reports whether the rule ever produces a date counting from
// anchor. A rule that can't (February 30th, or every 12th month in January
// counted from March) would make each completion search the calendar to the
// library's last year and then leave the task done without saying why.
//
// The search is kept short by moving anchor forward a multiple of 400 years,
// close to that last year. The calendar repeats exactly every 400 years,
// weekdays included, so the rule behaves the same there, and a rule that
// produces nothing within 400 years never does. The rule's own UNTIL and COUNT
// are left out: a rule that has run out is fine, it just completes the task.
func producesADate(opt rrule.ROption, anchor time.Time) bool {
	if cycles := (patternCheckYear - anchor.Year() + 399) / 400; cycles > 0 {
		anchor = anchor.AddDate(400*cycles, 0, 0)
	}
	opt.Count, opt.Dtstart, opt.Until = 0, anchor, anchor.AddDate(400, 0, 0)
	r, err := rrule.NewRRule(opt)
	if err != nil {
		return false
	}
	return !r.After(anchor, true).IsZero()
}

// Occurrence is the result of completing a repeating task.
type Occurrence struct {
	// Next is the new due date. Zero when the rule has run out.
	Next time.Time
	// Rule is the rule to store from now on: COUNT counts down by one per
	// completion, so the remaining count stays right whichever way the task
	// repeats.
	Rule string
}

// Next works out the occurrence after due for a task done at now.
//
// The rule is evaluated in loc, so a 9:00 task stays at 9:00 across a DST
// change. For an all-day task (hasTime false) only dates count: the next
// occurrence is after the due date and no earlier than today, so an overdue
// daily task comes back today. Without a due date the task counts from now.
func Next(rule, repeatFrom string, hasTime bool, loc *time.Location, due, now time.Time) (Occurrence, error) {
	opt, err := rrule.StrToROptionInLocation(rule, loc)
	if err != nil {
		return Occurrence{}, &ErrInvalidRule{Reason: err.Error()}
	}

	remaining := opt.Count
	if remaining == 1 {
		return Occurrence{}, nil // this was the last one
	}
	opt.Count = 0 // counted here, not by the rule's start
	stored := *opt
	if remaining > 1 {
		stored.Count = remaining - 1
	}

	now = now.In(loc)
	anchor := now
	if !due.IsZero() {
		anchor = due.In(loc)
	}

	var after time.Time
	switch repeatFrom {
	case RepeatFromCompletion:
		opt.Dtstart = atClock(now, anchor)
		after = opt.Dtstart
	default:
		opt.Dtstart = anchor
		after = laterOf(anchor, now)
		if !hasTime {
			// The day after the due date, but not before today.
			after = laterOf(startOfDay(anchor).AddDate(0, 0, 1), startOfDay(now)).Add(-time.Nanosecond)
		}
	}

	r, err := rrule.NewRRule(*opt)
	if err != nil {
		return Occurrence{}, &ErrInvalidRule{Reason: err.Error()}
	}
	next := r.After(after, false)
	if next.IsZero() {
		return Occurrence{}, nil // UNTIL has passed
	}
	return Occurrence{Next: next, Rule: stored.RRuleString()}, nil
}

// atClock is day's date at clock's time of day.
func atClock(day, clock time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, day.Location())
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
