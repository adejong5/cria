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

package schedule_test

import (
	"fmt"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func TestMain(m *testing.M) { criatest.Main(m) }

var doer = &user.User{ID: 1}

// Task 28 (fixtures) repeats every hour by upstream's repeat_after, is due
// 2018-12-02 22:25:24 and starts two days earlier.
const repeatingTask = 28

func saveSchedule(t *testing.T, sch *schedule.Schedule) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	require.NoError(t, schedule.Save(s, doer, sch))
	require.NoError(t, s.Commit())
}

func readTask(t *testing.T, s *xorm.Session) *models.Task {
	t.Helper()
	task := &models.Task{ID: repeatingTask}
	require.NoError(t, task.ReadOne(s, doer))
	return task
}

// Marks the task done the way a client does: read it, flip done, save it all.
func markDone(t *testing.T) *models.Task {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	task := readTask(t, s)
	task.Done = true
	require.NoError(t, task.Update(s, doer))
	require.NoError(t, s.Commit())
	return task
}

func TestSave(t *testing.T) {
	t.Run("a rule clears upstream's repeat", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "RRULE:FREQ=WEEKLY", Timezone: "UTC"})

		s := db.NewSession()
		defer s.Close()
		task := readTask(t, s)
		assert.Zero(t, task.RepeatAfter)
		assert.Equal(t, models.TaskRepeatModeDefault, task.RepeatMode)

		sch, err := schedule.Get(s, repeatingTask)
		require.NoError(t, err)
		assert.Equal(t, "FREQ=WEEKLY", sch.Rule)
		assert.True(t, sch.HasTime)
	})

	t.Run("the saved schedule comes back as stored", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		first := &schedule.Schedule{TaskID: 1, HasTime: true, Rule: "FREQ=DAILY", Timezone: "UTC"}
		require.NoError(t, schedule.Save(s, doer, first))
		assert.False(t, first.Created.IsZero())
		assert.False(t, first.Updated.IsZero())

		again := &schedule.Schedule{TaskID: 1, Rule: "FREQ=WEEKLY", Timezone: "UTC"}
		require.NoError(t, schedule.Save(s, doer, again))
		stored, err := schedule.Get(s, 1)
		require.NoError(t, err)
		assert.True(t, again.Created.Equal(stored.Created), "created %s, stored %s", again.Created, stored.Created)
		assert.True(t, again.Updated.Equal(stored.Updated), "updated %s, stored %s", again.Updated, stored.Updated)
		assert.Equal(t, stored.Rule, again.Rule)

		same := &schedule.Schedule{TaskID: 1, Rule: "FREQ=WEEKLY", Timezone: "UTC"}
		require.NoError(t, schedule.Save(s, doer, same))
		assert.True(t, same.Created.Equal(stored.Created))
		assert.True(t, same.Updated.Equal(stored.Updated))
	})

	t.Run("saving again replaces the schedule", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: 1, HasTime: true, Rule: "FREQ=DAILY", Timezone: "UTC"})
		saveSchedule(t, &schedule.Schedule{TaskID: 1, Timezone: "UTC"})

		s := db.NewSession()
		defer s.Close()
		sch, err := schedule.Get(s, 1)
		require.NoError(t, err)
		assert.False(t, sch.HasTime)
		assert.Empty(t, sch.Rule)
		assert.Equal(t, schedule.RepeatFromDue, sch.RepeatFrom)
	})

	t.Run("the time zone defaults to the server's for a user without one", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: 1})

		s := db.NewSession()
		defer s.Close()
		sch, err := schedule.Get(s, 1)
		require.NoError(t, err)
		assert.NotEmpty(t, sch.Timezone)
	})

	// The fixture task is due in December.
	t.Run("a rule is checked from the task's due date", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, Rule: "FREQ=MONTHLY;INTERVAL=12;BYMONTH=12", Timezone: "UTC"})

		s := db.NewSession()
		defer s.Close()
		var invalid *schedule.ErrInvalidRule
		err := schedule.Save(s, doer, &schedule.Schedule{TaskID: repeatingTask, Rule: "FREQ=MONTHLY;INTERVAL=12;BYMONTH=6", Timezone: "UTC"})
		require.ErrorAs(t, err, &invalid)
		assert.Contains(t, invalid.Reason, "2018-12-02")
	})

	t.Run("a rule is checked from today when the task repeats from completion or has no due date", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		// Every 12th month, in the month two after this one: never, counted
		// from today, and still never if the month changes while this runs.
		twoAhead := (int(time.Now().UTC().Month())+1)%12 + 1
		rule := fmt.Sprintf("FREQ=MONTHLY;INTERVAL=12;BYMONTH=%d", twoAhead)

		s := db.NewSession()
		defer s.Close()
		var invalid *schedule.ErrInvalidRule
		err := schedule.Save(s, doer, &schedule.Schedule{TaskID: repeatingTask, Rule: rule, RepeatFrom: schedule.RepeatFromCompletion, Timezone: "UTC"})
		require.ErrorAs(t, err, &invalid, "repeats from completion")
		err = schedule.Save(s, doer, &schedule.Schedule{TaskID: 1, Rule: rule, Timezone: "UTC"})
		require.ErrorAs(t, err, &invalid, "no due date")
	})

	t.Run("invalid input is refused", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()
		var rule *schedule.ErrInvalidRule
		require.ErrorAs(t, schedule.Save(s, doer, &schedule.Schedule{TaskID: 1, Rule: "FREQ=HOURLY"}), &rule)
		var from *schedule.ErrInvalidRepeatFrom
		require.ErrorAs(t, schedule.Save(s, doer, &schedule.Schedule{TaskID: 1, RepeatFrom: "whenever"}), &from)
		var tz *schedule.ErrInvalidTimezone
		require.ErrorAs(t, schedule.Save(s, doer, &schedule.Schedule{TaskID: 1, Timezone: "Mars/Olympus"}), &tz)
	})

	t.Run("tasks without a schedule are all-day with no rule", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()
		got, err := schedule.GetMany(s, []int64{1, 2})
		require.NoError(t, err)
		require.Len(t, got, 2)
		for _, sch := range got {
			assert.False(t, sch.HasTime)
			assert.Empty(t, sch.Rule)
		}
	})
}

