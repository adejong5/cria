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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/teambition/rrule-go"
)

func newYork(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	return loc
}

func TestNext(t *testing.T) {
	ny := newYork(t)
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2027, month, day, hour, minute, 0, 0, ny)
	}

	tests := []struct {
		name       string
		rule       string
		repeatFrom string
		hasTime    bool
		due, now   time.Time
		want       time.Time
		wantRule   string
	}{
		{"weekdays skip the weekend", "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", RepeatFromDue, true,
			at(time.January, 8, 9, 0), at(time.January, 8, 10, 0), at(time.January, 11, 9, 0), ""},
		{"Monday and Thursday", "FREQ=WEEKLY;BYDAY=MO,TH", RepeatFromDue, true,
			at(time.January, 11, 9, 0), at(time.January, 11, 9, 30), at(time.January, 14, 9, 0), ""},
		{"second Tuesday", "FREQ=MONTHLY;BYDAY=+2TU", RepeatFromDue, true,
			at(time.January, 12, 18, 0), at(time.January, 12, 19, 0), at(time.February, 9, 18, 0), ""},
		{"last day of the month, into February", "FREQ=MONTHLY;BYMONTHDAY=-1", RepeatFromDue, false,
			at(time.January, 31, 0, 0), at(time.January, 31, 12, 0), at(time.February, 28, 0, 0), ""},
		{"last day of the month, out of February", "FREQ=MONTHLY;BYMONTHDAY=-1", RepeatFromDue, false,
			at(time.February, 28, 0, 0), at(time.February, 28, 12, 0), at(time.March, 31, 0, 0), ""},
		{"9:00 stays 9:00 across the DST change", "FREQ=DAILY", RepeatFromDue, true,
			at(time.March, 13, 9, 0), at(time.March, 13, 10, 0), at(time.March, 14, 9, 0), ""},
		{"from completion", "FREQ=DAILY;INTERVAL=3", RepeatFromCompletion, true,
			at(time.January, 1, 9, 0), at(time.January, 5, 15, 0), at(time.January, 8, 9, 0), ""},
		{"from completion, weekly, done on the day", "FREQ=WEEKLY;BYDAY=MO", RepeatFromCompletion, true,
			at(time.January, 4, 9, 0), at(time.January, 11, 8, 0), at(time.January, 18, 9, 0), ""},
		{"missed occurrences are skipped", "FREQ=DAILY", RepeatFromDue, true,
			at(time.January, 1, 9, 0), at(time.January, 5, 15, 0), at(time.January, 6, 9, 0), ""},
		{"an overdue all-day task comes back today", "FREQ=DAILY", RepeatFromDue, false,
			at(time.January, 1, 0, 0), at(time.January, 5, 15, 0), at(time.January, 5, 0, 0), ""},
		{"an all-day task done early moves past its due date", "FREQ=DAILY", RepeatFromDue, false,
			at(time.January, 10, 0, 0), at(time.January, 5, 15, 0), at(time.January, 11, 0, 0), ""},
		{"a timed task done early moves past its due date", "FREQ=WEEKLY", RepeatFromDue, true,
			at(time.January, 10, 9, 0), at(time.January, 5, 15, 0), at(time.January, 17, 9, 0), ""},
		{"no due date counts from now", "FREQ=DAILY", RepeatFromDue, true,
			time.Time{}, at(time.January, 5, 15, 0), at(time.January, 6, 15, 0), ""},
		{"COUNT counts down", "FREQ=DAILY;COUNT=3", RepeatFromDue, true,
			at(time.January, 1, 9, 0), at(time.January, 1, 10, 0), at(time.January, 2, 9, 0), "FREQ=DAILY;COUNT=2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			occ, err := Next(tt.rule, tt.repeatFrom, tt.hasTime, ny, tt.due, tt.now)
			require.NoError(t, err)
			assert.True(t, tt.want.Equal(occ.Next), "next is %s, want %s", occ.Next, tt.want)
			wantRule := tt.wantRule
			if wantRule == "" {
				wantRule = tt.rule
			}
			assert.Equal(t, wantRule, occ.Rule)
		})
	}

	t.Run("an exhausted UNTIL completes the task", func(t *testing.T) {
		occ, err := Next("FREQ=WEEKLY;UNTIL=20270115T000000Z", RepeatFromDue, true, ny, at(time.January, 12, 9, 0), at(time.January, 12, 10, 0))
		require.NoError(t, err)
		assert.True(t, occ.Next.IsZero(), "next is %s", occ.Next)
	})

	t.Run("the last COUNT completes the task", func(t *testing.T) {
		occ, err := Next("FREQ=DAILY;COUNT=1", RepeatFromDue, true, ny, at(time.January, 1, 9, 0), at(time.January, 1, 10, 0))
		require.NoError(t, err)
		assert.True(t, occ.Next.IsZero(), "next is %s", occ.Next)
	})
}

