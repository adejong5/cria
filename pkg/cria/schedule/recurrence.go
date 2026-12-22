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
	"container/list"
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"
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
// anchor is the date the rule would count from if the task were completed now
// (see countsFrom). A rule that never produces a date from there is refused.
// That catches mistakes early; it can't promise the rule still works after the
// due date changes, or on the day a task that repeats from completion gets
// done. Next checks again for that.
func ParseRule(rule string, loc *time.Location, anchor time.Time) (string, error) {
	rule = strings.TrimPrefix(strings.TrimSpace(rule), "RRULE:")
	// Checked here, not only by the API's schema: rules also arrive over CalDAV.
	if len(rule) > MaxRuleLength {
		return "", &ErrInvalidRule{Reason: fmt.Sprintf("the rule is longer than %d characters", MaxRuleLength)}
	}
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
		return "", &ErrInvalidRule{Reason: "the rule never produces a date counting from " + anchor.In(loc).Format(time.DateOnly)}
	}
	normal := opt.RRuleString()
	if len(normal) > MaxRuleLength {
		return "", &ErrInvalidRule{Reason: fmt.Sprintf("the rule is longer than %d characters", MaxRuleLength)}
	}
	return normal, nil
}

// FirstDay checks rule as ParseRule does, counting from day, and returns it
// normalised with the first day it falls on, from day on: day itself when
// the rule falls on it. Nothing is asked of a rule that falls on no day at
// all: ParseRule refuses it first, so the search for the day is a short one.
func FirstDay(rule string, loc *time.Location, day time.Time) (normal string, first time.Time, err error) {
	day = startOfDay(day.In(loc))
	if normal, err = ParseRule(rule, loc, day); err != nil {
		return "", time.Time{}, err
	}
	opt, err := rrule.StrToROptionInLocation(normal, loc)
	if err != nil {
		return "", time.Time{}, &ErrInvalidRule{Reason: err.Error()}
	}
	// Only the first one is wanted: a rule that has run out still has one.
	opt.Dtstart, opt.Count, opt.Until = day, 0, time.Time{}
	set, err := rrule.NewRRule(*opt)
	if err != nil {
		return "", time.Time{}, &ErrInvalidRule{Reason: err.Error()}
	}
	return normal, set.After(day, true), nil
}

// NormalRule is rule in the form rules are stored in, without checking that
// Cria supports it: for telling whether two rules are the same. Like
// ParseRule it reads a local UNTIL in loc, so two rules that differ only in
// how they write the same moment come out equal, and two that name different
// moments don't. A rule that doesn't parse comes back trimmed and upper-cased.
func NormalRule(rule string, loc *time.Location) string {
	rule = strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(rule), "RRULE:"))
	if rule == "" {
		return ""
	}
	opt, err := rrule.StrToROptionInLocation(rule, loc)
	if err != nil {
		return rule
	}
	if opt.Interval == 1 {
		opt.Interval = 0 // the default, written or not
	}
	return opt.RRuleString()
}

// MaxRuleLength is the longest rule stored, the size of its column.
const MaxRuleLength = 500

// The check below searches from this year: early enough that 400 years fit
// before rrule-go's MAXYEAR (9999), where its search stops.
const patternCheckYear = 9199

// producesADate reports whether the rule ever produces a date counting from
// anchor. A rule that can't (February 30th, or every 12th month in January
// counted from March) would make the library search the calendar to its last
// year, so nothing asks it for a date before this says there is one.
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

// stalled reports whether a stored rule no longer produces a date from where
// it counts for a task completed at now. Completing the task then ends the
// repeat (see Next). A rule that has run out is not stalled. A stored rule
// that no longer parses is flagged too, though completing its task fails.
//
// Reads ask this for the schedules they return, and the answer for a stalled
// rule costs a search of a whole 400-year cycle, so answers are remembered.
// One only changes when the rule, the due date or (repeating from completion)
// the day does, and each of those gives a new key.
//
// A remembered answer is always given. A new one is only worked out before
// deadline; after it known is false. A zero deadline means no limit.
func stalled(rule, repeatFrom string, loc *time.Location, due, now, deadline time.Time) (answer, known bool) {
	from := countsFrom(repeatFrom, loc, due, now)
	// Rules repeat daily at most and take their time of day from the due
	// date, so only the day they count from decides the answer.
	key := stalledKey{rule: sha256.Sum256([]byte(loc.String() + "\n" + rule)), day: startOfDay(from).Unix()}

	if answer, remembered := stalledAnswers.get(key); remembered {
		return answer, true
	}
	if !deadline.IsZero() && !time.Now().Before(deadline) {
		return false, false
	}
	opt, err := rrule.StrToROptionInLocation(rule, loc)
	answer = err != nil || !producesADate(*opt, from)
	stalledAnswers.put(key, answer)
	return answer, true
}

