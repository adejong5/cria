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

package todoist

import (
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/schedule"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCriaReadRepeat(t *testing.T) {
	// A Saturday, the 17th.
	due := time.Date(2026, time.January, 17, 16, 40, 0, 0, time.UTC)

	for said, want := range map[string]string{
		"every day":                    "FREQ=DAILY",
		"Every Day at 9am":             "FREQ=DAILY",
		"daily":                        "FREQ=DAILY",
		"every morning":                "FREQ=DAILY",
		"ev day at 2pm":                "FREQ=DAILY",
		"every 3 days":                 "FREQ=DAILY;INTERVAL=3",
		"every other day":              "FREQ=DAILY;INTERVAL=2",
		"every week":                   "FREQ=WEEKLY;BYDAY=SA",
		"weekly":                       "FREQ=WEEKLY;BYDAY=SA",
		"every 2 weeks":                "FREQ=WEEKLY;INTERVAL=2;BYDAY=SA",
		"every month":                  "FREQ=MONTHLY;BYMONTHDAY=17",
		"every 3 months":               "FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=17",
		"every quarter":                "FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=17",
		"quarterly":                    "FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=17",
		"every year":                   "FREQ=YEARLY;BYMONTH=1;BYMONTHDAY=17",
		"yearly":                       "FREQ=YEARLY;BYMONTH=1;BYMONTHDAY=17",
		"every weekday":                "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR",
		"every workday at 8":           "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR",
		"every monday":                 "FREQ=WEEKLY;BYDAY=MO",
		"every mon, fri at 20:00":      "FREQ=WEEKLY;BYDAY=MO,FR",
		"every thursday and monday":    "FREQ=WEEKLY;BYDAY=MO,TH",
		"every other tuesday":          "FREQ=WEEKLY;INTERVAL=2;BYDAY=TU",
		"every 17th":                   "FREQ=MONTHLY;BYMONTHDAY=17",
		"every 15":                     "FREQ=MONTHLY;BYMONTHDAY=15",
		"every 1st and 15th":           "FREQ=MONTHLY;BYMONTHDAY=1,15",
		"every 3rd friday":             "FREQ=MONTHLY;BYDAY=3FR",
		"every last friday":            "FREQ=MONTHLY;BYDAY=-1FR",
		"every first monday @ 9":       "FREQ=MONTHLY;BYDAY=1MO",
		"every last day":               "FREQ=MONTHLY;BYMONTHDAY=-1",
		"every last day of the month":  "FREQ=MONTHLY;BYMONTHDAY=-1",
		"every jan 27":                 "FREQ=YEARLY;BYMONTH=1;BYMONTHDAY=27",
		"every 27th of january":        "FREQ=YEARLY;BYMONTH=1;BYMONTHDAY=27",
		"every 14 feb":                 "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=14",
		"every 2 weeks starting 5 jan": "FREQ=WEEKLY;INTERVAL=2;BYDAY=SA",
		"every  Monday   at noon":      "FREQ=WEEKLY;BYDAY=MO",
	} {
		t.Run(said, func(t *testing.T) {
			repeat, ok := criaReadRepeat(said, "en", due)
			require.True(t, ok)
			assert.Equal(t, want, repeat.Rule)
			assert.False(t, repeat.FromCompletion)
			// Cria takes each as a rule.
			_, err := schedule.ParseRule(repeat.Rule, time.UTC, due)
			require.NoError(t, err)
		})
	}

	t.Run("counted from when it was done", func(t *testing.T) {
		for said, want := range map[string]string{
			"every! 3 days":  "FREQ=DAILY;INTERVAL=3",
			"every! week":    "FREQ=WEEKLY",
			"every! year":    "FREQ=YEARLY",
			"after 10 days":  "FREQ=DAILY;INTERVAL=10",
			"after 2 months": "FREQ=MONTHLY;INTERVAL=2",
			// A day that was named is the day.
			"every! monday": "FREQ=WEEKLY;BYDAY=MO",
		} {
			repeat, ok := criaReadRepeat(said, "en", due)
			require.True(t, ok, said)
			assert.Equal(t, want, repeat.Rule, said)
			assert.True(t, repeat.FromCompletion, said)
			_, err := schedule.ParseRule(repeat.Rule, time.UTC, due)
			require.NoError(t, err, said)
		}

		// So long after the day the task was done, whichever day that is:
		// not on the next day that is like the one it was due on.
		done := time.Date(2026, time.January, 23, 10, 0, 0, 0, time.UTC) // a Friday
		for said, want := range map[string]time.Time{
			"every! week":   time.Date(2026, time.January, 30, 16, 40, 0, 0, time.UTC),
			"after 1 month": time.Date(2026, time.February, 23, 16, 40, 0, 0, time.UTC),
		} {
			repeat, ok := criaReadRepeat(said, "en", due)
			require.True(t, ok, said)
			next, err := schedule.Next(repeat.Rule, schedule.RepeatFromCompletion, true, time.UTC, due, done)
			require.NoError(t, err, said)
			assert.True(t, next.Next.Equal(want), "%s: %s", said, next.Next)
		}
	})

	t.Run("the last day of a month stays the last", func(t *testing.T) {
		repeat, ok := criaReadRepeat("every month", "en", time.Date(2026, time.January, 31, 0, 0, 0, 0, time.UTC))
		require.True(t, ok)
		assert.Equal(t, "FREQ=MONTHLY;BYMONTHDAY=-1", repeat.Rule)

		repeat, ok = criaReadRepeat("every year", "en", time.Date(2028, time.February, 29, 0, 0, 0, 0, time.UTC))
		require.True(t, ok)
		assert.Equal(t, "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=-1", repeat.Rule)
	})

	t.Run("what it has no rule for", func(t *testing.T) {
		for _, said := range []string{
			"every hour",
			"every 3 workdays",
			"every first workday",
			"every day until 1 May",
			"every week for 3 weeks",
			"every day at 9 and 17",
			"every 32nd",
			"every feb 30",
			"every 5th friday",
			"tomorrow",
			"",
		} {
			_, ok := criaReadRepeat(said, "en", due)
			assert.False(t, ok, said)
		}
		_, ok := criaReadRepeat("jeden Tag", "de", due)
		assert.False(t, ok)
	})
}
