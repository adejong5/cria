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
	"context"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/builder"
)

func TestCriaSharedProjects(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()

	// 3 is shared with a person and with a team, 9 with a person, 6 with a
	// team, and 1 and 12 with nobody. 9999 is no list.
	shared, err := CriaSharedProjects(s, []int64{1, 3, 6, 9, 12, 9999})
	require.NoError(t, err)
	assert.Equal(t, map[int64]bool{3: true, 6: true, 9: true}, shared)

	none, err := CriaSharedProjects(s, nil)
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestCriaProjectTitles(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()

	titles, err := CriaProjectTitles(s, 1, 500)
	require.NoError(t, err)
	// The same projects the project list gives, without its pseudo projects.
	listed, _, err := getAllProjectsForUser(s, 1, &projectOptions{page: 1, perPage: 500})
	require.NoError(t, err)
	want := make([]string, 0, len(listed))
	for _, project := range listed {
		want = append(want, project.Title)
	}
	assert.Equal(t, want, titles)
	assert.Contains(t, titles, "Test1")
	assert.NotContains(t, titles, "Test22 archived individually")
	assert.NotContains(t, titles, "testfilter1", "a saved filter is no project")

	few, err := CriaProjectTitles(s, 1, 2)
	require.NoError(t, err)
	assert.Equal(t, want[:2], few)

	// Someone else's projects are not theirs to hear of.
	other, err := CriaProjectTitles(s, 13, 500)
	require.NoError(t, err)
	assert.NotContains(t, other, "Test1")
}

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

	// Upstream's query fails as a whole on such a user.
	t.Run("someone else's time zone that doesn't load stops no one", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		// Task 35, which user 2 follows, is overdue too, in a project that
		// is no longer archived. User 2 has reminders on.
		_, err := s.ID(35).Cols("due_date").Update(&Task{DueDate: nine.AddDate(0, -1, 0)})
		require.NoError(t, err)
		_, err = s.ID(21).Cols("is_archived").Update(&Project{})
		require.NoError(t, err)
		_, err = s.ID(2).Cols("timezone", "overdue_tasks_reminders_enabled").
			Update(&user.User{Timezone: "Nowhere/Land", OverdueTasksRemindersEnabled: true})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		due := at(t, nine, nil)
		require.Len(t, due, 1)
		assert.Equal(t, int64(1), due[0].UserID)

		// What is avoided: the query as upstream's job runs it. If this
		// stops failing, CriaOverdueTasks needn't leave those users out.
		s = db.NewSession()
		defer s.Close()
		_, err = getUndoneOverdueTasks(s, nine, builder.Eq{"users.overdue_tasks_reminders_enabled": true})
		require.Error(t, err)
	})

	t.Run("not the user whose own time zone doesn't load", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		_, err := s.ID(1).Cols("timezone").Update(&user.User{Timezone: "Nowhere/Land"})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		for _, minutes := range []int{-1, 0, 1} {
			assert.Empty(t, at(t, nine.Add(time.Duration(minutes)*time.Minute), nil))
		}
		// Asked directly: no one is due, and the zone is named.
		s = db.NewSession()
		defer s.Close()
		anyone, unloadable, err := criaOverdueTimeIsNow(s, nine, builder.Eq{"users.id": 1})
		require.NoError(t, err)
		assert.False(t, anyone)
		assert.Equal(t, []string{"Nowhere/Land"}, unloadable)
	})
}

// criaOverdueTimeFalls is criaOverdueTimeFallsIn by the time zone's name, as
// the job asks it; false for a zone that doesn't load.
func criaOverdueTimeFalls(now time.Time, timezone, at string) bool {
	tz, loads := criaOverdueZone(timezone)
	return loads && criaOverdueTimeFallsIn(now, tz, at)
}

// criaOverdueTimeFalls copies upstream's rule for a user's time of day. If
// it said no where upstream's query finds the user, pushes would stop
// without an error.
func TestCriaOverdueTimeAgreesWithUpstream(t *testing.T) {
	// User 1 alone, who has an overdue task: then the two agree exactly.
	cond := builder.And(builder.Eq{"users.overdue_tasks_reminders_enabled": true}, builder.Eq{"users.id": 1})
	day := time.Date(2018, time.December, 1, 0, 0, 0, 0, time.UTC)

	for _, setting := range []struct {
		timezone, at string
		days         int
	}{
		{"", "09:00", 1},
		{"Europe/Berlin", "10:30", 1},
		{"America/New_York", "7:05", 1},
		{"Asia/Kolkata", "23:59", 1},
		{"Pacific/Auckland", "00:00", 1},
		{"", "25:99", 0}, // no time of day: never, for both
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
			for minute := range 24 * 60 {
				now := day.Add(time.Duration(minute)*time.Minute + 17*time.Second)
				mine := criaOverdueTimeFalls(now, setting.timezone, setting.at)
				// Upstream's query is the slow one: it is asked where the
				// copy says yes, and every two hours where it says no.
				if !mine && minute%120 != 0 {
					continue
				}
				uts, err := getUndoneOverdueTasks(s, now, cond)
				require.NoError(t, err)
				assert.Equal(t, len(uts) > 0, mine, "at %s", now)
				if len(uts) > 0 {
					found++
				}
			}
			assert.Equal(t, setting.days, found, "once a day")

			// And with the database: the user's own settings are read.
			due, err := CriaOverdueTasks(s, day.Add(9*time.Hour), cond)
			require.NoError(t, err)
			assert.Equal(t, setting.at == "09:00", len(due) == 1)
		})
	}
}

