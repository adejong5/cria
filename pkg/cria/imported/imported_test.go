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

	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/imported"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/migration"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) { criatest.Main(m) }

// From the fixtures: users 1, 2 and 3, each with an address at example.com.
// In the service the lists come from they are "a", "b" and "c".
const first, second, third = int64(1), int64(2), int64(3)

var emails = map[string]string{"a": "user1@example.com", "b": "USER2@example.com", "c": "user3@example.com", "z": "nobody@example.com"}

func setup(t *testing.T) {
	t.Helper()
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t)
	events.ClearDispatchedEvents()
}

// findable lets users be found by their email address, or not.
func findable(t *testing.T, on bool, userIDs ...int64) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	_, err := s.In("id", userIDs).Cols("discoverable_by_email").Update(&user.User{DiscoverableByEmail: on})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
}

// household is what the first person imports: a shared list of three tasks,
// one for each of two people and one for nobody, as upstream's importer
// would have created it.
func household(t *testing.T) *imported.Import {
	t.Helper()
	list := &models.ProjectWithTasksAndBuckets{
		Project: models.Project{Title: "Household"},
		Tasks: []*models.TaskWithComments{
			{Task: models.Task{Title: "Mine"}},
			{Task: models.Task{Title: "Theirs"}},
			{Task: models.Task{Title: "Nobody's"}},
		},
	}
	require.NoError(t, migration.InsertFromStructure([]*models.ProjectWithTasksAndBuckets{list}, &user.User{ID: first}))
	require.NotZero(t, list.Tasks[1].ID, "the import puts the new ids into what it was given")

	return &imported.Import{
		Source: "service",
		Me:     "a",
		Emails: emails,
		New: []*imported.Project{{
			ID:      "p1",
			Members: []string{"a", "b", "z"},
			Local:   &list.Project,
			Tasks: []*imported.Task{
				{ID: "t1", Responsible: "a", Local: &list.Tasks[0].Task},
				{ID: "t2", Responsible: "b", Local: &list.Tasks[1].Task},
				{ID: "t3", Local: &list.Tasks[2].Task},
			},
		}},
	}
}

func assignees(t *testing.T, taskID int64) []int64 {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	ids := []int64{}
	require.NoError(t, s.Table("task_assignees").Where("task_id = ?", taskID).Cols("user_id").OrderBy("user_id").Find(&ids))
	return ids
}

func labels(t *testing.T, taskID int64) []string {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	titles := []string{}
	require.NoError(t, s.Table("labels").Join("INNER", "label_tasks", "label_tasks.label_id = labels.id").
		Where("label_tasks.task_id = ?", taskID).Cols("labels.title").OrderBy("labels.title").Find(&titles))
	return titles
}

func reminders(t *testing.T, taskID int64) int {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	n, err := s.Where("task_id = ?", taskID).Count(&models.TaskReminder{})
	require.NoError(t, err)
	return int(n)
}

func canWrite(t *testing.T, projectID, userID int64) bool {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	can, err := (&models.Project{ID: projectID}).CanWrite(s, &user.User{ID: userID})
	require.NoError(t, err)
	return can
}

func TestFirstImport(t *testing.T) {
	t.Run("shares the list and assigns its tasks, by email", func(t *testing.T) {
		setup(t)
		findable(t, true, second)
		plan := household(t)
		events.ClearDispatchedEvents()

		res, err := plan.Finish(first)
		require.NoError(t, err)

		list := plan.New[0]
		assert.True(t, canWrite(t, list.Local.ID, second), "found by an address written in other letters")
		assert.Equal(t, []int64{first}, assignees(t, list.Tasks[0].Local.ID))
		assert.Equal(t, []int64{second}, assignees(t, list.Tasks[1].Local.ID))
		assert.Empty(t, assignees(t, list.Tasks[2].Local.ID))
		assert.Equal(t, imported.Result{Shares: 1, Assigned: 2, Unmatched: 1}, res)

		// Nobody is told.
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskAssigneeCreatedEvent{}).Name()))
		assert.Empty(t, events.GetDispatchedEvents((&models.ProjectSharedWithUserEvent{}).Name()))
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskUpdatedEvent{}).Name()))

		s := db.NewReadSession()
		defer s.Close()
		here, err := imported.Here(s, "service", []string{"p1", "p2"})
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{"p1": list.Local.ID}, here)
		elsewhere, err := imported.Here(s, "another", []string{"p1"})
		require.NoError(t, err)
		assert.Empty(t, elsewhere)
	})

	t.Run("finds nobody who doesn't let themselves be found by email", func(t *testing.T) {
		setup(t)
		plan := household(t)

		res, err := plan.Finish(first)
		require.NoError(t, err)

		list := plan.New[0]
		assert.False(t, canWrite(t, list.Local.ID, second))
		assert.Empty(t, assignees(t, list.Tasks[1].Local.ID))
		assert.Equal(t, []int64{first}, assignees(t, list.Tasks[0].Local.ID), "the person who imports needs no finding")
		assert.Equal(t, imported.Result{Assigned: 1, Unmatched: 2}, res)
	})

	t.Run("doesn't take an address for a username", func(t *testing.T) {
		setup(t)
		s := db.NewSession()
		_, err := s.ID(third).Cols("username").Update(&user.User{Username: "user2@example.com"})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		plan := household(t)

		_, err = plan.Finish(first)
		require.NoError(t, err)
		assert.False(t, canWrite(t, plan.New[0].Local.ID, third))
		assert.Empty(t, assignees(t, plan.New[0].Tasks[1].Local.ID))
	})

	t.Run("doesn't assign someone the list isn't shared with", func(t *testing.T) {
		setup(t)
		findable(t, true, second, third)
		plan := household(t)
		plan.New[0].Tasks[2].Responsible = "c"

		_, err := plan.Finish(first)
		require.NoError(t, err)
		assert.False(t, canWrite(t, plan.New[0].Local.ID, third))
		assert.Empty(t, assignees(t, plan.New[0].Tasks[2].Local.ID))
	})

	t.Run("takes a list in the trash for gone", func(t *testing.T) {
		setup(t)
		plan := household(t)
		_, err := plan.Finish(first)
		require.NoError(t, err)
		list := plan.New[0]

		s := db.NewSession()
		require.NoError(t, (&models.Project{ID: list.Local.ID}).Delete(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()

		r := db.NewReadSession()
		defer r.Close()
		here, err := imported.Here(r, "service", []string{"p1"})
		require.NoError(t, err)
		assert.Empty(t, here)
	})
}

// again is what the second person's import finds of the same list: their
// side of the tasks, and a task that came after the first import.
func again(listID int64) *imported.Import {
	soon := time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC)
	return &imported.Import{
		Source: "service",
		Me:     "b",
		Emails: emails,
		Here: []*imported.Project{{
			ID:      "p1",
			LocalID: listID,
			Tasks: []*imported.Task{
				{ID: "t1", Responsible: "a", Labels: []imported.Label{{Title: "errand"}}, Reminders: []time.Time{soon}},
				{ID: "t2", Responsible: "b", Labels: []imported.Label{{Title: "errand"}, {Title: "Soon", HexColor: "ff0000"}}, Reminders: []time.Time{soon, soon}},
				{ID: "t3", Reminders: []time.Time{soon}},
				{ID: "t4", Responsible: "b"},
			},
		}},
	}
}