func TestCompletingARepeatingTask(t *testing.T) {
	t.Run("moves it to the next occurrence and reopens it", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=WEEKLY", Timezone: "UTC"})

		s := db.NewSession()
		before := readTask(t, s)
		s.Close()

		task := markDone(t)
		assert.False(t, task.Done)
		assert.False(t, task.DoneAt.IsZero())

		s = db.NewSession()
		defer s.Close()
		after := readTask(t, s)
		assert.False(t, after.Done)
		assert.True(t, after.DueDate.After(time.Now()), "due %s is not in the future", after.DueDate)
		assert.Equal(t, before.DueDate.Weekday(), after.DueDate.Weekday(), "weekly keeps the weekday")
		assert.Equal(t, before.DueDate.Format("15:04:05"), after.DueDate.Format("15:04:05"), "the time of day is kept")
		assert.Equal(t, before.DueDate.Sub(before.StartDate), after.DueDate.Sub(after.StartDate), "the start moves with the due date")
		assert.Zero(t, after.RepeatAfter, "upstream's repeat stays cleared")

		db.AssertExists(t, "task_buckets", map[string]interface{}{"task_id": repeatingTask, "bucket_id": 1}, false)
	})

	t.Run("completes it when the rule has run out", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=WEEKLY;COUNT=1", Timezone: "UTC"})

		task := markDone(t)
		assert.True(t, task.Done)

		s := db.NewSession()
		defer s.Close()
		assert.True(t, readTask(t, s).Done)
	})

	t.Run("counts COUNT down", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=WEEKLY;COUNT=3", Timezone: "UTC"})

		markDone(t)

		s := db.NewSession()
		defer s.Close()
		sch, err := schedule.Get(s, repeatingTask)
		require.NoError(t, err)
		assert.Equal(t, "FREQ=WEEKLY;COUNT=2", sch.Rule)
	})

	t.Run("without a Cria rule upstream's repeat still works", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)

		s := db.NewSession()
		before := readTask(t, s)
		s.Close()

		task := markDone(t)
		assert.False(t, task.Done)
		assert.True(t, task.DueDate.After(before.DueDate))
		assert.Equal(t, int64(3600), task.RepeatAfter)
	})
}

// The rule was fine for the due date it was saved with. Once the due date
// moves it produces nothing; the task can still be completed and stays done.
func TestCompletingATaskWhoseRuleNoLongerMatches(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=MONTHLY;INTERVAL=12;BYMONTH=12", Timezone: "UTC"})

	s := db.NewSession()
	defer s.Close()
	stalled := func() bool {
		sch, err := schedule.Get(s, repeatingTask)
		require.NoError(t, err)
		schedule.MarkStalled([]*schedule.Schedule{sch}, map[int64]time.Time{repeatingTask: readTask(t, s).DueDate}, time.Now())
		require.NotNil(t, sch.RuleStalled)
		return *sch.RuleStalled
	}
	assert.False(t, stalled())

	task := readTask(t, s)
	task.DueDate = task.DueDate.AddDate(0, 1, 0)
	require.NoError(t, task.Update(s, doer))
	require.NoError(t, s.Commit())
	assert.True(t, stalled(), "for the frontend to warn about")

	markDone(t)

	s2 := db.NewSession()
	defer s2.Close()
	assert.True(t, readTask(t, s2).Done)
}

