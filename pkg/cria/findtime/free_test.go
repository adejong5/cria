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
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/findtime"
	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/cria/google/googletest"
	"code.vikunja.io/api/pkg/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stretches writes free times as "22 15:00-22:00", and "-23 01:00" for one that ends on another day.
func stretches(free *findtime.Free) []string {
	out := []string{}
	for _, each := range free.Stretches {
		end := each.End.Format("15:04")
		if each.End.Day() != each.Start.Day() {
			end = each.End.Format("2 15:04")
		}
		out = append(out, each.Start.Format("2 15:04")+"-"+end)
	}
	return out
}

// Now is a Tuesday, five past two.
func TestFreeOf(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	me := person(t, 1)
	free := func(t *testing.T, asked findtime.FreeAsked) *findtime.Free {
		t.Helper()
		findtime.ForgetAsks()
		asked.User, asked.Now, asked.Zone = me, now, time.UTC
		got, err := findtime.FreeOf(context.Background(), asked)
		require.NoError(t, err)
		return got
	}

	t.Run("the week ahead, whole free stretches, outside the hours kept free", func(t *testing.T) {
		got := free(t, findtime.FreeAsked{Minutes: 180})
		assert.Equal(t, []string{
			"22 15:00-22:00", "23 07:00-22:00", "24 07:00-22:00", "25 07:00-22:00",
			"26 07:00-22:00", "27 07:00-22:00", "28 07:00-22:00", "29 07:00-15:00",
		}, stretches(got))
		assert.Equal(t, at(22, 15, 0), got.From)
		assert.Equal(t, at(29, 15, 0), got.To)
		assert.True(t, got.CalendarSeen, "a server without Google has no calendar that is missing")
	})

	t.Run("only the days and the hours of the day that are asked for", func(t *testing.T) {
		got := free(t, findtime.FreeAsked{Minutes: 180, To: at(25, 0, 0), Earliest: 9 * 60, Latest: 16*60 + 30})
		// Tuesday has an hour and a half of those hours left: too short.
		assert.Equal(t, []string{"23 09:00-16:30", "24 09:00-16:30"}, stretches(got))

		got = free(t, findtime.FreeAsked{Minutes: 60, From: at(24, 0, 0), To: at(25, 0, 0), Latest: 9 * 60})
		assert.Equal(t, []string{"24 07:00-09:00"}, stretches(got))
	})

	t.Run("nothing in what is past, or further ahead than times are found", func(t *testing.T) {
		got := free(t, findtime.FreeAsked{Minutes: 60, From: at(1, 0, 0), To: at(22, 17, 0)})
		assert.Equal(t, []string{"22 15:00-17:00"}, stretches(got))

		got = free(t, findtime.FreeAsked{Minutes: 60, From: at(1, 0, 0), To: at(22, 15, 30)})
		assert.Empty(t, got.Stretches, "half an hour is left of it")

		// A week from the first day, when only that is said.
		got = free(t, findtime.FreeAsked{Minutes: 600 - 120, From: at(28, 0, 0)})
		assert.Equal(t, at(28, 0, 0), got.From)
		assert.Equal(t, time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC), got.To)
		assert.Len(t, got.Stretches, 7)
		// And never past the days times are found in.
		got = free(t, findtime.FreeAsked{Minutes: 60, From: time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)})
		assert.Equal(t, time.Date(2027, 1, 5, 15, 0, 0, 0, time.UTC), got.To)
		assert.Equal(t, []string{"3 07:00-22:00", "4 07:00-22:00", "5 07:00-15:00"}, stretches(got))

		far := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
		got = free(t, findtime.FreeAsked{Minutes: 60, To: far})
		assert.Equal(t, time.Date(2027, 1, 5, 15, 0, 0, 0, time.UTC), got.To)
		assert.Len(t, got.Stretches, 15)
	})

	t.Run("late in the day, a day that is over before a time could start", func(t *testing.T) {
		findtime.ForgetAsks()
		got, err := findtime.FreeOf(context.Background(), findtime.FreeAsked{User: me, Now: at(22, 23, 40), Zone: time.UTC, Minutes: 60, To: at(23, 0, 0)})
		require.NoError(t, err)
		assert.Empty(t, got.Stretches)
		assert.Equal(t, at(23, 0, 30), got.From)
		assert.Equal(t, got.From, got.To, "never to before from")
	})

	t.Run("a planned task and the person's own hours take their time", func(t *testing.T) {
		// Task 30 is given to users 1 and 2.
		plan(t, 30, at(23, 10, 0), true)
		hours := findtime.DefaultHours()
		hours.WorkDays, hours.WorkFrom, hours.WorkTo = []int{3}, 13*60, 17*60
		require.NoError(t, saveHours(t, 1, hours))
		got := free(t, findtime.FreeAsked{Minutes: 120, To: at(24, 0, 0)})
		// Wednesday: up at seven, the task at ten for half an hour, work from one to five.
		assert.Equal(t, []string{"22 15:00-22:00", "23 07:00-10:00", "23 10:30-13:00", "23 17:00-22:00"}, stretches(got))
	})

	t.Run("a length no task is planned for, or hours it doesn't fit in", func(t *testing.T) {
		for _, asked := range []findtime.FreeAsked{
			{Minutes: 5}, {Minutes: 1000}, {Minutes: 120, Earliest: 9 * 60, Latest: 10 * 60}, {Minutes: 60, Latest: 25 * 60}, {Minutes: 60, Earliest: -1},
			{Minutes: 120, Earliest: 23 * 60}, {Minutes: 15, Earliest: 24 * 60},
		} {
			asked.User, asked.Now, asked.Zone = me, now, time.UTC
			_, err := findtime.FreeOf(context.Background(), asked)
			assert.ErrorAs(t, err, new(*findtime.ErrInvalidLength), "%+v", asked)
		}
	})

	t.Run("asked too often", func(t *testing.T) {
		findtime.ForgetAsks()
		defer findtime.ForgetAsks()
		asked := findtime.FreeAsked{User: me, Now: now, Zone: time.UTC}
		for range findtime.MaxAsks {
			_, err := findtime.FreeOf(context.Background(), asked)
			require.NoError(t, err)
		}
		_, err := findtime.FreeOf(context.Background(), asked)
		require.ErrorAs(t, err, new(*findtime.ErrTooOften))
		// Nothing to look in is nothing read: it doesn't count.
		_, err = findtime.FreeOf(context.Background(), findtime.FreeAsked{User: me, Now: now, Zone: time.UTC, To: at(22, 15, 10)})
		require.NoError(t, err)
	})
}