func TestParseRule(t *testing.T) {
	anchor := time.Date(2027, time.January, 4, 9, 0, 0, 0, time.UTC)

	for _, tt := range []struct{ in, want string }{
		{"FREQ=WEEKLY;BYDAY=MO,TH", "FREQ=WEEKLY;BYDAY=MO,TH"},
		{"RRULE:FREQ=MONTHLY;BYDAY=2TU", "FREQ=MONTHLY;BYDAY=+2TU"},
		{" FREQ=MONTHLY;BYMONTHDAY=-1 ", "FREQ=MONTHLY;BYMONTHDAY=-1"},
		{"FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29", "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29"},
		{"FREQ=WEEKLY;UNTIL=20010101T000000Z", "FREQ=WEEKLY;UNTIL=20010101T000000Z"},
	} {
		got, err := ParseRule(tt.in, time.UTC, anchor)
		require.NoError(t, err, tt.in)
		assert.Equal(t, tt.want, got)
	}

	for _, in := range []string{
		"",
		"FREQ=HOURLY",
		"FREQ=MINUTELY",
		"FREQ=DAILY;BYHOUR=9",
		"DTSTART:20270101T090000Z\nRRULE:FREQ=DAILY",
		"FREQ=DAILY;DTSTART=20270101T090000Z",
		"FREQ=FORTNIGHTLY",
		"FREQ=DAILY;COUNT=-1",
		"FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=YEARLY;BYMONTH=4;BYMONTHDAY=31",
		"not a rule",
	} {
		_, err := ParseRule(in, time.UTC, anchor)
		var invalid *ErrInvalidRule
		require.ErrorAs(t, err, &invalid, "%q was accepted", in)
	}
}

// An UNTIL without a zone is in the schedule's time zone.
func TestParseRuleReadsLocalUntilInTheTimezone(t *testing.T) {
	got, err := ParseRule("FREQ=DAILY;UNTIL=20270115T090000", newYork(t), time.Date(2027, time.January, 1, 9, 0, 0, 0, newYork(t)))
	require.NoError(t, err)
	assert.Equal(t, "FREQ=DAILY;UNTIL=20270115T140000Z", got)
}

// With INTERVAL above 1, whether a rule ever produces a date depends on where
// it counts from.
func TestParseRuleChecksFromTheDueDate(t *testing.T) {
	leapDay := time.Date(2028, time.February, 29, 9, 0, 0, 0, time.UTC)
	oddYear := time.Date(2027, time.February, 28, 9, 0, 0, 0, time.UTC)
	january := time.Date(2027, time.January, 10, 9, 0, 0, 0, time.UTC)
	march := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)

	_, err := ParseRule("FREQ=YEARLY;INTERVAL=4;BYMONTH=2;BYMONTHDAY=29", time.UTC, leapDay)
	require.NoError(t, err, "every 4 years on 29 February, counted from a leap day")

	var invalid *ErrInvalidRule
	_, err = ParseRule("FREQ=YEARLY;INTERVAL=4;BYMONTH=2;BYMONTHDAY=29", time.UTC, oddYear)
	require.ErrorAs(t, err, &invalid, "counted from 2027 it only reaches odd years")

	_, err = ParseRule("FREQ=MONTHLY;INTERVAL=12;BYMONTH=1", time.UTC, january)
	require.NoError(t, err)
	_, err = ParseRule("FREQ=MONTHLY;INTERVAL=12;BYMONTH=1", time.UTC, march)
	require.ErrorAs(t, err, &invalid, "every 12th month counted from March is never January")
}

