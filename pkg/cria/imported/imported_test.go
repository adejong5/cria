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
	"fmt"
	"sort"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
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
	"xorm.io/xorm"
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

// findable lets users be found by their email address.
func findable(t *testing.T, userIDs ...int64) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	_, err := s.In("id", userIDs).Cols("discoverable_by_email").Update(&user.User{DiscoverableByEmail: true})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
}

// confirmed makes the server one that confirms email addresses.
func confirmed(t *testing.T) {
	t.Helper()
	old := config.MailerEnabled.GetBool()
	config.MailerEnabled.Set(true)
	t.Cleanup(func() { config.MailerEnabled.Set(old) })
}

// household is what the first person imports: a shared list of three tasks,
// one for each of two people and one for nobody.
func household() (*imported.Import, []*models.ProjectWithTasksAndBuckets) {
	list := &models.ProjectWithTasksAndBuckets{
		Project: models.Project{Title: "Household"},
		Tasks: []*models.TaskWithComments{
			{Task: models.Task{Title: "Mine"}},
			{Task: models.Task{Title: "Theirs"}},
			{Task: models.Task{Title: "Nobody's"}},
		},
	}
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
	}, []*models.ProjectWithTasksAndBuckets{list}
}

// run imports as upstream's importer does, with the shared part in the
// import's transaction.
func run(t *testing.T, plan *imported.Import, created []*models.ProjectWithTasksAndBuckets, importer int64) imported.Result {
	t.Helper()
	var res imported.Result
	require.NoError(t, migration.CriaInsertFromStructure(created, &user.User{ID: importer}, nil, func(s *xorm.Session) (err error) {
		res, err = plan.Finish(s, importer)
		return err
	}))
	return res
}