// stalledKey holds a hash of the rule and its time zone, not the text: rules
// are up to 500 bytes of what a user sent.
type stalledKey struct {
	rule [sha256.Size]byte
	day  int64
}

// answerCache remembers the most recently used answers. When it is full the
// one unused for longest goes, so asking about many other rules can't throw
// away the answers still in use.
type answerCache struct {
	sync.Mutex
	limit int
	order *list.List // of stalledKey, most recently used first
	byKey map[stalledKey]cachedAnswer
}

type cachedAnswer struct {
	stalled bool
	at      *list.Element
}

func newAnswerCache(limit int) *answerCache {
	return &answerCache{limit: limit, order: list.New(), byKey: map[stalledKey]cachedAnswer{}}
}

func (c *answerCache) get(key stalledKey) (stalled, known bool) {
	c.Lock()
	defer c.Unlock()
	answer, known := c.byKey[key]
	if known {
		c.order.MoveToFront(answer.at)
	}
	return answer.stalled, known
}

func (c *answerCache) put(key stalledKey, stalled bool) {
	c.Lock()
	defer c.Unlock()
	if answer, known := c.byKey[key]; known {
		c.order.MoveToFront(answer.at)
		return
	}
	if c.order.Len() >= c.limit {
		oldest := c.order.Back()
		delete(c.byKey, c.order.Remove(oldest).(stalledKey))
	}
	c.byKey[key] = cachedAnswer{stalled: stalled, at: c.order.PushFront(key)}
}

func (c *answerCache) len() int {
	c.Lock()
	defer c.Unlock()
	return c.order.Len()
}

var stalledAnswers = newAnswerCache(50000)

// countsFrom is the date, in loc, a rule counts from when a task is completed
// at now: the due date, or now for a task without one or one that repeats
// from completion. The time of day still comes from the due date. Save, Next
// and Stalled all ask here, so they can't disagree about the day.
func countsFrom(repeatFrom string, loc *time.Location, due, now time.Time) time.Time {
	now = now.In(loc)
	if due.IsZero() {
		return now
	}
	if repeatFrom == RepeatFromCompletion {
		return atClock(now, due.In(loc))
	}
	return due.In(loc)
}

// Occurrence is the result of completing a repeating task.
type Occurrence struct {
	// Next is the new due date. Zero when the rule has run out, or never
	// produces a date from where it counts.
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
	opt.Dtstart = countsFrom(repeatFrom, loc, due, now)
	// For an all-day task UNTIL names a last day, whatever time is stored on
	// either side: CalDAV writes and reads it as a date.
	if !hasTime && !opt.Until.IsZero() {
		opt.Until = startOfDay(opt.Until.In(loc)).AddDate(0, 0, 1).Add(-time.Second)
	}

	after := opt.Dtstart
	if repeatFrom != RepeatFromCompletion {
		after = laterOf(opt.Dtstart, now)
		if !hasTime {
			// The day after the due date, but not before today.
			after = laterOf(startOfDay(opt.Dtstart).AddDate(0, 0, 1), startOfDay(now)).Add(-time.Nanosecond)
		}
	}

	r, err := rrule.NewRRule(*opt)
	if err != nil {
		return Occurrence{}, &ErrInvalidRule{Reason: err.Error()}
	}
	// The rule was checked when it was saved, but it may count from another
	// date by now: the due date can have moved, and a task that repeats from
	// completion counts from today. A rule with nothing to produce ends the
	// repeat, like one that has run out. Completing the task still works: an
	// error here would leave a task nobody can tick off, in any client.
	if !producesADate(*opt, opt.Dtstart) {
		return Occurrence{}, nil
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