func TestCountsFrom(t *testing.T) {
	due := time.Date(2027, time.March, 10, 9, 30, 0, 0, time.UTC)
	now := time.Date(2027, time.June, 2, 17, 0, 0, 0, time.UTC)

	assert.True(t, due.Equal(countsFrom(RepeatFromDue, time.UTC, due, now)), "the due date")
	assert.True(t, now.Equal(countsFrom(RepeatFromDue, time.UTC, time.Time{}, now)), "now without a due date")
	assert.Equal(t, time.Date(2027, time.June, 2, 9, 30, 0, 0, time.UTC), countsFrom(RepeatFromCompletion, time.UTC, due, now),
		"today at the due time when repeating from completion")
	assert.True(t, now.Equal(countsFrom(RepeatFromCompletion, time.UTC, time.Time{}, now)))

	// Today and the time of day are the schedule's zone's, whatever zone the
	// times arrive in: 03:00 UTC on 2 June is still 1 June in New York.
	ny := newYork(t)
	lateEvening := time.Date(2027, time.June, 2, 3, 0, 0, 0, time.UTC)
	assert.Equal(t, time.Date(2027, time.June, 1, 4, 30, 0, 0, ny), countsFrom(RepeatFromCompletion, ny, due, lateEvening))
}

// A saved rule can stop matching: the due date moves, or a task that repeats
// from completion is done in another month. The repeat then ends.
func TestNextEndsTheRepeatWhenTheRuleNoLongerMatches(t *testing.T) {
	const everyJanuary = "FREQ=MONTHLY;INTERVAL=12;BYMONTH=1"
	march := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)
	january := time.Date(2027, time.January, 10, 9, 0, 0, 0, time.UTC)

	occ, err := Next(everyJanuary, RepeatFromDue, true, time.UTC, march, march)
	require.NoError(t, err)
	assert.Zero(t, occ.Next, "counted from a March due date")

	occ, err = Next(everyJanuary, RepeatFromCompletion, true, time.UTC, january, march)
	require.NoError(t, err)
	assert.Zero(t, occ.Next, "due in January, but done and counted from March")

	occ, err = Next("FREQ=DAILY;INTERVAL=7;BYDAY=MO", RepeatFromDue, true, time.UTC, march, march)
	require.NoError(t, err)
	assert.Zero(t, occ.Next, "every 7th day from a Wednesday is never a Monday")

	occ, err = Next(everyJanuary, RepeatFromDue, true, time.UTC, january, march)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2028, time.January, 10, 9, 0, 0, 0, time.UTC), occ.Next)
}

func TestStalled(t *testing.T) {
	const everyJanuary = "FREQ=MONTHLY;INTERVAL=12;BYMONTH=1"
	january := time.Date(2027, time.January, 10, 9, 0, 0, 0, time.UTC)
	march := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)

	assert.False(t, isStalled(everyJanuary, RepeatFromDue, time.UTC, january, march))
	assert.True(t, isStalled(everyJanuary, RepeatFromDue, time.UTC, march, march), "the due date is off the rule")
	assert.True(t, isStalled(everyJanuary, RepeatFromCompletion, time.UTC, january, march), "today is off the rule")
	assert.False(t, isStalled("FREQ=DAILY;UNTIL=20200101T000000Z", RepeatFromDue, time.UTC, january, march), "run out, not stalled")
	assert.False(t, isStalled("FREQ=DAILY;COUNT=1", RepeatFromDue, time.UTC, january, march))
}