func TestCriaOverdueTimeWithATimeZoneThatDoesNotLoad(t *testing.T) {
	day := time.Date(2018, time.December, 1, 0, 0, 0, 0, time.UTC)
	for minute := range 24 * 60 {
		now := day.Add(time.Duration(minute) * time.Minute)
		require.False(t, criaOverdueTimeFalls(now, "Nowhere/Land", "09:00"), "at %s", now)
	}
}

// An import's assignment notifies nobody: the listener is done before it
// reads anything, also of a task that isn't there.
func TestCriaQuietAssignmentNotifiesNobody(t *testing.T) {
	doer := &user.User{ID: 1}
	events.TestListener(t, &TaskAssigneeCreatedEvent{Task: &Task{ID: 999999}, Assignee: doer, Doer: doer, CriaQuiet: true}, &SendTaskAssignedNotification{})
}

// Task 2 is in project 1 and user 1 follows it. A delete tells them, a
// quiet one (CriaDeleteTaskQuietly) doesn't, and both have their event.
func TestCriaQuietDeleteNotifiesNobody(t *testing.T) {
	told := func(t *testing.T) int64 {
		t.Helper()
		s := db.NewSession()
		defer s.Close()
		n, err := s.Table("notifications").Where("notifiable_id = ? AND name = ?", 1, (&TaskDeletedNotification{}).Name()).Count()
		require.NoError(t, err)
		return n
	}
	doer := &user.User{ID: 2, Username: "user2"}

	db.LoadAndAssertFixtures(t)
	before := told(t)
	events.TestListener(t, &TaskDeletedEvent{Task: &Task{ID: 2, ProjectID: 1, Title: "Gone"}, Doer: doer, CriaQuiet: true}, &SendTaskDeletedNotification{})
	assert.Equal(t, before, told(t), "a quiet delete tells nobody")
	events.TestListener(t, &TaskDeletedEvent{Task: &Task{ID: 2, ProjectID: 1, Title: "Gone"}, Doer: doer}, &SendTaskDeletedNotification{})
	assert.Equal(t, before+1, told(t), "any other tells who follows the task")

	for _, quiet := range []bool{true, false} {
		db.LoadAndAssertFixtures(t)
		events.ClearDispatchedEvents()
		s := db.NewSession()
		if quiet {
			require.NoError(t, CriaDeleteTaskQuietly(s, &user.User{ID: 1}, 2))
		} else {
			require.NoError(t, (&Task{ID: 2}).Delete(s, &user.User{ID: 1}))
		}
		require.NoError(t, s.Commit())
		events.DispatchPending(context.Background(), s)
		s.Close()
		deleted := events.GetDispatchedEvents((&TaskDeletedEvent{}).Name())
		require.Len(t, deleted, 1)
		assert.Equal(t, quiet, deleted[0].(*TaskDeletedEvent).CriaQuiet)
	}
}

func TestCriaQuietCreateNotifiesNobody(t *testing.T) {
	told := func(t *testing.T) int64 {
		t.Helper()
		s := db.NewSession()
		defer s.Close()
		n, err := s.Table("notifications").Count()
		require.NoError(t, err)
		return n
	}
	doer := &user.User{ID: 2, Username: "user2"}
	// User 1 is named in it.
	task := func() *Task {
		return &Task{ID: 2, ProjectID: 1, Title: "New", Description: `<p><mention-user data-id="user1">@user1</mention-user> look</p>`}
	}

	db.LoadAndAssertFixtures(t)
	before := told(t)
	events.TestListener(t, &TaskCreatedEvent{Task: task(), Doer: doer, CriaQuiet: true}, &SendTaskCreatedNotification{})
	events.TestListener(t, &TaskCreatedEvent{Task: task(), Doer: doer, CriaQuiet: true}, &HandleTaskCreateMentions{})
	assert.Equal(t, before, told(t), "a quiet creation tells nobody")
	events.TestListener(t, &TaskCreatedEvent{Task: task(), Doer: doer}, &HandleTaskCreateMentions{})
	assert.Greater(t, told(t), before, "any other tells who is named in it")

	db.LoadAndAssertFixtures(t)
	events.ClearDispatchedEvents()
	s := db.NewSession()
	defer s.Close()
	// With an importer's own id for a bucket, which is none of the project's.
	tasks := []*Task{{Title: "One", Done: true, Assignees: []*user.User{{ID: 2}}, BucketID: 987654}, {Title: "Two"}}
	require.NoError(t, CriaCreateTasksQuietly(s, 1, tasks, &user.User{ID: 1}))
	require.NoError(t, s.Commit())
	events.DispatchPending(context.Background(), s)
	created := events.GetDispatchedEvents((&TaskCreatedEvent{}).Name())
	require.Len(t, created, 2)
	for _, e := range created {
		assert.True(t, e.(*TaskCreatedEvent).CriaQuiet)
	}
	for _, task := range tasks {
		assert.NotZero(t, task.ID)
		assert.Equal(t, int64(1), task.ProjectID)
		assigned, err := s.Where("task_id = ?", task.ID).Count(&TaskAssginee{})
		require.NoError(t, err)
		assert.Zero(t, assigned, "nobody is assigned")
	}
}
