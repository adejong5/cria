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

package imported_test

import (
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/imported"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/migration"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

// An import of nothing shared: its tasks get their schedules and comments.
func TestOwnTasks(t *testing.T) {
	setup(t)

	due := time.Date(2031, time.March, 3, 9, 0, 0, 0, time.UTC)
	posted := time.Date(2025, time.December, 1, 10, 0, 0, 0, time.UTC)
	timed := &models.TaskWithComments{Task: models.Task{Title: "At nine", DueDate: due, Reminders: []*models.TaskReminder{
		{Reminder: due.Add(-30 * time.Minute), RelativePeriod: -30 * 60, RelativeTo: models.ReminderRelationDueDate},
	}}}
	part := &models.Task{Title: "Part", DueDate: due}
	timed.RelatedTasks = models.RelatedTaskMap{models.RelationKindSubtask: {part}}
	allDay := &models.TaskWithComments{Task: models.Task{Title: "That day", DueDate: due}}
	// Not created: it has no title.
	nameless := &models.TaskWithComments{Task: models.Task{DueDate: due}}
	created := []*models.ProjectWithTasksAndBuckets{{
		Project: models.Project{Title: "Own"},
		Tasks:   []*models.TaskWithComments{timed, allDay, nameless},
	}}
	plan := &imported.Import{
		Source: "service",
		Me:     "a",
		Dated: []*imported.Dated{
			{Task: &timed.Task, Schedule: &schedule.Schedule{HasTime: true, Timezone: "America/Chicago", Rule: "FREQ=WEEKLY;BYDAY=MO", RepeatFrom: schedule.RepeatFromCompletion}},
			{Task: part, Schedule: &schedule.Schedule{HasTime: true}},
			{Task: &allDay.Task, Schedule: &schedule.Schedule{Timezone: "America/Chicago"}},
			{Task: &nameless.Task, Schedule: &schedule.Schedule{HasTime: true}},
		},
		Comments: []*imported.Comment{
			{Task: &timed.Task, Comment: &models.TaskComment{Comment: "<p>Said then</p>", Created: posted, Updated: posted}},
			{Task: part, Comment: &models.TaskComment{Comment: "<p>On the part</p>", Created: posted, Updated: posted}},
			{Task: &nameless.Task, Comment: &models.TaskComment{Comment: "<p>Lost</p>", Created: posted, Updated: posted}},
		},
	}
	res := run(t, plan, created, first)
	assert.Equal(t, imported.Result{Schedules: 3, Comments: 2}, res)

	s := db.NewReadSession()
	defer s.Close()

	sch, stored, err := schedule.Find(s, timed.ID)
	require.NoError(t, err)
	require.True(t, stored)
	assert.True(t, sch.HasTime)
	assert.Equal(t, "FREQ=WEEKLY;BYDAY=MO", sch.Rule)
	assert.Equal(t, schedule.RepeatFromCompletion, sch.RepeatFrom)
	assert.Equal(t, "America/Chicago", sch.Timezone)

	sch, stored, err = schedule.Find(s, part.ID)
	require.NoError(t, err)
	require.True(t, stored, "a subtask's too")
	assert.True(t, sch.HasTime)
	assert.Equal(t, schedule.RepeatFromDue, sch.RepeatFrom)
	assert.NotEmpty(t, sch.Timezone, "the server's, when none was said")

	sch, stored, err = schedule.Find(s, allDay.ID)
	require.NoError(t, err)
	require.True(t, stored)
	assert.False(t, sch.HasTime)

	// The reminder stays so long before the task.
	reminders := []*models.TaskReminder{}
	require.NoError(t, s.Where("task_id = ?", timed.ID).Find(&reminders))
	require.Len(t, reminders, 1)
	assert.Equal(t, int64(-30*60), reminders[0].RelativePeriod)
	assert.True(t, reminders[0].Reminder.Equal(due.Add(-30*time.Minute)))

	comments := []*models.TaskComment{}
	require.NoError(t, s.OrderBy("id").In("task_id", timed.ID, part.ID).Find(&comments))
	require.Len(t, comments, 2)
	assert.Equal(t, "<p>Said then</p>", comments[0].Comment)
	assert.Equal(t, first, comments[0].AuthorID)
	assert.True(t, comments[0].Created.Equal(posted), "when it was written, not when it was imported")
	assert.Equal(t, part.ID, comments[1].TaskID)

	// A comment comes with its task, and no event of its own tells of it.
	assert.Zero(t, events.CountDispatchedEvents((&models.TaskCommentCreatedEvent{}).Name()))
}

// The zone a person has set is read from their saved account.
func TestZoneOf(t *testing.T) {
	setup(t)
	w := db.NewSession()
	_, err := w.ID(first).Cols("timezone").Update(&user.User{Timezone: "Europe/Berlin"})
	require.NoError(t, err)
	require.NoError(t, w.Commit())
	w.Close()

	s := db.NewReadSession()
	defer s.Close()
	zone, err := imported.ZoneOf(s, first)
	require.NoError(t, err)
	assert.Equal(t, "Europe/Berlin", zone)
	_, err = imported.ZoneOf(s, 99999)
	require.Error(t, err)
}

// A schedule that can't be stored fails the import, and nothing is saved.
func TestOwnTasksRefused(t *testing.T) {
	setup(t)

	task := &models.TaskWithComments{Task: models.Task{Title: "Never", DueDate: time.Now()}}
	created := []*models.ProjectWithTasksAndBuckets{{Project: models.Project{Title: "Unsaved"}, Tasks: []*models.TaskWithComments{task}}}
	plan := &imported.Import{Source: "service", Dated: []*imported.Dated{{Task: &task.Task, Schedule: &schedule.Schedule{Timezone: "Not/AZone"}}}}
	err := migration.CriaInsertFromStructure(created, &user.User{ID: first}, nil, func(s *xorm.Session) error {
		_, err := plan.Finish(s, first)
		return err
	})
	var invalid *schedule.ErrInvalidTimezone
	require.ErrorAs(t, err, &invalid)

	s := db.NewReadSession()
	defer s.Close()
	saved, err := s.Where("title = ?", "Unsaved").Exist(&models.Project{})
	require.NoError(t, err)
	assert.False(t, saved)
}