// imports is the first person's import, done.
func imports(t *testing.T, change ...func(plan *imported.Import)) (*imported.Project, imported.Result) {
	t.Helper()
	plan, created := household()
	for _, c := range change {
		c(plan)
	}
	res := run(t, plan, created, first)
	require.NotZero(t, plan.New[0].Tasks[1].Local.ID, "the import puts the new ids into what it was given")
	return plan.New[0], res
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
		Where("label_tasks.task_id = ?", taskID).Cols("labels.title").Find(&titles))
	// Sorted here: databases order letters of two sizes differently.
	sort.Strings(titles)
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
		confirmed(t)
		findable(t, second)
		before := time.Now().Add(-time.Second)

		list, res := imports(t)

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

		// Who follows a task they are assigned, as when assigned by hand.
		follows, err := s.Where("entity_type = ? AND entity_id = ? AND user_id = ?", models.SubscriptionEntityTask, list.Tasks[1].Local.ID, second).Exist(&models.Subscription{})
		require.NoError(t, err)
		assert.True(t, follows)
		project, err := models.GetProjectSimpleByID(s, list.Local.ID)
		require.NoError(t, err)
		assert.True(t, project.Updated.After(before), "the list counts as changed")
	})

	t.Run("finds nobody by email on a server that doesn't confirm addresses", func(t *testing.T) {
		setup(t)
		findable(t, second)

		list, res := imports(t)

		assert.False(t, canWrite(t, list.Local.ID, second))
		assert.Empty(t, assignees(t, list.Tasks[1].Local.ID))
		assert.Equal(t, []int64{first}, assignees(t, list.Tasks[0].Local.ID), "the person who imports needs no finding")
		assert.Equal(t, imported.Result{Assigned: 1, Unmatched: 2}, res)
	})

	t.Run("finds nobody who doesn't let themselves be found by email", func(t *testing.T) {
		setup(t)
		confirmed(t)

		list, res := imports(t)

		assert.False(t, canWrite(t, list.Local.ID, second))
		assert.Empty(t, assignees(t, list.Tasks[1].Local.ID))
		assert.Equal(t, imported.Result{Assigned: 1, Unmatched: 2}, res)
	})

	t.Run("finds no account of a single sign-on, whose address the server never confirmed", func(t *testing.T) {
		setup(t)
		confirmed(t)
		findable(t, second)
		s := db.NewSession()
		_, err := s.ID(second).Cols("issuer", "subject").Update(&user.User{Issuer: "https://sso.example.com", Subject: "someone"})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		list, _ := imports(t)
		assert.False(t, canWrite(t, list.Local.ID, second))
		assert.Empty(t, assignees(t, list.Tasks[1].Local.ID))
	})

	t.Run("refuses an import that takes for new a shared list that is here", func(t *testing.T) {
		setup(t)
		imports(t)

		// As when two people import at once, and both looked before either saved.
		plan, created := household()
		plan.Me = "b"
		err := migration.CriaInsertFromStructure(created, &user.User{ID: second}, nil, func(s *xorm.Session) error {
			_, err := plan.Finish(s, second)
			return err
		})
		require.Error(t, err)

		s := db.NewReadSession()
		defer s.Close()
		n, err := s.Where("title = ?", "Household").Count(&models.Project{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), n, "the list is there once")
	})

	t.Run("doesn't take an address for a username", func(t *testing.T) {
		setup(t)
		confirmed(t)
		s := db.NewSession()
		_, err := s.ID(third).Cols("username").Update(&user.User{Username: "user2@example.com"})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		list, _ := imports(t)
		assert.False(t, canWrite(t, list.Local.ID, third))
		assert.Empty(t, assignees(t, list.Tasks[1].Local.ID))
	})

	t.Run("doesn't assign someone the list isn't shared with", func(t *testing.T) {
		setup(t)
		confirmed(t)
		findable(t, second, third)

		list, _ := imports(t, func(plan *imported.Import) { plan.New[0].Tasks[2].Responsible = "c" })
		assert.False(t, canWrite(t, list.Local.ID, third))
		assert.Empty(t, assignees(t, list.Tasks[2].Local.ID))
	})

	t.Run("takes a list in the trash for gone", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)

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

	t.Run("saves nothing of an import whose shared part fails", func(t *testing.T) {
		setup(t)
		count := func() int64 {
			s := db.NewReadSession()
			defer s.Close()
			n, err := s.Where("title = ?", "Household").Count(&models.Project{})
			require.NoError(t, err)
			return n
		}
		plan, created := household()
		err := migration.CriaInsertFromStructure(created, &user.User{ID: first}, nil, func(s *xorm.Session) error {
			if _, err := plan.Finish(s, first); err != nil {
				return err
			}
			return assert.AnError
		})
		require.ErrorIs(t, err, assert.AnError)
		assert.Zero(t, count(), "so that trying again doesn't make the list twice")

		s := db.NewReadSession()
		defer s.Close()
		here, err := imported.Here(s, "service", []string{"p1"})
		require.NoError(t, err)
		assert.Empty(t, here)
	})
}

