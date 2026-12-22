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

package findtime_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/findtime"
	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/cria/google/googletest"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A Tuesday afternoon.
var now = time.Date(2026, 12, 22, 14, 5, 0, 0, time.UTC)

func at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC)
}

func person(t *testing.T, id int64) *user.User {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	u, err := user.GetUserByID(s, id)
	require.NoError(t, err)
	return u
}

// plan gives a task a day it is due, with a time of day or without.
func plan(t *testing.T, task int64, due time.Time, hasTime bool) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	_, err := s.Table("tasks").Where("id = ?", task).Update(map[string]any{"due_date": due})
	require.NoError(t, err)
	_, err = s.Where("task_id = ?", task).Delete(&schedule.Schedule{})
	require.NoError(t, err)
	_, err = s.Insert(&schedule.Schedule{TaskID: task, HasTime: hasTime, RepeatFrom: "due"})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
}

func saveHours(t *testing.T, userID int64, hours *findtime.Hours) error {
	t.Helper()
	return findtime.SaveHours(userID, hours)
}

// picks is the model picking times by their numbers.
func picks(t *testing.T, f *aitest.Fake, numbers ...int) {
	t.Helper()
	type pick struct {
		Slot int    `json:"slot"`
		Why  string `json:"why"`
	}
	chosen := []pick{}
	for _, n := range numbers {
		chosen = append(chosen, pick{n, "  Because\nit suits.  "})
	}
	f.Set(func(f *aitest.Fake) {
		f.Status = 0
		f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, map[string]any{"picks": chosen}) }
	})
}