func TestFreeOfWithCalendars(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	googletest.Start(t)
	me := person(t, 1)
	asked := findtime.FreeAsked{User: me, Now: now, Zone: time.UTC, Minutes: 120, To: at(24, 0, 0)}

	t.Run("no linked account: said, and the hours still count", func(t *testing.T) {
		findtime.ForgetAsks()
		got, err := findtime.FreeOf(context.Background(), asked)
		require.NoError(t, err)
		assert.False(t, got.CalendarSeen)
		assert.Equal(t, []string{"22 15:00-22:00", "23 07:00-22:00"}, stretches(got))
	})

	t.Run("what is in the person's own calendar takes its time, and nobody else's is read", func(t *testing.T) {
		findtime.ForgetAsks()
		var read []int64
		defer findtime.Calendars(func(_ context.Context, userID int64, from, to time.Time) (*google.Events, error) {
			read = append(read, userID)
			assert.Equal(t, at(22, 15, 0), from)
			assert.Equal(t, at(24, 0, 0), to)
			return &google.Events{Events: []*google.Event{
				{Start: at(23, 12, 0), End: at(23, 13, 0)},
				{Start: at(23, 0, 0), End: at(24, 0, 0), AllDay: true},
			}}, nil
		})()
		got, err := findtime.FreeOf(context.Background(), asked)
		require.NoError(t, err)
		assert.True(t, got.CalendarSeen)
		assert.Equal(t, []int64{1}, read)
		assert.Equal(t, []string{"22 15:00-22:00", "23 07:00-12:00", "23 13:00-22:00"}, stretches(got))
	})

	t.Run("who asked has left while the calendar was read", func(t *testing.T) {
		findtime.ForgetAsks()
		ctx, cancel := context.WithCancel(context.Background())
		defer findtime.Calendars(func(context.Context, int64, time.Time, time.Time) (*google.Events, error) {
			cancel()
			return nil, context.Canceled
		})()
		_, err := findtime.FreeOf(ctx, asked)
		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestFreeOfWithOthers(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	googletest.Start(t)
	me := person(t, 1)
	asked := findtime.FreeAsked{User: me, Now: now, Zone: time.UTC, Minutes: 120, To: at(24, 0, 0)}
	// The second person is up late, and shares their time with who asks. The third has hours too, and shares with nobody.
	late := findtime.DefaultHours()
	late.SleepFrom, late.SleepTo = 0, 9*60
	late.SharedWith = []string{"user1", "user11"}
	require.NoError(t, findtime.SaveHours(2, late))
	early := findtime.DefaultHours()
	early.SleepFrom, early.SleepTo = 12*60, 11*60
	require.NoError(t, findtime.SaveHours(3, early))

	read := func(events map[int64][]*google.Event) (who *[]int64, restore func()) {
		who = &[]int64{}
		var lock sync.Mutex
		return who, findtime.Calendars(func(_ context.Context, userID int64, _, _ time.Time) (*google.Events, error) {
			lock.Lock()
			defer lock.Unlock()
			*who = append(*who, userID)
			slices.Sort(*who)
			return &google.Events{Events: events[userID]}, nil
		})
	}

	t.Run("someone who shares their time: their calendar, their hours, and when both are free", func(t *testing.T) {
		findtime.ForgetAsks()
		who, restore := read(map[int64][]*google.Event{
			1: {{Start: at(23, 12, 0), End: at(23, 13, 0)}},
			2: {{Start: at(23, 15, 0), End: at(23, 19, 0)}},
		})
		defer restore()
		with := asked
		with.With = []string{"user2"}
		got, err := findtime.FreeOf(context.Background(), with)
		require.NoError(t, err)
		assert.Equal(t, []int64{1, 2}, *who)
		assert.Empty(t, got.NotShared)
		assert.Empty(t, got.CalendarsMissing)
		// A few times of the length, of both days, and not every stretch that is free: the second's
		// days are not to be read off. The second is up from nine.
		assert.Equal(t, []string{"22 15:00-17:00", "22 17:00-19:00", "23 09:00-11:00"}, stretches(got))
		assert.True(t, got.More)
		assert.True(t, got.Picked)
	})

	t.Run("someone who doesn't, and a name that is nobody's: nothing of theirs is read, and they are said alike", func(t *testing.T) {
		findtime.ForgetAsks()
		who, restore := read(nil)
		defer restore()
		with := asked
		with.With = []string{"user3", "nobody-by-this-name", " User2 ", "user2", "user1", "", "USER3", "NOBODY-by-this-name", "User1"}
		got, err := findtime.FreeOf(context.Background(), with)
		require.NoError(t, err)
		// The second also by a capital the model gave the name, once. A name in other capitals is said once,
		// whether it is someone's or nobody's: that tells nothing of which. Who asks is no one else.
		assert.Equal(t, []int64{1, 2}, *who)
		assert.Equal(t, []string{"user3", "nobody-by-this-name"}, got.NotShared)
		// The third's own hours, which would leave nothing, are not looked at: they sleep when most do.
		assert.Equal(t, []string{"22 15:00-17:00", "22 17:00-19:00", "23 09:00-11:00"}, stretches(got))
	})

	t.Run("someone who shares their time with a person who could give them no task: nothing of theirs is read", func(t *testing.T) {
		findtime.ForgetAsks()
		who, restore := read(nil)
		defer restore()
		// The eleventh has no list with the second that they can add tasks to.
		got, err := findtime.FreeOf(context.Background(), findtime.FreeAsked{User: person(t, 11), Now: now, Zone: time.UTC, Minutes: 120, To: at(24, 0, 0), With: []string{"User2"}})
		require.NoError(t, err)
		assert.Equal(t, []int64{11}, *who)
		// By the name as it was asked for: how the account writes it is not said.
		assert.Equal(t, []string{"User2"}, got.NotShared)
		// Their own days, whole: nobody else's are in them.
		assert.Equal(t, []string{"22 15:00-22:00", "23 07:00-22:00"}, stretches(got))
		assert.False(t, got.More)
		assert.False(t, got.Picked, "nobody else's time was looked at")
	})

	t.Run("a calendar of someone else's that can't be read is said by their name", func(t *testing.T) {
		findtime.ForgetAsks()
		defer findtime.Calendars(func(_ context.Context, userID int64, _, _ time.Time) (*google.Events, error) {
			if userID == 2 {
				return nil, &google.ErrNotLinked{}
			}
			return &google.Events{}, nil
		})()
		with := asked
		with.With = []string{"user2"}
		got, err := findtime.FreeOf(context.Background(), with)
		require.NoError(t, err)
		assert.True(t, got.CalendarSeen)
		assert.Equal(t, []string{"user2"}, got.CalendarsMissing)
	})

	t.Run("where no time is looked for, nobody is looked at, and nothing is said of anyone", func(t *testing.T) {
		findtime.ForgetAsks()
		who, restore := read(nil)
		defer restore()
		with := asked
		// Late in the last day asked for: it is over before a time could start.
		with.Now, with.To = at(22, 23, 10), at(23, 0, 0)
		with.With = []string{"user2", "user3", "nobody-by-this-name"}
		got, err := findtime.FreeOf(context.Background(), with)
		require.NoError(t, err)
		assert.Empty(t, *who)
		assert.Empty(t, got.Stretches)
		assert.Empty(t, got.NotShared)
	})

	t.Run("with others, who asks names no hours of the day and no part of a day, whoever the others are", func(t *testing.T) {
		findtime.ForgetAsks()
		who, restore := read(nil)
		defer restore()
		var narrow *findtime.ErrNarrowHours
		for _, name := range []string{"user2", "user3", "nobody-by-this-name"} {
			with := asked
			with.Earliest, with.Latest, with.With = 8*60, 20*60, []string{name}
			_, err := findtime.FreeOf(context.Background(), with)
			require.ErrorAs(t, err, &narrow, name)
		}
		assert.Empty(t, *who)
		// Their own time is theirs to ask for by the quarter of an hour.
		own := asked
		own.Minutes, own.Earliest, own.Latest, own.With = 15, 10*60, 10*60+15, []string{"user1"}
		got, err := findtime.FreeOf(context.Background(), own)
		require.NoError(t, err)
		assert.Equal(t, []string{"23 10:00-10:15"}, stretches(got))
		// Daylight is one thing that can be asked for with others.
		light := asked
		light.Earliest, light.Latest, light.With = findtime.LightFrom, findtime.LightTo, []string{"user2"}
		got, err = findtime.FreeOf(context.Background(), light)
		require.NoError(t, err)
		assert.Equal(t, []string{"23 09:00-11:00", "23 12:00-14:00"}, stretches(got))
		// A day that is asked for from its middle is looked at from its beginning, and to its end.
		part := asked
		part.From, part.To, part.With = at(23, 13, 0), at(23, 14, 0), []string{"user2"}
		got, err = findtime.FreeOf(context.Background(), part)
		require.NoError(t, err)
		assert.Equal(t, at(23, 0, 0), got.From)
		assert.Equal(t, at(24, 0, 0), got.To)
	})

	t.Run("no more people than calendars are read of", func(t *testing.T) {
		findtime.ForgetAsks()
		with := asked
		for i := range findtime.MaxPeople {
			with.With = append(with.With, fmt.Sprintf("someone%d", i))
		}
		_, err := findtime.FreeOf(context.Background(), with)
		var many *findtime.ErrTooManyPeople
		require.ErrorAs(t, err, &many)
	})
}