// add is the next person's import of what is here already.
func add(t *testing.T, plan *imported.Import, importer int64) imported.Result {
	t.Helper()
	return run(t, plan, nil, importer)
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
		list, _ := imports(t)
		mine, theirs, nobodys := list.Tasks[0].Local.ID, list.Tasks[1].Local.ID, list.Tasks[2].Local.ID
		require.False(t, canWrite(t, list.Local.ID, second), "not found by email the first time")
		events.ClearDispatchedEvents()

		res := add(t, again(list.Local.ID), second)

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

	t.Run("brings a list again that went to the trash, and remembers the new one", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		require.NoError(t, (&models.Project{ID: list.Local.ID}).Delete(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()

		newer, _ := imports(t)
		r := db.NewReadSession()
		defer r.Close()
		here, err := imported.Here(r, "service", []string{"p1"})
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{"p1": newer.Local.ID}, here)
	})

	t.Run("adds nothing twice", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		add(t, again(list.Local.ID), second)

		res := add(t, again(list.Local.ID), second)
		assert.Equal(t, imported.Result{LeftOut: 1}, res)
	})

	t.Run("doesn't give back a share that was taken away", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		add(t, again(list.Local.ID), second)
		s := db.NewSession()
		_, err := s.Where("project_id = ? AND user_id = ?", list.Local.ID, second).Delete(&models.ProjectUser{})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		require.False(t, canWrite(t, list.Local.ID, second))

		res := add(t, again(list.Local.ID), second)
		assert.False(t, canWrite(t, list.Local.ID, second))
		assert.Equal(t, imported.Result{LeftOut: 4}, res)
	})

	t.Run("doesn't let in someone the first import gave the list by email, when that was taken away", func(t *testing.T) {
		setup(t)
		confirmed(t)
		findable(t, second)
		list, _ := imports(t)
		require.True(t, canWrite(t, list.Local.ID, second))
		s := db.NewSession()
		_, err := s.Where("project_id = ? AND user_id = ?", list.Local.ID, second).Delete(&models.ProjectUser{})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		add(t, again(list.Local.ID), second)
		assert.False(t, canWrite(t, list.Local.ID, second))
	})

	t.Run("keeps who was assigned here since", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		theirs := list.Tasks[1].Local.ID
		s := db.NewSession()
		added, err := models.CriaAssignQuietly(s, list.Local.ID, &user.User{ID: first}, []int64{theirs})
		require.NoError(t, err)
		require.Equal(t, 1, added)
		require.NoError(t, s.Commit())
		s.Close()

		add(t, again(list.Local.ID), second)
		assert.Equal(t, []int64{first}, assignees(t, theirs))
		assert.Zero(t, reminders(t, theirs))
	})

	t.Run("lets in nobody the first import didn't see", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)

		stranger := again(list.Local.ID)
		stranger.Me = "c"
		res := add(t, stranger, third)

		assert.False(t, canWrite(t, list.Local.ID, third))
		assert.Empty(t, labels(t, list.Tasks[1].Local.ID))
		assert.Equal(t, imported.Result{LeftOut: 4}, res)
	})

	t.Run("leaves a task alone that was moved to another list", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		theirs := list.Tasks[1].Local.ID
		s := db.NewSession()
		_, err := s.ID(theirs).Cols("project_id", "index").Update(&models.Task{ProjectID: 1, Index: 9000})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		add(t, again(list.Local.ID), second)
		assert.Empty(t, labels(t, theirs))
		assert.Empty(t, assignees(t, theirs))
	})
}

// More tasks than one statement takes ids for.
func TestLargeList(t *testing.T) {
	setup(t)
	const many = 1100
	list := &models.ProjectWithTasksAndBuckets{Project: models.Project{Title: "Large"}}
	shared := &imported.Project{ID: "large", Members: []string{"a", "b"}, Local: &list.Project}
	next := &imported.Project{ID: "large"}
	soon := time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC)
	for n := range many {
		task := &models.TaskWithComments{Task: models.Task{Title: fmt.Sprintf("Task %d", n)}}
		list.Tasks = append(list.Tasks, task)
		id := fmt.Sprintf("t%d", n)
		shared.Tasks = append(shared.Tasks, &imported.Task{ID: id, Responsible: "a", Local: &task.Task})
		next.Tasks = append(next.Tasks, &imported.Task{ID: id, Responsible: "a", Labels: []imported.Label{{Title: "errand"}}, Reminders: []time.Time{soon}})
	}
	// The last one is the next person's, with a reminder of theirs.
	shared.Tasks[many-1].Responsible = "b"
	next.Tasks[many-1].Responsible = "b"

	res := run(t, &imported.Import{Source: "service", Me: "a", New: []*imported.Project{shared}}, []*models.ProjectWithTasksAndBuckets{list}, first)
	assert.Equal(t, imported.Result{Assigned: many - 1, Unmatched: 1}, res)

	next.LocalID = list.ID
	res = add(t, &imported.Import{Source: "service", Me: "b", Here: []*imported.Project{next}}, second)
	assert.Equal(t, imported.Result{Shares: 1, Assigned: 1, Labels: many, Reminders: 1}, res)
	assert.Equal(t, []int64{second}, assignees(t, list.Tasks[many-1].ID))
	assert.Equal(t, []string{"errand"}, labels(t, list.Tasks[0].ID))
}