func TestScheduleFollowsTheTask(t *testing.T) {
	t.Run("duplicating copies it", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=DAILY", Timezone: "UTC"})

		s := db.NewSession()
		defer s.Close()
		td := &models.TaskDuplicate{TaskID: repeatingTask}
		require.NoError(t, td.Create(s, doer))
		require.NoError(t, s.Commit())

		sch, err := schedule.Get(s, td.Task.ID)
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY", sch.Rule)
		assert.True(t, sch.HasTime)
	})

	t.Run("duplicating its project copies it", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		files.InitTestFileFixtures(t) // the project's attachments are copied too
		saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=DAILY", Timezone: "UTC"})

		s := db.NewSession()
		defer s.Close()
		pd := &models.ProjectDuplicate{ProjectID: 1}
		can, err := pd.CanCreate(s, doer) // also loads the project Create copies
		require.NoError(t, err)
		require.True(t, can)
		require.NoError(t, pd.Create(s, doer))
		require.NoError(t, s.Commit())

		var copies []*schedule.Schedule
		require.NoError(t, s.Where("task_id <> ?", repeatingTask).Find(&copies))
		require.Len(t, copies, 1)
		assert.Equal(t, "FREQ=DAILY", copies[0].Rule)
		assert.True(t, copies[0].HasTime)
		db.AssertExists(t, "tasks", map[string]interface{}{"id": copies[0].TaskID, "project_id": pd.Project.ID}, false)
	})

	t.Run("deleting the task for good removes it", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		saveSchedule(t, &schedule.Schedule{TaskID: 1, HasTime: true, Timezone: "UTC"})

		s := db.NewSession()
		require.NoError(t, (&models.Task{ID: 1}).Delete(s, doer))
		require.NoError(t, s.Commit())
		s.Close()

		s = db.NewSession()
		defer s.Close()
		trashed := &models.Task{}
		has, err := s.Unscoped().ID(1).Get(trashed)
		require.NoError(t, err)
		require.True(t, has)
		require.NoError(t, trashed.DeletePermanently(s, doer))
		require.NoError(t, s.Commit())

		db.AssertMissing(t, "cria_task_schedules", map[string]interface{}{"task_id": 1})
	})
}

// View 4 is project 1's Kanban view: bucket 3 is its done bucket, bucket 1 its
// default, where task 28 starts.
func TestMovingARepeatingTaskToTheDoneBucket(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=WEEKLY;COUNT=3", Timezone: "UTC"})

	s := db.NewSession()
	defer s.Close()
	move := &models.TaskBucket{TaskID: repeatingTask, BucketID: 3, ProjectViewID: 4, ProjectID: 1}
	require.NoError(t, move.Update(s, doer))
	require.NoError(t, s.Commit())

	after := readTask(t, s)
	assert.False(t, after.Done, "the task reopens for its next occurrence")
	assert.True(t, after.DueDate.After(time.Now()), "due %s is not in the future", after.DueDate)
	db.AssertExists(t, "task_buckets", map[string]interface{}{"task_id": repeatingTask, "project_view_id": 4, "bucket_id": 1}, false)

	sch, err := schedule.Get(s, repeatingTask)
	require.NoError(t, err)
	assert.Equal(t, "FREQ=WEEKLY;COUNT=2", sch.Rule)
}

// An update that carries done=true without naming the field doesn't complete
// the task, so it mustn't use up an occurrence either.
func TestUpdateThatDoesNotNameDoneLeavesTheRuleAlone(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=WEEKLY;COUNT=3", Timezone: "UTC"})

	s := db.NewSession()
	defer s.Close()
	before := readTask(t, s)
	bulk := &models.BulkTask{
		TaskIDs: []int64{repeatingTask},
		Fields:  []string{"title"},
		Values:  &models.Task{Title: "renamed", Done: true},
	}
	require.NoError(t, bulk.Update(s, doer))
	require.NoError(t, s.Commit())

	after := readTask(t, s)
	assert.Equal(t, "renamed", after.Title)
	assert.False(t, after.Done)
	assert.True(t, before.DueDate.Equal(after.DueDate), "the due date moved")

	sch, err := schedule.Get(s, repeatingTask)
	require.NoError(t, err)
	assert.Equal(t, "FREQ=WEEKLY;COUNT=3", sch.Rule)
}