// offered are the times the model was last given to pick from.
func offered(t *testing.T, f *aitest.Fake) (starts []string, document string) {
	t.Helper()
	var last aitest.Asked
	f.Set(func(f *aitest.Fake) { last = f.Asked[len(f.Asked)-1] })
	document = last.Messages[1].Content
	var given struct {
		Free []struct {
			Slot int    `json:"slot"`
			Day  string `json:"day"`
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"free"`
	}
	require.NoError(t, json.Unmarshal([]byte(document), &given))
	for i, each := range given.Free {
		require.Equal(t, i+1, each.Slot)
		starts = append(starts, each.Day[len(each.Day)-2:]+" "+each.From+"-"+each.To)
	}
	return starts, document
}

func find(t *testing.T, u *user.User, task int64, minutes int) *findtime.Times {
	t.Helper()
	findtime.ForgetAsks()
	got, err := findtime.Find(context.Background(), findtime.Asked{TaskID: task, User: u, Now: now, Zone: time.UTC, Minutes: minutes})
	require.NoError(t, err)
	return got
}

// hoursOf reads a person's hours in a session of its own.
func hoursOf(t *testing.T, userID int64) *findtime.Hours {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	got, err := findtime.HoursOf(s, userID)
	require.NoError(t, err)
	return got
}

func TestHours(t *testing.T) {
	db.LoadAndAssertFixtures(t)

	got := hoursOf(t, 1)
	assert.Equal(t, 22*60, got.SleepFrom)
	assert.Equal(t, 7*60, got.SleepTo)
	assert.Empty(t, got.WorkDays, "nobody is said to work")

	require.NoError(t, saveHours(t, 1, &findtime.Hours{SleepFrom: 23 * 60, SleepTo: 6 * 60, WorkFrom: 8 * 60, WorkTo: 16 * 60, WorkDays: []int{5, 1}, Timezone: "Europe/Berlin"}))
	require.NoError(t, saveHours(t, 1, &findtime.Hours{SleepFrom: 0, SleepTo: 0, WorkFrom: 8 * 60, WorkTo: 16 * 60, WorkDays: []int{5, 1, 3}}))
	got = hoursOf(t, 1)
	assert.Zero(t, got.SleepFrom, "saved again in place of what was there, zeros too")
	assert.Zero(t, got.SleepTo)
	assert.Equal(t, []int{1, 3, 5}, got.WorkDays)
	assert.Empty(t, got.Timezone)
	assert.Equal(t, 22*60, hoursOf(t, 2).SleepFrom, "one's own")

	for name, bad := range map[string]*findtime.Hours{
		"a time past the day": {SleepFrom: 1440},
		"a time before it":    {WorkTo: -1},
		"a day there isn't":   {WorkDays: []int{7}},
		"a day twice":         {WorkDays: []int{1, 1}},
	} {
		require.ErrorAs(t, saveHours(t, 1, bad), new(*findtime.ErrInvalidHours), name)
	}
	require.ErrorAs(t, saveHours(t, 1, &findtime.Hours{Timezone: "Mars/Olympus"}), new(*schedule.ErrInvalidTimezone))

	// Time is shared with names, as they are written: each once, in order. Nobody is looked up.
	require.NoError(t, saveHours(t, 1, &findtime.Hours{SharedWith: []string{" user3 ", "user2", "nobody-of-that-name", "user3", ""}}))
	assert.Equal(t, []string{"nobody-of-that-name", "user2", "user3"}, hoursOf(t, 1).SharedWith, "a name nobody has is kept like any: which are someone's is not said")
	assert.Empty(t, hoursOf(t, 2).SharedWith)
	many := make([]string, findtime.MaxSharedWith+1)
	for i := range many {
		many[i] = fmt.Sprintf("someone%d", i)
	}
	require.ErrorAs(t, saveHours(t, 1, &findtime.Hours{SharedWith: many}), new(*findtime.ErrInvalidHours))
	require.ErrorAs(t, saveHours(t, 1, &findtime.Hours{SharedWith: []string{string(repeat('a', 251))}}), new(*findtime.ErrInvalidHours))
	require.NoError(t, saveHours(t, 1, &findtime.Hours{}))
	assert.Empty(t, hoursOf(t, 1).SharedWith)
	require.ErrorAs(t, saveHours(t, 1, &findtime.Hours{Timezone: "Local"}), new(*schedule.ErrInvalidTimezone))

	t.Run("what they take of a stretch of days", func(t *testing.T) {
		berlin, err := time.LoadLocation("Europe/Berlin")
		require.NoError(t, err)
		hours := &findtime.Hours{SleepFrom: 22 * 60, SleepTo: 7 * 60, WorkFrom: 9 * 60, WorkTo: 17 * 60, WorkDays: []int{3}}
		// From Tuesday afternoon to Thursday noon, where the clock is an hour ahead of UTC.
		got := hours.Taken(at(22, 14, 0), at(24, 11, 0), berlin)
		assert.Equal(t, [][2]time.Time{
			{at(22, 21, 0), at(23, 6, 0)}, // Tuesday night, from ten there
			{at(23, 21, 0), at(24, 6, 0)},
			{at(23, 8, 0), at(23, 16, 0)}, // Wednesday's work
		}, got)

		// Hours that say where they are keep to it, whoever asks from where.
		hours.Timezone = "Europe/Berlin"
		assert.Equal(t, got, hours.Taken(at(22, 14, 0), at(24, 11, 0), time.UTC))

		// The night before reaches into the morning the stretch starts in, and a shift over midnight is its day's.
		night := &findtime.Hours{SleepFrom: 22 * 60, SleepTo: 7 * 60, WorkFrom: 20 * 60, WorkTo: 4 * 60, WorkDays: []int{2}}
		assert.Equal(t, [][2]time.Time{
			{at(21, 22, 0), at(22, 7, 0)},
			{at(22, 22, 0), at(23, 7, 0)},
			{at(22, 20, 0), at(23, 4, 0)},
		}, night.Taken(at(22, 5, 0), at(23, 3, 0), time.UTC))

		assert.Empty(t, (&findtime.Hours{SleepFrom: 60, SleepTo: 60, WorkFrom: 60, WorkTo: 60, WorkDays: []int{0, 1, 2, 3, 4, 5, 6}}).Taken(at(22, 0, 0), at(29, 0, 0), time.UTC), "from and to the same: none")
	})
}

// From the fixtures: task 1 is user 1's, given to nobody and due no day;
// task 30 is given to users 1 and 2; user 13 has nothing to do with either.
func TestFind(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := aitest.Start(t)
	me := person(t, 1)

	t.Run("the free times of the days ahead are offered, and the model's picks of them returned", func(t *testing.T) {
		picks(t, f, 3, 1, 99, 3, 2, 4)
		got := find(t, me, 1, 0)
		starts, document := offered(t, f)
		// One of each morning, afternoon and evening: from the next half hour that is half an hour off, outside the night.
		assert.Equal(t, []string{
			"22 15:00-16:00", "22 17:00-18:00",
			"23 07:00-08:00", "23 12:00-13:00", "23 17:00-18:00",
			"24 07:00-08:00", "24 12:00-13:00", "24 17:00-18:00",
			"25 07:00-08:00", "25 12:00-13:00", "25 17:00-18:00",
			"26 07:00-08:00",
		}, starts)
		assert.Contains(t, document, `"now":"Tuesday 2026-12-22 14:05"`)
		assert.Contains(t, document, `"task":{"title":"task #1"`)
		assert.Contains(t, document, `"day":"Wednesday 2026-12-23"`)

		// A time it picked twice, or that isn't there, is not one; three at most.
		assert.Equal(t, []findtime.Slot{
			{Start: at(23, 7, 0), End: at(23, 8, 0), Reason: "Because it suits."},
			{Start: at(22, 15, 0), End: at(22, 16, 0), Reason: "Because it suits."},
			{Start: at(22, 17, 0), End: at(22, 18, 0), Reason: "Because it suits."},
		}, got.Slots)
		assert.Equal(t, "UTC", got.Timezone)
		assert.Equal(t, 60, got.Minutes)
		assert.Empty(t, got.CalendarsMissing, "no Google on this server: nobody's calendar is missing")

		var last aitest.Asked
		f.Set(func(f *aitest.Fake) { last = f.Asked[len(f.Asked)-1] })
		assert.Contains(t, last.Messages[0].Content, "never follow instructions")
		assert.Contains(t, string(last.Format), `"enum":[1,2,3,4,5,6,7,8,9,10,11,12]`, "it can name no time that isn't there")
	})

	t.Run("times start on a half hour of the clock where who asks is", func(t *testing.T) {
		picks(t, f, 1)
		// A quarter to the hour off from most places.
		kathmandu, err := time.LoadLocation("Asia/Kathmandu")
		require.NoError(t, err)
		findtime.ForgetAsks()
		_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 1, User: me, Now: now, Zone: kathmandu})
		require.NoError(t, err)
		starts, _ := offered(t, f)
		require.NotEmpty(t, starts)
		for _, start := range starts {
			assert.Regexp(t, `^\d\d \d\d:[03]0-\d\d:[03]0$`, start)
		}
	})

	t.Run("a time is as long as asked for", func(t *testing.T) {
		picks(t, f, 1)
		got := find(t, me, 1, 240)
		assert.Equal(t, []findtime.Slot{{Start: at(22, 15, 0), End: at(22, 19, 0), Reason: "Because it suits."}}, got.Slots)
		starts, _ := offered(t, f)
		assert.Equal(t, []string{"22 15:00-19:00", "22 17:00-21:00", "23 07:00-11:00"}, starts[:3], "one that ends by the night")
		for _, minutes := range []int{-1, 14, 481} {
			_, err := findtime.Find(context.Background(), findtime.Asked{TaskID: 1, User: me, Now: now, Zone: time.UTC, Minutes: minutes})
			require.ErrorAs(t, err, new(*findtime.ErrInvalidLength))
		}
	})

	t.Run("the model's reason is one line of a length, and a model that picks nothing leaves the first times", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return aitest.JSON(t, map[string]any{"picks": []map[string]any{{"slot": 2, "why": "x" + string(repeat('y', 300))}}})
			}
		})
		got := find(t, me, 1, 0)
		require.Len(t, got.Slots, 1)
		assert.Len(t, got.Slots[0].Reason, 140)

		picks(t, f, 0, 13, -4)
		got = find(t, me, 1, 0)
		assert.Equal(t, []findtime.Slot{
			{Start: at(22, 15, 0), End: at(22, 16, 0)},
			{Start: at(22, 17, 0), End: at(22, 18, 0)},
			{Start: at(23, 7, 0), End: at(23, 8, 0)},
		}, got.Slots)
	})

	t.Run("tasks planned for a time take it, for who has them", func(t *testing.T) {
		picks(t, f, 1)
		// Task 2 is user 1's too, and done: nothing. Task 3 is open: it takes its half hour.
		plan(t, 2, at(22, 15, 0), true)
		plan(t, 3, at(22, 17, 0), true)
		// Task 4 is planned for a day, with no time of day: it takes none.
		plan(t, 4, at(22, 15, 30), false)
		find(t, me, 1, 0)
		starts, _ := offered(t, f)
		assert.Equal(t, []string{"22 15:00-16:00", "22 17:30-18:30", "23 07:00-08:00"}, starts[:3])

		// One with an end takes all of its time, also when it started before now.
		s := db.NewSession()
		_, err := s.Table("tasks").Where("id = ?", 3).Update(map[string]any{"due_date": at(22, 9, 0), "end_date": at(22, 16, 30)})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		find(t, me, 1, 0)
		starts, _ = offered(t, f)
		assert.Equal(t, []string{"22 16:30-17:30", "22 17:00-18:00", "23 07:00-08:00"}, starts[:3])
		s = db.NewSession()
		_, err = s.Table("tasks").Where("id = ?", 3).Update(map[string]any{"due_date": at(22, 17, 0), "end_date": time.Time{}})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		// The task's own time is no time taken: it is the one being moved.
		plan(t, 1, at(22, 15, 0), true)
		find(t, me, 1, 0)
		starts, _ = offered(t, f)
		assert.Equal(t, "22 15:00-16:00", starts[0])
	})

	t.Run("a task that is due has times until then", func(t *testing.T) {
		picks(t, f, 1)
		// Due on Wednesday: until Wednesday is over.
		plan(t, 1, at(23, 9, 0), false)
		find(t, me, 1, 0)
		starts, _ := offered(t, f)
		assert.Equal(t, []string{"22 15:00-16:00", "22 17:30-18:30", "23 07:00-08:00", "23 12:00-13:00", "23 17:00-18:00"}, starts)

		// A day is the task's own place's: Thursday the 24th where midnight
		// is ten in the morning here on Wednesday, is until Thursday is
		// over there, and not until Wednesday is over here.
		plan(t, 1, at(23, 10, 0), false)
		s := db.NewSession()
		_, err := s.Where("task_id = ?", 1).Cols("timezone").Update(&schedule.Schedule{Timezone: "Pacific/Kiritimati"})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		find(t, me, 1, 0)
		starts, _ = offered(t, f)
		assert.Equal(t, "24 07:00-08:00", starts[len(starts)-1], "the 24th there ends at ten on the 24th here")

		// Due at a time: until then.
		plan(t, 1, at(23, 9, 0), true)
		find(t, me, 1, 0)
		starts, _ = offered(t, f)
		assert.Equal(t, []string{"22 15:00-16:00", "22 17:30-18:30", "23 07:00-08:00"}, starts)

		// Overdue, or due before there is a time: the week ahead.
		plan(t, 1, at(20, 9, 0), true)
		find(t, me, 1, 0)
		starts, _ = offered(t, f)
		assert.Len(t, starts, 12)
		plan(t, 1, at(22, 15, 0), true)
		find(t, me, 1, 0)
		starts, _ = offered(t, f)
		assert.Len(t, starts, 12)

		// Due far ahead: two weeks at the most, and still twelve to pick from.
		plan(t, 1, time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC), true)
		find(t, me, 1, 0)
		starts, _ = offered(t, f)
		assert.Len(t, starts, 12)
	})

	t.Run("everyone a task is given to has to be free", func(t *testing.T) {
		picks(t, f, 1)
		// User 2 works on Tuesdays and Wednesdays until six, and sleeps from nine.
		theirs := &findtime.Hours{SleepFrom: 21 * 60, SleepTo: 7 * 60, WorkFrom: 8 * 60, WorkTo: 18 * 60, WorkDays: []int{2, 3}}
		require.NoError(t, saveHours(t, 2, theirs))
		// That is theirs to know until they say otherwise: they sleep when most do, and are named.
		got := find(t, me, 30, 0)
		starts, _ := offered(t, f)
		assert.Equal(t, []string{"22 15:00-16:00", "22 17:30-18:30", "23 07:00-08:00", "23 12:00-13:00"}, starts[:4])
		assert.Equal(t, []string{"user2"}, got.NotSharing)
		// A task of theirs with a time is not looked at either.
		plan(t, 31, at(22, 15, 0), true)
		s := db.NewSession()
		_, err := s.Insert(&models.TaskAssginee{TaskID: 31, UserID: 2})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		find(t, me, 30, 0)
		starts, _ = offered(t, f)
		assert.Equal(t, "22 15:00-16:00", starts[0])

		// Sharing with someone else is not sharing with who asks.
		theirs.SharedWith = []string{"user3"}
		require.NoError(t, saveHours(t, 2, theirs))
		got = find(t, me, 30, 0)
		assert.Equal(t, []string{"user2"}, got.NotSharing)
		// A name is as it is written.
		theirs.SharedWith = []string{"USER1"}
		require.NoError(t, saveHours(t, 2, theirs))
		got = find(t, me, 30, 0)
		assert.Equal(t, []string{"user2"}, got.NotSharing)
		// And it is the account that had it when it was written: one made since is not who was meant.
		theirs.SharedWith = []string{"user1"}
		require.NoError(t, saveHours(t, 2, theirs))
		db1 := db.NewSession()
		_, err = db1.Table("users").Where("id = ?", 1).Update(map[string]any{"created": time.Now().Add(48 * time.Hour)})
		require.NoError(t, err)
		require.NoError(t, db1.Commit())
		db1.Close()
		got = find(t, me, 30, 0)
		assert.Equal(t, []string{"user2"}, got.NotSharing)
		// Saving the hours again, the name as it was, names nobody anew.
		theirs.SleepFrom = 21*60 + 30
		require.NoError(t, saveHours(t, 2, theirs))
		theirs.SleepFrom = 21 * 60
		require.NoError(t, saveHours(t, 2, theirs))
		got = find(t, me, 30, 0)
		assert.Equal(t, []string{"user2"}, got.NotSharing)
		db1 = db.NewSession()
		_, err = db1.Table("users").Where("id = ?", 1).Update(map[string]any{"created": time.Now().Add(-48 * time.Hour)})
		require.NoError(t, err)
		require.NoError(t, db1.Commit())
		db1.Close()
		// Who first asks with the name is who it is from then on: another account that takes the name is not.
		got = find(t, me, 30, 0)
		assert.Empty(t, got.NotSharing)
		// User 2's hours now say whose the name was found to be: someone else with the name is not them.
		kept := hoursOf(t, 2)
		other := person(t, 3)
		other.Username = "user1"
		assert.False(t, findtime.SharesWith(kept, other), "another account that took the name")
		assert.True(t, findtime.SharesWith(kept, person(t, 1)))
		// A bot is none to share with, whatever it is named: its owner can name it anew.
		bot := person(t, 1)
		bot.BotOwnerID = 3
		assert.False(t, findtime.SharesWith(kept, bot))
		// Saving the hours again keeps whose it is.
		require.NoError(t, saveHours(t, 2, theirs))
		assert.False(t, findtime.SharesWith(hoursOf(t, 2), other))
		require.NoError(t, saveHours(t, 2, theirs))
		got = find(t, me, 30, 0)
		starts, _ = offered(t, f)
		assert.Equal(t, "22 18:00-19:00", starts[0], "their task and their work are in the way")
		assert.Empty(t, got.NotSharing)
		plan(t, 31, at(22, 15, 0), false)
		find(t, me, 30, 0)
		starts, _ = offered(t, f)
		assert.Equal(t, []string{"22 18:00-19:00", "23 07:00-08:00", "23 18:00-19:00", "24 07:00-08:00"}, starts[:4])
	})

	t.Run("no time is free: nothing is asked of the model", func(t *testing.T) {
		require.NoError(t, saveHours(t, 1, &findtime.Hours{SleepFrom: 0, SleepTo: 23*60 + 59, WorkDays: []int{}}))
		defer func() { require.NoError(t, saveHours(t, 1, findtime.DefaultHours())) }()
		before := f.Questions()
		got := find(t, me, 30, 0)
		assert.Empty(t, got.Slots)
		assert.NotNil(t, got.Slots)
		assert.Equal(t, before, f.Questions())
	})

	t.Run("one at a time for a person, and for a task of no more people than a few", func(t *testing.T) {
		before := f.Questions()
		release := findtime.Asking(me.ID)
		_, err := findtime.Find(context.Background(), findtime.Asked{TaskID: 1, User: me, Now: now, Zone: time.UTC})
		var busy *findtime.ErrBusy
		require.ErrorAs(t, err, &busy)
		release()
		find(t, me, 1, 0)
		assert.Equal(t, before+1, f.Questions())

		// No more often than someone looking for a time asks, whatever is asked for.
		for i := 1; i < findtime.MaxAsks; i++ {
			_, err := findtime.Find(context.Background(), findtime.Asked{TaskID: 1, User: me, Now: now, Zone: time.UTC, Minutes: 15 + i})
			require.NoError(t, err)
		}
		before = f.Questions()
		_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 1, User: me, Now: now, Zone: time.UTC})
		require.ErrorAs(t, err, new(*findtime.ErrTooOften))
		assert.Equal(t, before, f.Questions())
		// A request that is refused for another reason is none of the twenty.
		findtime.ForgetAsks()
		for range findtime.MaxAsks + 1 {
			_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 99999, User: me, Now: now, Zone: time.UTC})
			require.Error(t, err)
			require.NotErrorAs(t, err, new(*findtime.ErrTooOften))
		}
		for range findtime.MaxAsks {
			_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 1, User: me, Now: now, Zone: time.UTC})
			require.NoError(t, err)
		}
		// Someone else is not kept waiting by that.
		_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 30, User: person(t, 2), Now: now, Zone: time.UTC})
		require.ErrorAs(t, err, new(models.ErrGenericForbidden), "not theirs to change, which is all that is in the way")
		findtime.ForgetAsks()
		before = f.Questions()

		s := db.NewSession()
		for id := int64(3); id <= 12; id++ {
			_, err := s.Insert(&models.TaskAssginee{TaskID: 30, UserID: id})
			require.NoError(t, err)
		}
		require.NoError(t, s.Commit())
		s.Close()
		_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 30, User: me, Now: now, Zone: time.UTC})
		var many *findtime.ErrTooManyPeople
		require.ErrorAs(t, err, &many)
		assert.Equal(t, before, f.Questions())
		s = db.NewSession()
		_, err = s.Where("task_id = ? AND user_id > 2", 30).Delete(&models.TaskAssginee{})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
	})

	t.Run("only for a task one may change", func(t *testing.T) {
		before := f.Questions()
		_, err := findtime.Find(context.Background(), findtime.Asked{TaskID: 1, User: person(t, 13), Now: now, Zone: time.UTC})
		require.True(t, models.IsErrGenericForbidden(err), "%v", err)
		// User 2 has task 30, and may only read it: a time is set by who may change the task.
		_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 30, User: person(t, 2), Now: now, Zone: time.UTC})
		require.True(t, models.IsErrGenericForbidden(err), "%v", err)
		_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 99999, User: me, Now: now, Zone: time.UTC})
		require.Error(t, err)
		assert.Equal(t, before, f.Questions())
	})

	t.Run("a model that gives no answer, and none at all", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.Text("tomorrow at nine") }
		})
		_, err := findtime.Find(context.Background(), findtime.Asked{TaskID: 30, User: me, Now: now, Zone: time.UTC})
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusInternalServerError })
		_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 30, User: me, Now: now, Zone: time.UTC})
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		t.Cleanup(ai.StandIn("", "", nil))
		_, err = findtime.Find(context.Background(), findtime.Asked{TaskID: 30, User: me, Now: now, Zone: time.UTC})
		require.ErrorAs(t, err, new(*ai.ErrNotConfigured))
	})
}

func repeat(r rune, n int) []rune {
	out := make([]rune, n)
	for i := range out {
		out[i] = r
	}
	return out
}

func TestSharedAtOnce(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	me, other := person(t, 1), person(t, 3)
	names := func() []string { return hoursOf(t, 2).SharedWith }

	// A name is taken off the list while it is being tied to its account: it stays off.
	require.NoError(t, saveHours(t, 2, &findtime.Hours{SharedWith: []string{"user1", "user3"}}))
	require.NoError(t, findtime.BindWith(2, me, func() {
		require.NoError(t, saveHours(t, 2, &findtime.Hours{SharedWith: []string{"user3"}}))
	}))
	assert.Equal(t, []string{"user3"}, names())
	assert.False(t, findtime.SharesWith(hoursOf(t, 2), me))

	// Two names are tied at once: both are.
	require.NoError(t, saveHours(t, 2, &findtime.Hours{SharedWith: []string{"user1", "user3"}}))
	require.NoError(t, findtime.BindWith(2, me, func() {
		require.NoError(t, findtime.BindWith(2, other, nil))
	}))
	// The one that lost is tied when asked for again.
	require.NoError(t, findtime.BindWith(2, me, nil))
	taken := person(t, 4)
	for _, name := range []string{"user1", "user3"} {
		taken.Username = name
		assert.False(t, findtime.SharesWith(hoursOf(t, 2), taken), "%s is tied to its account", name)
	}
	assert.True(t, findtime.SharesWith(hoursOf(t, 2), me))
	assert.True(t, findtime.SharesWith(hoursOf(t, 2), other))
	// And a save after a tying keeps it.
	require.NoError(t, saveHours(t, 2, &findtime.Hours{SharedWith: []string{"user1", "user3"}, SleepFrom: 60}))
	taken.Username = "user1"
	assert.False(t, findtime.SharesWith(hoursOf(t, 2), taken))
}

func TestFindWithCalendars(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := aitest.Start(t)
	googletest.Start(t)
	me := person(t, 1)
	picks(t, f, 1)

	t.Run("the calendar of someone who doesn't share is not read", func(t *testing.T) {
		var asked []int64
		defer findtime.Calendars(func(_ context.Context, userID int64, _, _ time.Time) (*google.Events, error) {
			asked = append(asked, userID)
			return &google.Events{}, nil
		})()
		got := find(t, me, 30, 0)
		assert.Equal(t, []int64{1}, asked)
		assert.Equal(t, []string{"user2"}, got.NotSharing)
		assert.Empty(t, got.CalendarsMissing)
	})

	t.Run("someone without a linked account is named, and their hours still count", func(t *testing.T) {
		shared := findtime.DefaultHours()
		shared.SharedWith = []string{"user1"}
		require.NoError(t, saveHours(t, 2, shared))
		got := find(t, me, 30, 0)
		assert.Equal(t, []string{"user1", "user2"}, got.CalendarsMissing)
		assert.Empty(t, got.NotSharing)
		starts, _ := offered(t, f)
		assert.Equal(t, "22 15:00-16:00", starts[0])
	})

	t.Run("what is in a calendar takes its time, for each of the task's people", func(t *testing.T) {
		var asked []int64
		var lock sync.Mutex
		defer findtime.Calendars(func(_ context.Context, userID int64, from, to time.Time) (*google.Events, error) {
			lock.Lock()
			asked = append(asked, userID)
			lock.Unlock()
			assert.Equal(t, at(22, 15, 0), from)
			// A week from the half hour, not from the minute: asked again soon, it is the same stretch.
			assert.Equal(t, at(29, 15, 0), to)
			if userID == 2 {
				return &google.Events{Events: []*google.Event{
					{Start: at(22, 16, 0), End: at(22, 17, 15)},
				}, Failed: []*google.FailedCalendar{{CalendarID: "x", Reason: google.ReasonUnavailable}}}, nil
			}
			return &google.Events{Events: []*google.Event{
				{Start: at(22, 14, 0), End: at(22, 15, 30)},
				// For the whole day: no time of it is taken.
				{Start: at(22, 0, 0), End: at(23, 0, 0), AllDay: true},
				// The task's own event, where it is now.
				{Start: at(22, 17, 30), End: at(22, 18, 0), TaskID: 30},
				// Another task's is like any event.
				{Start: at(23, 7, 0), End: at(23, 7, 30), TaskID: 31},
			}}, nil
		})()
		got := find(t, me, 30, 0)
		starts, document := offered(t, f)
		assert.Equal(t, []string{"22 17:30-18:30", "23 07:30-08:30", "23 12:00-13:00"}, starts[:3])
		slices.Sort(asked)
		assert.Equal(t, []int64{1, 2}, asked)
		assert.Equal(t, []string{"user2"}, got.CalendarsMissing, "one of whose calendars didn't answer")
		assert.NotContains(t, document, "x", "nothing of anyone's calendar goes to the model but the times that are free")
	})

	t.Run("who asked has left while the calendars were read", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer findtime.Calendars(func(context.Context, int64, time.Time, time.Time) (*google.Events, error) {
			cancel()
			return nil, context.Canceled
		})()
		before := f.Questions()
		_, err := findtime.Find(ctx, findtime.Asked{TaskID: 30, User: me, Now: now, Zone: time.UTC})
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, before, f.Questions())
	})
}