func TestSecondImport(t *testing.T) {
	t.Run("lets the person in and adds their side", func(t *testing.T) {
		setup(t)
		first1 := household(t)
		_, err := first1.Finish(first)
		require.NoError(t, err)
		list := first1.New[0]
		mine, theirs, nobodys := list.Tasks[0].Local.ID, list.Tasks[1].Local.ID, list.Tasks[2].Local.ID
		require.False(t, canWrite(t, list.Local.ID, second), "not found by email the first time")
		events.ClearDispatchedEvents()

		res, err := again(list.Local.ID).Finish(second)
		require.NoError(t, err)

		assert.True(t, canWrite(t, list.Local.ID, second))
		assert.Equal(t, []int64{first}, assignees(t, mine))
		assert.Equal(t, []int64{second}, assignees(t, theirs))
		assert.Empty(t, assignees(t, nobodys))

		assert.Equal(t, []string{"errand"}, labels(t, mine))
		assert.Equal(t, []string{"Soon", "errand"}, labels(t, theirs))

		assert.Zero(t, reminders(t, mine), "the other person's task doesn't get this person's reminder")
		assert.Equal(t, 1, reminders(t, theirs), "the same moment once")
		assert.Equal(t, 1, reminders(t, nobodys))

		assert.Equal(t, imported.Result{Shares: 1, Assigned: 1, Labels: 3, Reminders: 2, LeftOut: 1}, res)
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskAssigneeCreatedEvent{}).Name()))

		// The label is one label of the person's, used twice.
		s := db.NewReadSession()
		defer s.Close()
		n, err := s.Where("created_by_id = ? AND title = ?", second, "errand").Count(&models.Label{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), n)
	})

	t.Run("adds nothing twice", func(t *testing.T) {
		setup(t)
		plan := household(t)
		_, err := plan.Finish(first)
		require.NoError(t, err)
		listID := plan.New[0].Local.ID
		_, err = again(listID).Finish(second)
		require.NoError(t, err)

		res, err := again(listID).Finish(second)
		require.NoError(t, err)
		assert.Equal(t, imported.Result{LeftOut: 1}, res)
	})

	t.Run("keeps who was assigned here since", func(t *testing.T) {
		setup(t)
		plan := household(t)
		plan.Me = "" // the first import assigns nobody
		plan.New[0].Members = []string{"b", "c"}
		_, err := plan.Finish(first)
		require.NoError(t, err)
		list := plan.New[0]
		theirs := list.Tasks[1].Local.ID
		s := db.NewSession()
		_, err = models.CriaAssignQuietly(s, theirs, &user.User{ID: first})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		_, err = again(list.Local.ID).Finish(second)
		require.NoError(t, err)
		assert.Equal(t, []int64{first}, assignees(t, theirs))
		assert.Zero(t, reminders(t, theirs))
	})

	t.Run("lets in nobody the first import didn't see", func(t *testing.T) {
		setup(t)
		plan := household(t)
		_, err := plan.Finish(first)
		require.NoError(t, err)
		list := plan.New[0]

		stranger := again(list.Local.ID)
		stranger.Me = "c"
		res, err := stranger.Finish(third)
		require.NoError(t, err)

		assert.False(t, canWrite(t, list.Local.ID, third))
		assert.Empty(t, labels(t, list.Tasks[1].Local.ID))
		assert.Equal(t, imported.Result{LeftOut: 4}, res)
	})

	t.Run("leaves a task alone that was moved to another list", func(t *testing.T) {
		setup(t)
		plan := household(t)
		_, err := plan.Finish(first)
		require.NoError(t, err)
		list := plan.New[0]
		theirs := list.Tasks[1].Local.ID
		s := db.NewSession()
		_, err = s.ID(theirs).Cols("project_id", "index").Update(&models.Task{ProjectID: 1, Index: 9000})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		_, err = again(list.Local.ID).Finish(second)
		require.NoError(t, err)
		assert.Empty(t, labels(t, theirs))
		assert.Empty(t, assignees(t, theirs))
	})
}
