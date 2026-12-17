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
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/builder"
)

// User 1 owns project 1 and has no access to project 2 (fixtures).
func TestCriaReadableProjects(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	t.Run("agrees with Project.CanRead", func(t *testing.T) {
		ids := []int64{1, 2, 3}
		readable, err := CriaReadableProjects(s, u, ids)
		require.NoError(t, err)
		for _, id := range ids {
			can, _, err := (&Project{ID: id}).CanRead(s, u)
			require.NoError(t, err)
			assert.Equal(t, can, readable[id], "project %d", id)
		}
		assert.True(t, readable[1])
		assert.False(t, readable[2])
	})

	t.Run("a missing project is not readable and doesn't fail the rest", func(t *testing.T) {
		readable, err := CriaReadableProjects(s, u, []int64{1, 999999})
		require.NoError(t, err)
		assert.True(t, readable[1])
		assert.False(t, readable[999999])
	})
}

// In the fixtures, user 1's time of day for overdue reminders is 9:00 UTC,
// and on 1 December 2018 tasks 6 and 5 are overdue for them.
func TestCriaOverdueTasks(t *testing.T) {
	nine := time.Date(2018, time.December, 1, 9, 0, 0, 0, time.UTC)
	at := func(t *testing.T, now time.Time, users builder.Cond) []*CriaOverdue {
		t.Helper()
		s := db.NewSession()
		defer s.Close()
		due, err := CriaOverdueTasks(s, now, users)
		require.NoError(t, err)
		return due
	}

	t.Run("at the user's time of day", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		due := at(t, nine.Add(20*time.Second), nil)
		require.Len(t, due, 1)
		assert.Equal(t, int64(1), due[0].UserID)
		assert.Equal(t, []int64{6, 5}, due[0].TaskIDs, "the one overdue longest first")

		assert.Empty(t, at(t, nine.Add(-time.Minute), nil))
		assert.Empty(t, at(t, nine.Add(time.Minute), nil))
	})

	t.Run("only the users asked about", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		assert.Len(t, at(t, nine, builder.Eq{"users.id": 1}), 1)
		assert.Empty(t, at(t, nine, builder.Eq{"users.id": 2}))
	})

	t.Run("in the user's time zone", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		_, err := s.ID(1).Cols("timezone", "overdue_tasks_reminders_time").
			Update(&user.User{Timezone: "Europe/Berlin", OverdueTasksRemindersTime: "10:30"})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		assert.Empty(t, at(t, nine, nil))
		// 10:30 in Berlin is 9:30 UTC in December.
		assert.Len(t, at(t, nine.Add(30*time.Minute), nil), 1)
	})

	t.Run("not with the reminders off", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		_, err := s.ID(1).Cols("overdue_tasks_reminders_enabled").Update(&user.User{})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		assert.Empty(t, at(t, nine, nil))
	})
}

// criaOverdueTimeIsNow copies upstream's rule for a user's time of day. It
// may say yes where upstream's query finds no one, never the other way:
// then pushes would stop without an error.
func TestCriaOverdueTimeAgreesWithUpstream(t *testing.T) {
	// User 1 alone, who has an overdue task: then the copy is exact.
	cond := builder.And(builder.Eq{"users.overdue_tasks_reminders_enabled": true}, builder.Eq{"users.id": 1})
	day := time.Date(2018, time.December, 1, 0, 0, 0, 0, time.UTC)

	for _, setting := range []struct{ timezone, at string }{
		{"", "09:00"},
		{"Europe/Berlin", "10:30"},
		{"America/New_York", "7:05"},
		{"Asia/Kolkata", "23:59"},
		{"Pacific/Auckland", "00:00"},
	} {
		t.Run(setting.timezone+" "+setting.at, func(t *testing.T) {
			db.LoadAndAssertFixtures(t)
			s := db.NewSession()
			defer s.Close()
			_, err := s.ID(1).Cols("timezone", "overdue_tasks_reminders_time").
				Update(&user.User{Timezone: setting.timezone, OverdueTasksRemindersTime: setting.at})
			require.NoError(t, err)
			// Overdue whatever the hour, in any zone.
			_, err = s.Table("tasks").Where("id = ?", 5).Update(map[string]any{"due_date": "2018-11-01 00:00:00"})
			require.NoError(t, err)

			found := 0
			for minute := range 2 * 24 * 60 {
				now := day.Add(time.Duration(minute)*time.Minute + 17*time.Second)
				mine, err := criaOverdueTimeIsNow(s, now, cond)
				require.NoError(t, err)
				if !mine && minute%30 != 0 {
					continue // sampled: upstream's query is the slow one
				}
				uts, err := getUndoneOverdueTasks(s, now, cond)
				require.NoError(t, err)
				if len(uts) > 0 {
					found++
					assert.True(t, mine, "upstream finds a user due at %s, the copy doesn't", now)
				}
				assert.Equal(t, len(uts) > 0, mine, "at %s", now)
			}
			assert.Equal(t, 2, found, "once a day")
		})
	}
}