// A task without a due date counts from now. The answer is remembered for the
// day, not the second, so reading it again doesn't search again.
func TestStalledIsRememberedForTheDay(t *testing.T) {
	const neverFromATuesday = "FREQ=DAILY;INTERVAL=7;BYDAY=MO"
	tuesday := time.Date(2027, time.March, 9, 8, 0, 0, 0, time.UTC)
	// Its own cache: the shared one keeps answers between runs of this test.
	shared := stalledAnswers
	stalledAnswers = newAnswerCache(10)
	t.Cleanup(func() { stalledAnswers = shared })
	remembered := stalledAnswers.len

	assert.True(t, isStalled(neverFromATuesday, RepeatFromDue, time.UTC, time.Time{}, tuesday))
	before := remembered()
	assert.True(t, isStalled(neverFromATuesday, RepeatFromDue, time.UTC, time.Time{}, tuesday.Add(7*time.Hour)))
	assert.Equal(t, before, remembered(), "later the same day")

	assert.False(t, isStalled(neverFromATuesday, RepeatFromDue, time.UTC, time.Time{}, tuesday.AddDate(0, 0, 6)), "from a Monday it works")
	assert.Equal(t, before+1, remembered())
}

func TestAnswerCacheDropsTheOneUnusedForLongest(t *testing.T) {
	c := newAnswerCache(2)
	key := func(day int64) stalledKey { return stalledKey{day: day} }
	c.put(key(1), true)
	c.put(key(2), false)
	_, known := c.get(key(1)) // 1 is now the more recently used
	require.True(t, known)
	c.put(key(3), true)

	stalled, known := c.get(key(1))
	assert.True(t, known)
	assert.True(t, stalled)
	_, known = c.get(key(2))
	assert.False(t, known, "2 was unused for longest")
	assert.Equal(t, 2, c.len())
}

func BenchmarkStalledSearch(b *testing.B) {
	opt, err := rrule.StrToROptionInLocation("FREQ=DAILY;INTERVAL=7;BYDAY=MO", time.UTC)
	require.NoError(b, err)
	tuesday := time.Date(2027, time.March, 9, 8, 0, 0, 0, time.UTC)
	for b.Loop() {
		producesADate(*opt, tuesday)
	}
}

// A read must not make the server search without limit: past the deadline a
// new answer isn't worked out, and a remembered one is still given.
func TestStalledStopsAtTheDeadline(t *testing.T) {
	shared := stalledAnswers
	stalledAnswers = newAnswerCache(10)
	t.Cleanup(func() { stalledAnswers = shared })

	tuesday := time.Date(2027, time.March, 9, 8, 0, 0, 0, time.UTC)
	const first, second = "FREQ=DAILY;INTERVAL=7;BYDAY=MO", "FREQ=DAILY;INTERVAL=14;BYDAY=MO"
	inTime, tooLate := time.Now().Add(time.Hour), time.Now().Add(-time.Second)

	answer, known := stalled(first, RepeatFromDue, time.UTC, tuesday, tuesday, inTime)
	assert.True(t, answer)
	assert.True(t, known)

	answer, known = stalled(second, RepeatFromDue, time.UTC, tuesday, tuesday, tooLate)
	assert.False(t, answer)
	assert.False(t, known, "not worked out")

	answer, known = stalled(first, RepeatFromDue, time.UTC, tuesday, tuesday, tooLate)
	assert.True(t, answer, "a remembered answer is still given")
	assert.True(t, known)

	answer, known = stalled(second, RepeatFromDue, time.UTC, tuesday, tuesday, time.Time{})
	assert.True(t, answer, "without a deadline it is worked out")
	assert.True(t, known)
}

func TestNextReportsARuleThatNoLongerBuilds(t *testing.T) {
	due := time.Date(2027, time.March, 9, 8, 0, 0, 0, time.UTC)
	var invalid *ErrInvalidRule
	_, err := Next("FREQ=DAILY;BYMONTH=13", RepeatFromDue, true, time.UTC, due, due)
	require.ErrorAs(t, err, &invalid)
}

func isStalled(rule, repeatFrom string, loc *time.Location, due, now time.Time) bool {
	answer, _ := stalled(rule, repeatFrom, loc, due, now, time.Time{})
	return answer
}