// CalDAV clients sync by the task's updated time, and render from the
// schedule attached to the task when it is read.
func TestScheduleShowsOnTheTask(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	read := func() *models.Task {
		task := readTask(t, s)
		require.NoError(t, schedule.Attach(s, task))
		return task
	}
	before := read()
	assert.Nil(t, before.CriaSchedule, "no stored schedule")

	require.NoError(t, schedule.Save(s, doer, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=WEEKLY", Timezone: "America/New_York"}))
	task := read()
	require.NotNil(t, task.CriaSchedule)
	assert.True(t, task.CriaSchedule.HasTime)
	assert.Equal(t, "FREQ=WEEKLY", task.CriaSchedule.Rule)
	assert.Equal(t, "America/New_York", task.CriaSchedule.Location.String())
	assert.True(t, task.Updated.After(before.Updated), "saving moves the task's updated time")

	_, err := s.Exec("UPDATE tasks SET updated = ? WHERE id = ?", before.Updated, repeatingTask)
	require.NoError(t, err)
	require.NoError(t, schedule.Delete(s, repeatingTask))
	task = read()
	assert.Nil(t, task.CriaSchedule)
	assert.True(t, task.Updated.After(before.Updated), "so does removing it")
}

// A save or a removal that changes nothing must not make every syncing
// client fetch the task again.
func TestUnchangedScheduleLeavesTheTaskAlone(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()

	require.NoError(t, schedule.Delete(s, repeatingTask))
	before := readTask(t, s)

	require.NoError(t, schedule.Save(s, doer, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "FREQ=WEEKLY", Timezone: "UTC"}))
	old := before.Updated.Add(-time.Hour)
	_, err := s.Exec("UPDATE tasks SET updated = ? WHERE id = ?", old, repeatingTask)
	require.NoError(t, err)

	require.NoError(t, schedule.Save(s, doer, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: "RRULE:FREQ=WEEKLY", Timezone: "UTC"}))
	assert.True(t, readTask(t, s).Updated.Equal(old), "the same schedule saved again")

	require.NoError(t, schedule.Delete(s, repeatingTask))
	_, err = s.Exec("UPDATE tasks SET updated = ? WHERE id = ?", old, repeatingTask)
	require.NoError(t, err)
	require.NoError(t, schedule.Delete(s, repeatingTask))
	assert.True(t, readTask(t, s).Updated.Equal(old), "removing a schedule the task no longer has")
}

// A rule the task already has isn't checked again when the rest of the
// schedule changes, even when it no longer fits the due date.
func TestSaveKeepsARuleThatNoLongerFits(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	const everyDecember = "FREQ=MONTHLY;INTERVAL=12;BYMONTH=12"
	saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Rule: everyDecember, Timezone: "UTC"})

	s := db.NewSession()
	defer s.Close()
	task := readTask(t, s)
	task.DueDate = task.DueDate.AddDate(0, 1, 0)
	require.NoError(t, task.Update(s, doer))

	// Written another way, it is still the rule the task has.
	sch := &schedule.Schedule{TaskID: repeatingTask, HasTime: false, Rule: "RRULE:interval=12;freq=monthly;bymonth=12", Timezone: "UTC"}
	require.NoError(t, schedule.Save(s, doer, sch))
	assert.False(t, sch.HasTime)
	assert.Equal(t, everyDecember, sch.Rule)
	require.NotNil(t, sch.RuleStalled)
	assert.True(t, *sch.RuleStalled, "and the answer says the rule is stalled")

	var invalid *schedule.ErrInvalidRule
	err := schedule.Save(s, doer, &schedule.Schedule{TaskID: repeatingTask, Rule: "FREQ=MONTHLY;INTERVAL=12;BYMONTH=11", Timezone: "UTC"})
	require.ErrorAs(t, err, &invalid, "a new rule is still checked")
}

// Loading upstream's fixtures empties Cria's tables, so a test never sees the
// rows an earlier one left: a new task could otherwise get the ID of one
// whose schedule is still stored.
func TestLoadingFixturesEmptiesTheScheduleTable(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Timezone: "UTC"})

	db.LoadAndAssertFixtures(t)

	s := db.NewSession()
	defer s.Close()
	left, err := s.Count(&schedule.Schedule{})
	require.NoError(t, err)
	assert.Zero(t, left)
}

// More tasks than one query asks for: the schedule is found in whichever
// part its task falls.
func TestAttachManyTasks(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	saveSchedule(t, &schedule.Schedule{TaskID: repeatingTask, HasTime: true, Timezone: "UTC"})

	const many = 1200
	tasks := make([]*models.Task, 0, many+1)
	for id := int64(1_000_000); id < 1_000_000+many; id++ {
		tasks = append(tasks, &models.Task{ID: id})
	}
	last := &models.Task{ID: repeatingTask}
	tasks = append(tasks, last)

	s := db.NewSession()
	defer s.Close()
	require.NoError(t, schedule.Attach(s, tasks...))
	require.NotNil(t, last.CriaSchedule)
	assert.True(t, last.CriaSchedule.HasTime)
	assert.Nil(t, tasks[0].CriaSchedule)
}