func TestParseRuleRefusesARuleThatIsTooLong(t *testing.T) {
	anchor := time.Date(2027, time.January, 4, 9, 0, 0, 0, time.UTC)
	var invalid *ErrInvalidRule

	days := make([]string, 0, 366)
	for day := 1; day <= 366; day++ {
		days = append(days, strconv.Itoa(day))
	}
	_, err := ParseRule("FREQ=YEARLY;BYYEARDAY="+strings.Join(days, ","), time.UTC, anchor)
	require.ErrorAs(t, err, &invalid)
	assert.Contains(t, invalid.Reason, "longer than 500")
}

func TestNormalRule(t *testing.T) {
	utc := time.UTC
	assert.Equal(t, NormalRule("FREQ=WEEKLY;BYDAY=MO,TH;INTERVAL=2", utc), NormalRule("RRULE:interval=2;freq=weekly;byday=MO,TH", utc), "order and case")
	assert.Equal(t, NormalRule("FREQ=WEEKLY", utc), NormalRule("FREQ=WEEKLY;INTERVAL=1", utc), "the default interval")
	assert.NotEqual(t, NormalRule("FREQ=WEEKLY", utc), NormalRule("FREQ=WEEKLY;INTERVAL=2", utc))
	assert.Equal(t, "FREQ=HOURLY", NormalRule("FREQ=HOURLY", utc), "not checked for support")
	assert.Empty(t, NormalRule("  ", utc))
	assert.Equal(t, "NONSENSE", NormalRule("nonsense", utc))

	// A local UNTIL is a moment in the schedule's time zone.
	ny := newYork(t)
	const stored = "FREQ=WEEKLY;UNTIL=20270801T160000Z"
	assert.Equal(t, NormalRule(stored, ny), NormalRule("FREQ=WEEKLY;UNTIL=20270801T120000", ny), "noon in New York is 16:00 UTC")
	assert.NotEqual(t, NormalRule(stored, ny), NormalRule("FREQ=WEEKLY;UNTIL=20270801T160000", ny), "16:00 in New York is not")
}

// For an all-day task UNTIL names a last day: an occurrence on that day
// counts whatever time of day the due date and UNTIL carry.
func TestNextCountsTheWholeLastDayForAnAllDayTask(t *testing.T) {
	const rule = "FREQ=DAILY;UNTIL=20270312T000000Z"
	due := time.Date(2027, time.March, 11, 9, 0, 0, 0, time.UTC)

	occ, err := Next(rule, RepeatFromDue, false, time.UTC, due, due)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2027, time.March, 12, 9, 0, 0, 0, time.UTC), occ.Next, "all-day: the 12th is the last day")

	occ, err = Next(rule, RepeatFromDue, true, time.UTC, due, due)
	require.NoError(t, err)
	assert.Zero(t, occ.Next, "timed: 9:00 on the 12th is after UNTIL")
}

func TestFirstDay(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	// A Wednesday.
	day := time.Date(2026, 12, 23, 15, 0, 0, 0, loc)

	normal, first, err := FirstDay("RRULE:FREQ=WEEKLY;BYDAY=TU", loc, day)
	require.NoError(t, err)
	assert.Equal(t, "FREQ=WEEKLY;BYDAY=TU", normal)
	assert.Equal(t, time.Date(2026, 12, 29, 0, 0, 0, 0, loc), first, "the rule's next day")

	_, first, err = FirstDay("FREQ=WEEKLY;BYDAY=WE", loc, day)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 23, 0, 0, 0, 0, loc), first, "the day itself when the rule falls on it")

	_, first, err = FirstDay("FREQ=DAILY;COUNT=1;UNTIL=20200101T000000Z", loc, day)
	require.NoError(t, err)
	assert.False(t, first.IsZero(), "a rule that has run out still has a first day")

	// One that falls on no day is refused before a day is looked for.
	begun := time.Now()
	_, _, err = FirstDay("FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30", loc, day)
	require.Error(t, err)
	assert.Less(t, time.Since(begun), 5*time.Second)

	_, _, err = FirstDay("FREQ=HOURLY", loc, day)
	require.Error(t, err)
}
