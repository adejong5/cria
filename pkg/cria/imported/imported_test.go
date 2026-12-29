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
	"code.vikunja.io/api/pkg/license"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/migration"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func TestMain(m *testing.M) { criatest.Main(m) }

// From the fixtures: users 1, 2 and 3.
// In the service the lists come from they are "a", "b" and "c".
const first, second, third = int64(1), int64(2), int64(3)

func setup(t *testing.T) {
	t.Helper()
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t)
	events.ClearDispatchedEvents()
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
	// These tests import an account as often as they like: TestAccountOnce is about that.
	plan.Again = true
	require.NoError(t, migration.CriaInsertFromStructure(created, &user.User{ID: importer}, nil, func(s *xorm.Session) (err error) {
		res, err = plan.Finish(s, importer)
		return err
	}))
	return res
}

// imports is the first person's import, done.
func imports(t *testing.T) (*imported.Project, imported.Result) {
	t.Helper()
	plan, created := household()
	res := run(t, plan, created, first)
	require.NotZero(t, plan.New[0].Tasks[1].Local.ID, "the import puts the new ids into what it was given")
	return plan.New[0], res
}

// here asks which of the service's shared projects are here for a person.
func here(t *testing.T, source string, importer int64, me string, ids ...string) (map[string]int64, map[string]bool) {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	found, apart, err := imported.SharedProjectsFor(s, source, ids, importer, me)
	require.NoError(t, err)
	return found, apart
}

// refused is an import whose shared part finds things changed.
func refused(t *testing.T, plan *imported.Import, importer int64) {
	t.Helper()
	plan.Again = true
	err := migration.CriaInsertFromStructure(nil, &user.User{ID: importer}, nil, func(s *xorm.Session) error {
		_, err := plan.Finish(s, importer)
		return err
	})
	require.ErrorIs(t, err, imported.ErrChanged)
}

// quiet checks the events of an import's assignments: so many, each of the
// person to themselves, and marked so that nobody is notified.
func quiet(t *testing.T, count int, userID int64) {
	t.Helper()
	assigned := events.GetDispatchedEvents((&models.TaskAssigneeCreatedEvent{}).Name())
	require.Len(t, assigned, count)
	for _, e := range assigned {
		event := e.(*models.TaskAssigneeCreatedEvent)
		assert.True(t, event.CriaQuiet)
		assert.Equal(t, userID, event.Assignee.ID)
		assert.Equal(t, userID, event.Doer.ID)
		assert.NotZero(t, event.Task.ID)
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
	t.Run("assigns the person their tasks and remembers the rest", func(t *testing.T) {
		setup(t)
		before := time.Now().Add(-time.Second)

		list, res := imports(t)

		assert.Equal(t, []int64{first}, assignees(t, list.Tasks[0].Local.ID))
		assert.Empty(t, assignees(t, list.Tasks[1].Local.ID), "the other person's task waits for them")
		assert.Empty(t, assignees(t, list.Tasks[2].Local.ID))
		assert.False(t, canWrite(t, list.Local.ID, second), "nobody is let in before they import themselves")
		assert.Equal(t, imported.Result{Assigned: 1}, res)

		// The audit log and webhooks get the assignment; nobody is notified
		// of it.
		quiet(t, 1, first)
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskUpdatedEvent{}).Name()))
		assert.Empty(t, events.GetDispatchedEvents((&models.ProjectSharedWithUserEvent{}).Name()))

		s := db.NewReadSession()
		defer s.Close()
		mine, apart := here(t, "service", first, "a", "p1", "p2")
		assert.Equal(t, map[string]int64{"p1": list.Local.ID}, mine)
		assert.Empty(t, apart)
		theirs, apart := here(t, "service", second, "b", "p1")
		assert.Equal(t, map[string]int64{"p1": list.Local.ID}, theirs, "remembered among those it was shared with")
		assert.Empty(t, apart)
		none, apart := here(t, "service", third, "c", "p1")
		assert.Empty(t, none)
		assert.Equal(t, map[string]bool{"p1": true}, apart, "here, but not for someone it wasn't shared with")
		elsewhere, apart := here(t, "another", first, "a", "p1")
		assert.Empty(t, elsewhere)
		assert.Empty(t, apart)

		// Who is assigned follows the task, as when assigned by hand.
		follows, err := s.Where("entity_type = ? AND entity_id = ? AND user_id = ?", models.SubscriptionEntityTask, list.Tasks[0].Local.ID, first).Exist(&models.Subscription{})
		require.NoError(t, err)
		assert.True(t, follows)
		project, err := models.GetProjectSimpleByID(s, list.Local.ID)
		require.NoError(t, err)
		assert.True(t, project.Updated.After(before), "the list counts as changed")
	})

	t.Run("finds nobody by an email address", func(t *testing.T) {
		setup(t)
		// Even one who lets themselves be found by it, on a server with email.
		old := config.MailerEnabled.GetBool()
		config.MailerEnabled.Set(true)
		t.Cleanup(func() { config.MailerEnabled.Set(old) })
		s := db.NewSession()
		_, err := s.ID(second).Cols("discoverable_by_email").Update(&user.User{DiscoverableByEmail: true})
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
		require.ErrorIs(t, err, imported.ErrChanged)

		s := db.NewReadSession()
		defer s.Close()
		n, err := s.Where("title = ?", "Household").Count(&models.Project{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), n, "the list is there once")
	})

	t.Run("takes a task that moved to a new shared list where it came from", func(t *testing.T) {
		setup(t)
		imports(t)

		// The same task of the service, now in another shared project.
		moved := &models.ProjectWithTasksAndBuckets{
			Project: models.Project{Title: "Other"},
			Tasks:   []*models.TaskWithComments{{Task: models.Task{Title: "Theirs"}}},
		}
		plan := &imported.Import{Source: "service", Me: "a", New: []*imported.Project{{
			ID: "p2", Members: []string{"a", "b"}, Local: &moved.Project,
			Tasks: []*imported.Task{{ID: "t2", Responsible: "b", Local: &moved.Tasks[0].Task}},
		}}}
		run(t, plan, []*models.ProjectWithTasksAndBuckets{moved}, first)

		// The next person's side goes to the task in the new list.
		res := add(t, &imported.Import{Source: "service", Me: "b", Here: []*imported.Project{{
			ID: "p2", LocalID: moved.ID,
			Tasks: []*imported.Task{{ID: "t2", Responsible: "b"}},
		}}})
		assert.Equal(t, imported.Result{Shares: 1, Assigned: 1}, res)
		assert.Equal(t, []int64{second}, assignees(t, moved.Tasks[0].ID))
	})

	t.Run("still knows a list whose importer deleted their account", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)

		add(t, again(list.Local.ID))
		s := db.NewSession()
		deleted, err := user.GetUserByID(s, first)
		require.NoError(t, err)
		require.NoError(t, models.DeleteUser(s, deleted))
		require.NoError(t, s.Commit())
		s.Close()

		// The list went to the next person, who can write to it.
		found, _ := here(t, "service", second, "b", "p1")
		assert.Equal(t, map[string]int64{"p1": list.Local.ID}, found)
	})

	t.Run("takes once what the service names twice", func(t *testing.T) {
		setup(t)
		plan, created := household()
		list := plan.New[0]
		list.Members = append(list.Members, "b", "b")
		list.Tasks = append(list.Tasks, list.Tasks[1])
		res := run(t, plan, created, first)
		assert.Equal(t, imported.Result{Assigned: 1}, res)
	})

	t.Run("forgets a task that is deleted for good", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		gone, kept := list.Tasks[0].Local.ID, list.Tasks[1].Local.ID

		s := db.NewSession()
		require.NoError(t, (&models.Task{ID: gone}).Delete(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()
		s = db.NewSession()
		trashed := &models.Task{}
		_, err := s.Unscoped().ID(gone).Get(trashed)
		require.NoError(t, err)
		require.NoError(t, trashed.DeletePermanently(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()

		db.AssertMissing(t, "cria_import_origins", map[string]interface{}{"task_id": gone})
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"task_id": kept}, false)
	})

	t.Run("forgets a list that is deleted for good", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		other := &models.ProjectWithTasksAndBuckets{Project: models.Project{Title: "Other"}}
		run(t, &imported.Import{Source: "service", Me: "a", New: []*imported.Project{{ID: "p2", Members: []string{"a", "b"}, Local: &other.Project}}}, []*models.ProjectWithTasksAndBuckets{other}, first)

		// One of its tasks was moved to the other list before.
		moved := list.Tasks[1].Local.ID
		s := db.NewSession()
		_, err := s.ID(moved).Cols("project_id").Update(&models.Task{ProjectID: other.ID})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		events.TestListener(t, &models.ProjectPurgedEvent{Project: &models.Project{ID: list.Local.ID}}, &imported.Listener{})

		db.AssertMissing(t, "cria_import_origins", map[string]interface{}{"project_id": list.Local.ID, "kind": "project"})
		db.AssertMissing(t, "cria_import_origins", map[string]interface{}{"project_id": list.Local.ID, "kind": "member"})
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"project_id": other.ID}, false)

		// The moved task is still known, and gets the next person's side
		// where it is now.
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"task_id": moved}, false)
		res := add(t, &imported.Import{Source: "service", Me: "b", Here: []*imported.Project{{
			ID: "p2", LocalID: other.ID,
			Tasks: []*imported.Task{{ID: "t2", Responsible: "b"}},
		}}})
		assert.Equal(t, 1, res.Assigned)
		assert.Equal(t, []int64{second}, assignees(t, moved))
	})

	t.Run("takes a list in the trash for gone", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)

		s := db.NewSession()
		require.NoError(t, (&models.Project{ID: list.Local.ID}).Delete(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()

		found, apart := here(t, "service", first, "a", "p1")
		assert.Empty(t, found)
		assert.Empty(t, apart)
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

		found, _ := here(t, "service", first, "a", "p1")
		assert.Empty(t, found)
	})
}

// add is the next person's import of what is here already.
func add(t *testing.T, plan *imported.Import) imported.Result {
	t.Helper()
	return run(t, plan, nil, second)
}

// again is what the second person's import finds of the same list: their
// side of the tasks, and a task that came after the first import.
func again(listID int64) *imported.Import {
	soon := time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC)
	return &imported.Import{
		Source: "service",
		Me:     "b",
		Here: []*imported.Project{{
			ID:      "p1",
			LocalID: listID,
			Tasks: []*imported.Task{
				{ID: "t1", Responsible: "a", Labels: []imported.Label{{Title: "errand"}}, Reminders: []imported.Reminder{{At: soon}}},
				{ID: "t2", Responsible: "b", Labels: []imported.Label{{Title: "errand"}, {Title: "Soon", HexColor: "ff0000"}}, Reminders: []imported.Reminder{{At: soon}, {At: soon}}},
				{ID: "t3", Reminders: []imported.Reminder{{At: soon}}},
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
		require.False(t, canWrite(t, list.Local.ID, second))
		events.ClearDispatchedEvents()
		long := time.Now().Add(-time.Hour)
		w := db.NewSession()
		_, err := w.ID(list.Local.ID).NoAutoTime().Cols("updated").Update(&models.Project{Updated: long})
		require.NoError(t, err)
		_, err = w.In("id", mine, theirs, nobodys).NoAutoTime().Cols("updated").Update(&models.Task{Updated: long})
		require.NoError(t, err)
		require.NoError(t, w.Commit())
		w.Close()

		res := add(t, again(list.Local.ID))

		// What was added to counts as changed, and the list with it.
		changed := func(taskID int64) bool {
			r := db.NewReadSession()
			defer r.Close()
			task, err := models.GetTaskByIDSimple(r, taskID)
			require.NoError(t, err)
			return task.Updated.After(long.Add(time.Minute))
		}
		assert.True(t, changed(mine), "a label")
		assert.True(t, changed(theirs), "an assignee")
		assert.True(t, changed(nobodys), "a reminder")
		r := db.NewReadSession()
		project, err := models.GetProjectSimpleByID(r, list.Local.ID)
		r.Close()
		require.NoError(t, err)
		assert.True(t, project.Updated.After(long.Add(time.Minute)))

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
		// The audit log and webhooks get the share and the assignment.
		quiet(t, 1, second)
		shares := events.GetDispatchedEvents((&models.ProjectSharedWithUserEvent{}).Name())
		require.Len(t, shares, 1)
		share := shares[0].(*models.ProjectSharedWithUserEvent)
		assert.Equal(t, list.Local.ID, share.Project.ID)
		assert.Equal(t, second, share.User.ID)
		assert.Equal(t, first, share.Doer.ID, "the one whose import shared it")

		// The label is one label of the person's, used twice.
		s := db.NewReadSession()
		defer s.Close()
		n, err := s.Where("created_by_id = ? AND title = ?", second, "errand").Count(&models.Label{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), n)
	})

	t.Run("puts a reminder so long before the task where the task is due here", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		theirs, nobodys := list.Tasks[1].Local.ID, list.Tasks[2].Local.ID
		// Moved here since it came; the other one isn't due.
		due := time.Date(2031, 5, 6, 12, 0, 0, 0, time.UTC)
		w := db.NewSession()
		_, err := w.ID(theirs).Cols("due_date").Update(&models.Task{DueDate: due})
		require.NoError(t, err)
		require.NoError(t, w.Commit())
		w.Close()

		before := imported.Reminder{At: time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC), Relative: true, Before: 30 * 60}
		atOnce := imported.Reminder{At: time.Date(2030, 1, 2, 9, 30, 0, 0, time.UTC), Relative: true}
		plan := again(list.Local.ID)
		plan.Here[0].Tasks = []*imported.Task{
			{ID: "t2", Responsible: "b", Reminders: []imported.Reminder{before, atOnce, before}},
			{ID: "t3", Reminders: []imported.Reminder{before}},
		}
		res := add(t, plan)
		assert.Equal(t, 2, res.Reminders, "each once, and none before a task that isn't due")

		r := db.NewReadSession()
		defer r.Close()
		saved := []*models.TaskReminder{}
		require.NoError(t, r.Where("task_id = ?", theirs).OrderBy("reminder").Find(&saved))
		require.Len(t, saved, 2)
		assert.True(t, saved[0].Reminder.Equal(due.Add(-30*time.Minute)), "counted from when it is due here")
		assert.Equal(t, int64(-30*60), saved[0].RelativePeriod)
		assert.Equal(t, models.ReminderRelationDueDate, saved[0].RelativeTo)
		assert.True(t, saved[1].Reminder.Equal(due))
		assert.Equal(t, models.ReminderRelationDueDate, saved[1].RelativeTo)
		assert.Zero(t, reminders(t, nobodys))
	})

	t.Run("takes the person's label of the same title and colour, as upstream's import does", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		same := &models.Label{Title: "Soon", HexColor: "ff0000"}
		require.NoError(t, same.Create(s, &user.User{ID: second}))
		other := &models.Label{Title: "errand", HexColor: "00ff00"}
		require.NoError(t, other.Create(s, &user.User{ID: second}))
		require.NoError(t, s.Commit())
		s.Close()

		add(t, again(list.Local.ID))

		r := db.NewReadSession()
		defer r.Close()
		n, err := r.Where("created_by_id = ? AND title = ?", second, "Soon").Count(&models.Label{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), n, "the one they had")
		n, err = r.Where("created_by_id = ? AND title = ?", second, "errand").Count(&models.Label{})
		require.NoError(t, err)
		assert.Equal(t, int64(2), n, "another colour is another label")
	})

	t.Run("lets the person in when the first person's account is disabled since", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		_, err := s.ID(first).Cols("status").Update(&user.User{Status: user.StatusDisabled})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		events.ClearDispatchedEvents()

		res := add(t, again(list.Local.ID))
		assert.Equal(t, 1, res.Shares)
		shares := events.GetDispatchedEvents((&models.ProjectSharedWithUserEvent{}).Name())
		require.Len(t, shares, 1)
		assert.Equal(t, first, shares[0].(*models.ProjectSharedWithUserEvent).Doer.ID)
	})

	t.Run("brings a list again that went to the trash, and remembers the new one", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		require.NoError(t, (&models.Project{ID: list.Local.ID}).Delete(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()

		newer, _ := imports(t)
		found, _ := here(t, "service", first, "a", "p1")
		assert.Equal(t, map[string]int64{"p1": newer.Local.ID}, found)
	})

	t.Run("lets the person see an archived list, and adds nothing to it", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		_, err := s.ID(list.Local.ID).Cols("is_archived").Update(&models.Project{IsArchived: true})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		found, apart := here(t, "service", second, "b", "p1")
		assert.Equal(t, map[string]int64{"p1": list.Local.ID}, found)
		assert.Empty(t, apart)
		mine, _ := here(t, "service", first, "a", "p1")
		assert.Equal(t, map[string]int64{"p1": list.Local.ID}, mine, "also for its owner")

		res := add(t, again(list.Local.ID))
		assert.Equal(t, imported.Result{Shares: 1, LeftOut: 4}, res)
		r := db.NewReadSession()
		defer r.Close()
		can, _, err := (&models.Project{ID: list.Local.ID}).CanRead(r, &user.User{ID: second})
		require.NoError(t, err)
		assert.True(t, can)
		assert.Empty(t, labels(t, list.Tasks[1].Local.ID))
		assert.Empty(t, assignees(t, list.Tasks[1].Local.ID))
	})

	t.Run("forgets who a list was shared with when that lets nobody in any more", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		forget := func(now time.Time) int64 {
			s := db.NewSession()
			defer s.Close()
			n, err := imported.Forget(s, now)
			require.NoError(t, err)
			require.NoError(t, s.Commit())
			return n
		}

		assert.Zero(t, forget(time.Now().Add(imported.LetInFor-time.Hour)))
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"kind": "member", "project_id": list.Local.ID}, false)

		assert.Equal(t, int64(2), forget(time.Now().Add(imported.LetInFor+time.Hour)), "the two others it was shared with")
		db.AssertMissing(t, "cria_import_origins", map[string]interface{}{"kind": "member"})
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"kind": "project", "project_id": list.Local.ID}, false)
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"kind": "task", "project_id": list.Local.ID}, false)
	})

	t.Run("doesn't let someone write whom the owner lets only read", func(t *testing.T) {
		for name, grant := range map[string]func(t *testing.T, s *xorm.Session, projectID int64){
			"a share of their own": func(t *testing.T, s *xorm.Session, projectID int64) {
				_, err := s.Insert(&models.ProjectUser{ProjectID: projectID, UserID: second, Permission: models.PermissionRead})
				require.NoError(t, err)
			},
			"a share of a team of theirs": func(t *testing.T, s *xorm.Session, projectID int64) {
				team := &models.Team{Name: "Readers", CreatedByID: first}
				_, err := s.Insert(team)
				require.NoError(t, err)
				_, err = s.Insert(&models.TeamMember{TeamID: team.ID, UserID: second})
				require.NoError(t, err)
				_, err = s.Insert(&models.TeamProject{TeamID: team.ID, ProjectID: projectID, Permission: models.PermissionRead})
				require.NoError(t, err)
			},
		} {
			t.Run(name, func(t *testing.T) {
				setup(t)
				list, _ := imports(t)
				s := db.NewSession()
				grant(t, s, list.Local.ID)
				require.NoError(t, s.Commit())
				s.Close()

				// Remembered among those it was shared with, and still.
				found, apart := here(t, "service", second, "b", "p1")
				assert.Empty(t, found)
				assert.Equal(t, map[string]bool{"p1": true}, apart)
				refused(t, again(list.Local.ID), second)
				assert.False(t, canWrite(t, list.Local.ID, second))
				db.AssertMissing(t, "users_projects", map[string]interface{}{"project_id": list.Local.ID, "user_id": second, "permission": int(models.PermissionWrite)})
			})
		}
	})

	t.Run("doesn't open a list below that wasn't shared with the person", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		// The owner moves a list of their own under the shared one, and
		// another under that.
		s := db.NewSession()
		private := &models.Project{Title: "Private", ParentProjectID: &list.Local.ID}
		require.NoError(t, private.Create(s, &user.User{ID: first}))
		deeper := &models.Project{Title: "Deeper", ParentProjectID: &private.ID}
		require.NoError(t, deeper.Create(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()

		found, apart := here(t, "service", second, "b", "p1")
		assert.Empty(t, found)
		assert.Equal(t, map[string]bool{"p1": true}, apart)
		refused(t, again(list.Local.ID), second)
		assert.False(t, canWrite(t, deeper.ID, second))

		// The list below was shared with them too, and the one under it is
		// one they write to already. That is no obstacle, if the service
		// still names the list below to them.
		s = db.NewSession()
		_, err := s.Insert(&imported.Origin{Source: "service", Kind: "project", ForeignID: "p8", ProjectID: private.ID, UserID: first})
		require.NoError(t, err)
		_, err = s.Insert(&imported.Origin{Source: "service", Kind: "member", ForeignID: "p8/b", ProjectID: private.ID, UserID: first})
		require.NoError(t, err)
		_, err = s.Insert(&models.ProjectUser{ProjectID: deeper.ID, UserID: second, Permission: models.PermissionWrite})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		// Taken out of it there since: the record alone doesn't count.
		found, apart = here(t, "service", second, "b", "p1")
		assert.Empty(t, found)
		assert.Equal(t, map[string]bool{"p1": true}, apart)
		refused(t, again(list.Local.ID), second)

		found, apart = here(t, "service", second, "b", "p1", "p8")
		assert.Equal(t, map[string]int64{"p1": list.Local.ID, "p8": private.ID}, found)
		assert.Empty(t, apart)
		both := again(list.Local.ID)
		both.Here = append(both.Here, &imported.Project{ID: "p8", LocalID: private.ID})
		res := add(t, both)
		assert.Equal(t, 2, res.Shares, "each by a record of its own")
		assert.True(t, canWrite(t, list.Local.ID, second))
		db.AssertMissing(t, "cria_import_origins", map[string]interface{}{"kind": "member", "foreign_id": "p8/b"})
	})

	t.Run("doesn't open a list below that is in the trash", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		private := &models.Project{Title: "Private", ParentProjectID: &list.Local.ID}
		require.NoError(t, private.Create(s, &user.User{ID: first}))
		require.NoError(t, (&models.Project{ID: private.ID}).Delete(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()

		// Restored, it would be below the shared list again.
		found, apart := here(t, "service", second, "b", "p1")
		assert.Empty(t, found)
		assert.Equal(t, map[string]bool{"p1": true}, apart)
		refused(t, again(list.Local.ID), second)
	})

	t.Run("doesn't take an instance admin for one of a list's people", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		license.SetForTests([]license.Feature{license.FeatureAdminPanel})
		t.Cleanup(license.ResetForTests)
		s := db.NewSession()
		_, err := s.ID(third).Cols("is_admin").Update(&user.User{IsAdmin: true})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		require.True(t, canWrite(t, list.Local.ID, third), "an admin may write everywhere")

		found, apart := here(t, "service", third, "c", "p1")
		assert.Empty(t, found)
		assert.Equal(t, map[string]bool{"p1": true}, apart)
		stranger := again(list.Local.ID)
		stranger.Me = "c"
		refused(t, stranger, third)
		assert.Empty(t, labels(t, list.Tasks[1].Local.ID))
	})

	t.Run("adds nothing twice", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		add(t, again(list.Local.ID))

		res := add(t, again(list.Local.ID))
		assert.Equal(t, imported.Result{LeftOut: 1}, res)
	})

	t.Run("doesn't give back a share that was taken away", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		add(t, again(list.Local.ID))
		s := db.NewSession()
		_, err := s.Where("project_id = ? AND user_id = ?", list.Local.ID, second).Delete(&models.ProjectUser{})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		require.False(t, canWrite(t, list.Local.ID, second))

		// The list is here apart from them now: their next import gives
		// them a copy of their own.
		found, apart := here(t, "service", second, "b", "p1")
		assert.Empty(t, found)
		assert.Equal(t, map[string]bool{"p1": true}, apart)

		// And an import that still took it for theirs saves nothing.
		refused(t, again(list.Local.ID), second)
		assert.False(t, canWrite(t, list.Local.ID, second))
	})

	t.Run("lets nobody in once a share of the list was taken away by hand", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		// The owner shares it with someone, and takes that back.
		s := db.NewSession()
		share := &models.ProjectUser{ProjectID: list.Local.ID, Username: "user3", Permission: models.PermissionRead}
		require.NoError(t, share.Create(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"kind": "member", "project_id": list.Local.ID}, false)
		s = db.NewSession()
		require.NoError(t, (&models.ProjectUser{ProjectID: list.Local.ID, Username: "user3"}).Delete(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()

		db.AssertMissing(t, "cria_import_origins", map[string]interface{}{"kind": "member", "project_id": list.Local.ID})
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"kind": "task", "project_id": list.Local.ID}, false)
		found, apart := here(t, "service", second, "b", "p1")
		assert.Empty(t, found)
		assert.Equal(t, map[string]bool{"p1": true}, apart)
	})

	t.Run("lets nobody into a list once a share of a list above it was taken away", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		// The owner puts the shared list under another, shares that one
		// with someone, and takes it back.
		s := db.NewSession()
		defer s.Close()
		owner, err := user.GetUserByID(s, first)
		require.NoError(t, err)
		above := &models.Project{Title: "Above"}
		require.NoError(t, above.Create(s, owner))
		child, err := models.GetProjectSimpleByID(s, list.Local.ID)
		require.NoError(t, err)
		child.ParentProjectID = &above.ID
		require.NoError(t, child.Update(s, owner))
		require.NoError(t, (&models.ProjectUser{ProjectID: above.ID, Username: "user3", Permission: models.PermissionRead}).Create(s, owner))
		require.NoError(t, s.Commit())
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"kind": "member", "project_id": list.Local.ID}, false)

		d := db.NewSession()
		defer d.Close()
		require.NoError(t, (&models.ProjectUser{ProjectID: above.ID, Username: "user3"}).Delete(d, owner))
		require.NoError(t, d.Commit())

		db.AssertMissing(t, "cria_import_origins", map[string]interface{}{"kind": "member", "project_id": list.Local.ID})
	})

	t.Run("lets nobody in once a team that had the list is deleted", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		defer s.Close()
		owner, err := user.GetUserByID(s, first)
		require.NoError(t, err)
		team := &models.Team{Name: "Helpers"}
		require.NoError(t, team.Create(s, owner))
		require.NoError(t, (&models.TeamProject{TeamID: team.ID, ProjectID: list.Local.ID, Permission: models.PermissionRead}).Create(s, owner))
		require.NoError(t, s.Commit())
		db.AssertExists(t, "cria_import_origins", map[string]interface{}{"kind": "member", "project_id": list.Local.ID}, false)
		d := db.NewSession()
		defer d.Close()
		require.NoError(t, (&models.Team{ID: team.ID}).Delete(d, owner))
		require.NoError(t, d.Commit())

		db.AssertMissing(t, "cria_import_origins", map[string]interface{}{"kind": "member", "project_id": list.Local.ID})
	})

	t.Run("lets nobody in long after the first import", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		_, err := s.Table("cria_import_origins").Where("kind = ?", "member").Update(map[string]interface{}{"created": time.Now().Add(-imported.LetInFor - time.Hour)})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		found, apart := here(t, "service", second, "b", "p1")
		assert.Empty(t, found)
		assert.Equal(t, map[string]bool{"p1": true}, apart)
		refused(t, again(list.Local.ID), second)
		assert.False(t, canWrite(t, list.Local.ID, second))
	})

	t.Run("keeps who was assigned here since", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		theirs := list.Tasks[1].Local.ID
		s := db.NewSession()
		added, err := models.CriaAssignQuietly(s, list.Local.ID, &user.User{ID: first}, []int64{theirs})
		require.NoError(t, err)
		require.Equal(t, []int64{theirs}, added)
		require.NoError(t, s.Commit())
		s.Close()

		add(t, again(list.Local.ID))
		assert.Equal(t, []int64{first}, assignees(t, theirs))
		assert.Zero(t, reminders(t, theirs))
	})

	t.Run("lets in nobody the first import didn't see", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)

		stranger := again(list.Local.ID)
		stranger.Me = "c"
		refused(t, stranger, third)

		assert.False(t, canWrite(t, list.Local.ID, third))
		assert.Empty(t, labels(t, list.Tasks[1].Local.ID))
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

		add(t, again(list.Local.ID))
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
		next.Tasks = append(next.Tasks, &imported.Task{ID: id, Responsible: "a", Labels: []imported.Label{{Title: "errand"}}, Reminders: []imported.Reminder{{At: soon}}})
	}
	// The last one is the next person's, with a reminder of theirs.
	shared.Tasks[many-1].Responsible = "b"
	next.Tasks[many-1].Responsible = "b"

	res := run(t, &imported.Import{Source: "service", Me: "a", New: []*imported.Project{shared}}, []*models.ProjectWithTasksAndBuckets{list}, first)
	assert.Equal(t, imported.Result{Assigned: many - 1}, res)

	// A task named twice, far apart, is assigned once.
	last := list.Tasks[many-1].ID
	twice := []int64{last}
	for _, task := range list.Tasks[:600] {
		twice = append(twice, task.ID)
	}
	twice = append(twice, last)
	s := db.NewSession()
	assigned, err := models.CriaAssignQuietly(s, list.ID, &user.User{ID: first}, twice)
	require.NoError(t, err)
	assert.Equal(t, []int64{last}, assigned)
	require.NoError(t, s.Rollback())
	s.Close()

	next.LocalID = list.ID
	res = add(t, &imported.Import{Source: "service", Me: "b", Here: []*imported.Project{next}})
	assert.Equal(t, imported.Result{Shares: 1, Assigned: 1, Labels: many, Reminders: 1}, res)
	assert.Equal(t, []int64{second}, assignees(t, list.Tasks[many-1].ID))
	assert.Equal(t, []string{"errand"}, labels(t, list.Tasks[0].ID))
}

// late is what the second person's import has of the same list that no
// import brought: a finished task with a label and a subtask, one that is
// theirs, and one without a title.
func late(listID int64) (*imported.Import, []*models.Task) {
	done := time.Date(2029, 5, 6, 7, 8, 9, 0, time.UTC)
	child := &models.Task{Title: "Its part", Done: true, DoneAt: done}
	alone := &models.Task{
		Title:        "Only under its parent",
		RelatedTasks: models.RelatedTaskMap{models.RelationKindSubtask: {{Title: "And under that"}}},
	}
	known := &models.Task{
		Title:        "Brought before",
		RelatedTasks: models.RelatedTaskMap{models.RelationKindSubtask: {{Title: "Under one that was brought"}}},
	}
	parent := &models.Task{
		Title: "Finished long ago", Done: true, DoneAt: done, Description: "@user1 look",
		Labels: []*models.Label{{Title: "errand"}, nil, {Title: "errand"}},
		// Besides its subtask of the same list: one that only it leads to, which comes with it, with what is
		// under that; one that is created already, which is let be; and one an import brought, which stays
		// where it is, with what is under it.
		RelatedTasks: models.RelatedTaskMap{models.RelationKindSubtask: {child, alone, {ID: 1, Title: "Created already"}, known}},
	}
	theirs := &models.Task{Title: "Added since"}
	nameless := &models.Task{}
	// Created already, as upstream's import creates the subtask of a task of another list: not again.
	elsewhere := &models.Task{ID: 1, Title: "Created with its parent"}
	plan := again(listID)
	plan.Here[0].Tasks = append(plan.Here[0].Tasks,
		&imported.Task{ID: "t5", New: parent},
		&imported.Task{ID: "t6", New: child},
		&imported.Task{ID: "t7", Responsible: "b", New: theirs},
		&imported.Task{ID: "t7", Responsible: "b", New: theirs},
		&imported.Task{ID: "t8", New: nameless},
		&imported.Task{ID: "t9", New: elsewhere},
		&imported.Task{ID: "t1", New: known},
	)
	plan.Comments = []*imported.Comment{{Task: parent, Comment: &models.TaskComment{Comment: "<p>Said then</p>", Created: done, Updated: done}}}
	return plan, []*models.Task{parent, child, theirs, nameless, alone, known}
}

func TestSecondImportCreates(t *testing.T) {
	inList := func(t *testing.T, listID int64) int64 {
		t.Helper()
		s := db.NewReadSession()
		defer s.Close()
		n, err := s.Where("project_id = ?", listID).Count(&models.Task{})
		require.NoError(t, err)
		return n
	}

	t.Run("creates in the list what no import brought, and tells nobody", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		events.ClearDispatchedEvents()
		plan, tasks := late(list.Local.ID)
		parent, child, theirs, nameless, alone, known := tasks[0], tasks[1], tasks[2], tasks[3], tasks[4], tasks[5]

		res := add(t, plan)

		assert.Equal(t, imported.Result{Shares: 1, Assigned: 2, Labels: 3, Reminders: 2, LeftOut: 2, Created: 5, Comments: 1}, res)
		assert.Equal(t, int64(8), inList(t, list.Local.ID))
		assert.Zero(t, nameless.ID, "a task without a title is none")
		s := db.NewReadSession()
		defer s.Close()
		for _, task := range []*models.Task{parent, child, theirs} {
			saved, err := models.GetTaskByIDSimple(s, task.ID)
			require.NoError(t, err)
			assert.Equal(t, list.Local.ID, saved.ProjectID)
			assert.Equal(t, second, saved.CreatedByID)
			assert.Equal(t, task.Title, saved.Title)
			assert.Equal(t, task != theirs, saved.Done)
		}
		saved, err := models.GetTaskByIDSimple(s, parent.ID)
		require.NoError(t, err)
		assert.Equal(t, 2029, saved.DoneAt.Year(), "done when it was done")
		assert.Equal(t, []string{"errand"}, labels(t, parent.ID), "its label, once")
		assert.Equal(t, []int64{second}, assignees(t, theirs.ID))
		assert.Empty(t, assignees(t, parent.ID))
		related, err := s.Where("task_id = ? AND other_task_id = ? AND relation_kind = ?", parent.ID, child.ID, models.RelationKindSubtask).Count(&models.TaskRelation{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), related, "its subtask")
		// What only it leads to came with it, into its list, under it, with what is under that.
		under := alone.RelatedTasks[models.RelationKindSubtask][0]
		for above, below := range map[*models.Task]*models.Task{parent: alone, alone: under} {
			saved, err := models.GetTaskByIDSimple(s, below.ID)
			require.NoError(t, err)
			assert.Equal(t, list.Local.ID, saved.ProjectID)
			related, err := s.Where("task_id = ? AND other_task_id = ? AND relation_kind = ?", above.ID, below.ID, models.RelationKindSubtask).Count(&models.TaskRelation{})
			require.NoError(t, err)
			assert.Equal(t, int64(1), related, below.Title)
		}
		// What an import brought is not created a second time under it, nor what is under that.
		assert.Zero(t, known.ID)
		assert.Zero(t, known.RelatedTasks[models.RelationKindSubtask][0].ID)
		comments, err := s.Where("task_id = ? AND author_id = ?", parent.ID, second).Count(&models.TaskComment{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), comments)

		// Every creation is marked so that nobody is notified of it.
		created := events.GetDispatchedEvents((&models.TaskCreatedEvent{}).Name())
		require.Len(t, created, 5)
		for _, e := range created {
			assert.True(t, e.(*models.TaskCreatedEvent).CriaQuiet)
		}
	})

	// A task of one shared list with its subtask in another, neither brought
	// before: they are related whichever list comes first. The subtask is in
	// its own list when that one comes first, and comes with its parent
	// otherwise.
	for name, parentFirst := range map[string]bool{"the subtask's list first": false, "the parent's list first": true} {
		t.Run("a subtask in another list that is here, "+name, func(t *testing.T) {
			setup(t)
			plan, created := household()
			other := &models.ProjectWithTasksAndBuckets{Project: models.Project{Title: "Another"}}
			plan.New = append(plan.New, &imported.Project{ID: "p2", Members: []string{"a", "b"}, Local: &other.Project})
			run(t, plan, append(created, other), first)
			lists := map[string]int64{"p1": plan.New[0].Local.ID, "p2": other.ID}

			below := &models.Task{Title: "In the other list"}
			above := &models.Task{Title: "Its parent", RelatedTasks: models.RelatedTaskMap{models.RelationKindSubtask: {below}}}
			parents := &imported.Project{ID: "p1", LocalID: lists["p1"], Tasks: []*imported.Task{{ID: "above", New: above}}}
			subtasks := &imported.Project{ID: "p2", LocalID: lists["p2"], Tasks: []*imported.Task{{ID: "below", Responsible: "b", New: below}}}
			next := &imported.Import{Source: "service", Me: "b", Here: []*imported.Project{subtasks, parents}}
			in := lists["p2"]
			if parentFirst {
				next.Here = []*imported.Project{parents, subtasks}
				in = lists["p1"]
			}
			res := add(t, next)
			assert.Equal(t, 2, res.Created)
			assert.Zero(t, res.LeftOut)

			s := db.NewReadSession()
			defer s.Close()
			saved, err := models.GetTaskByIDSimple(s, below.ID)
			require.NoError(t, err)
			assert.Equal(t, in, saved.ProjectID)
			related, err := s.Where("task_id = ? AND other_task_id = ? AND relation_kind = ?", above.ID, below.ID, models.RelationKindSubtask).Count(&models.TaskRelation{})
			require.NoError(t, err)
			assert.Equal(t, int64(1), related)
			assert.Equal(t, []int64{second}, assignees(t, below.ID), "theirs, wherever it came")

			// And remembered: not again.
			again := &models.Task{Title: "In the other list"}
			res = add(t, &imported.Import{Source: "service", Me: "b", Here: []*imported.Project{
				{ID: "p2", LocalID: lists["p2"], Tasks: []*imported.Task{{ID: "below", New: again}}},
			}})
			assert.Zero(t, res.Created)
			assert.Zero(t, again.ID)
		})
	}

	t.Run("once: the next import finds them here", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		plan, _ := late(list.Local.ID)
		add(t, plan)
		plan, tasks := late(list.Local.ID)
		res := add(t, plan)
		assert.Zero(t, res.Created)
		assert.Equal(t, int64(8), inList(t, list.Local.ID))
		assert.Zero(t, tasks[0].ID)
	})

	t.Run("not again what was brought and deleted here since", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		require.NoError(t, (&models.Task{ID: list.Tasks[2].Local.ID}).Delete(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()
		plan := again(list.Local.ID)
		// As the import converts it when a look before said nobody brought it.
		plan.Here[0].Tasks[2].New = &models.Task{Title: "Nobody's"}
		res := add(t, plan)
		assert.Zero(t, res.Created)
		assert.Equal(t, 2, res.LeftOut, "that one, and the one that has nothing to create")
	})

	t.Run("again what was deleted here for good: it is no longer known", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		require.NoError(t, (&models.Task{ID: list.Tasks[2].Local.ID}).Delete(s, &user.User{ID: first}))
		require.NoError(t, (&models.Task{ID: list.Tasks[2].Local.ID, ProjectID: list.Local.ID}).DeletePermanently(s, &user.User{ID: first}))
		require.NoError(t, s.Commit())
		s.Close()
		plan := again(list.Local.ID)
		plan.Here[0].Tasks[2].New = &models.Task{Title: "Nobody's"}
		res := add(t, plan)
		assert.Equal(t, 1, res.Created)
		assert.Equal(t, 1, res.LeftOut)
	})

	t.Run("not in an archived list: it takes no writing", func(t *testing.T) {
		setup(t)
		list, _ := imports(t)
		s := db.NewSession()
		_, err := s.ID(list.Local.ID).Cols("is_archived").Update(&models.Project{IsArchived: true})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		r := db.NewReadSession()
		archived, err := imported.Archived(r, []int64{list.Local.ID, 1})
		r.Close()
		require.NoError(t, err)
		assert.Equal(t, map[int64]bool{list.Local.ID: true}, archived)

		// The reader gives such a list's tasks to a list of the person's own.
		// One that was archived after it looked has them with nowhere to go:
		// nothing is saved, and the next try reads it as archived.
		plan, tasks := late(list.Local.ID)
		refused(t, plan, second)
		assert.Zero(t, tasks[0].ID)
		assert.Equal(t, int64(3), inList(t, list.Local.ID))
		r = db.NewReadSession()
		shares, err := r.Where("project_id = ? AND user_id = ?", list.Local.ID, second).Count(&models.ProjectUser{})
		r.Close()
		require.NoError(t, err)
		assert.Zero(t, shares, "the person is not let in either: nothing is saved")

		// With none to create, the person is let in to see it, and nothing is added.
		plan = again(list.Local.ID)
		res := add(t, plan)
		assert.Equal(t, imported.Result{Shares: 1, LeftOut: len(plan.Here[0].Tasks)}, res)
		assert.Equal(t, int64(3), inList(t, list.Local.ID))
	})
}

// finish runs a plan as it is, in an import that creates those projects.
func finish(plan *imported.Import, created []*models.ProjectWithTasksAndBuckets, importer int64) (res imported.Result, err error) {
	err = migration.CriaInsertFromStructure(created, &user.User{ID: importer}, nil, func(s *xorm.Session) (err error) {
		res, err = plan.Finish(s, importer)
		return err
	})
	return res, err
}

func TestAccountOnce(t *testing.T) {
	lists := func(t *testing.T, title string) int64 {
		t.Helper()
		s := db.NewReadSession()
		defer s.Close()
		n, err := s.Where("title = ?", title).Count(&models.Project{})
		require.NoError(t, err)
		return n
	}
	own := func() (*imported.Import, []*models.ProjectWithTasksAndBuckets) {
		return &imported.Import{Source: "service", Me: "a"}, []*models.ProjectWithTasksAndBuckets{{Project: models.Project{Title: "Mine alone"}}}
	}

	setup(t)
	plan, created := own()
	_, err := finish(plan, created, first)
	require.NoError(t, err)
	r := db.NewReadSession()
	brought, err := imported.AccountBrought(r, "service", "a")
	require.NoError(t, err)
	assert.True(t, brought)
	other, err := imported.AccountBrought(r, "service", "b")
	r.Close()
	require.NoError(t, err)
	assert.False(t, other)

	// The same account again, by the same person or another: nothing of it is saved.
	for _, importer := range []int64{first, second} {
		plan, created = own()
		_, err = finish(plan, created, importer)
		require.ErrorIs(t, err, imported.ErrAgain)
	}
	assert.Equal(t, int64(1), lists(t, "Mine alone"))

	// Another account, and one that names nobody, come.
	for _, me := range []string{"b", ""} {
		plan, created = own()
		plan.Me = me
		_, err = finish(plan, created, second)
		require.NoError(t, err)
	}
	assert.Equal(t, int64(3), lists(t, "Mine alone"))

	// Where the server allows it, it comes again.
	plan, created = own()
	plan.Again = true
	_, err = finish(plan, created, first)
	require.NoError(t, err)
	assert.Equal(t, int64(4), lists(t, "Mine alone"))

	// That it was imported is forgotten with the person who imported it.
	s := db.NewSession()
	defer s.Close()
	deleted, err := user.GetUserByID(s, first)
	require.NoError(t, err)
	require.NoError(t, models.DeleteUser(s, deleted))
	require.NoError(t, s.Commit())
	brought, err = imported.AccountBrought(s, "service", "a")
	require.NoError(t, err)
	assert.False(t, brought)
	kept, err := s.Where("kind = ? AND foreign_id = ?", "account", "a").Count(&imported.Origin{})
	require.NoError(t, err)
	assert.Zero(t, kept, "no record of the account is kept")
	plan, created = own()
	_, err = finish(plan, created, second)
	require.NoError(t, err)
}

func TestInbox(t *testing.T) {
	// The person's inbox: their default list.
	inboxOf := func(t *testing.T, userID int64) int64 {
		t.Helper()
		s := db.NewReadSession()
		defer s.Close()
		u, err := user.GetUserByID(s, userID)
		require.NoError(t, err)
		return u.DefaultProjectID
	}
	// A new list of the person's own, made their inbox.
	fresh := func(t *testing.T, userID int64) int64 {
		t.Helper()
		s := db.NewSession()
		defer s.Close()
		project := &models.Project{Title: "Inbox"}
		require.NoError(t, project.Create(s, &user.User{ID: userID}))
		_, err := s.ID(userID).Cols("default_project_id").Update(&user.User{DefaultProjectID: project.ID})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		return project.ID
	}
	live := func(t *testing.T, projectID int64) bool {
		t.Helper()
		s := db.NewReadSession()
		defer s.Close()
		_, err := models.GetProjectSimpleByID(s, projectID)
		if models.IsErrProjectDoesNotExist(err) {
			return false
		}
		require.NoError(t, err)
		return true
	}
	bring := func(t *testing.T) (imported.Result, int64) {
		t.Helper()
		list := &models.ProjectWithTasksAndBuckets{
			Project: models.Project{Title: "Inbox"},
			Tasks:   []*models.TaskWithComments{{Task: models.Task{Title: "From the old inbox"}}},
		}
		res, err := finish(&imported.Import{Source: "service", Me: "a", Inbox: &list.Project}, []*models.ProjectWithTasksAndBuckets{list}, first)
		require.NoError(t, err)
		return res, list.ID
	}

	t.Run("takes the place of an empty inbox, which goes to the trash", func(t *testing.T) {
		setup(t)
		old := fresh(t, first)
		res, brought := bring(t)
		assert.True(t, res.Inbox)
		assert.Equal(t, brought, inboxOf(t, first))
		assert.False(t, live(t, old))
	})

	t.Run("is the inbox of someone who has none", func(t *testing.T) {
		setup(t)
		s := db.NewSession()
		_, err := s.ID(first).Cols("default_project_id").Update(&user.User{})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		res, brought := bring(t)
		assert.True(t, res.Inbox)
		assert.Equal(t, brought, inboxOf(t, first))
	})

	for name, use := range map[string]func(t *testing.T, s *xorm.Session, inbox int64){
		"a task": func(t *testing.T, s *xorm.Session, inbox int64) {
			require.NoError(t, (&models.Task{Title: "Kept", ProjectID: inbox}).Create(s, &user.User{ID: first}))
		},
		"a task in the trash": func(t *testing.T, s *xorm.Session, inbox int64) {
			task := &models.Task{Title: "Kept", ProjectID: inbox}
			require.NoError(t, task.Create(s, &user.User{ID: first}))
			require.NoError(t, task.Delete(s, &user.User{ID: first}))
		},
		"a list under it": func(t *testing.T, s *xorm.Session, inbox int64) {
			require.NoError(t, (&models.Project{Title: "Under", ParentProjectID: &inbox}).Create(s, &user.User{ID: first}))
		},
		"a share": func(t *testing.T, s *xorm.Session, inbox int64) {
			_, err := s.Insert(&models.ProjectUser{ProjectID: inbox, UserID: second, Permission: models.PermissionRead})
			require.NoError(t, err)
		},
		"a share by link": func(t *testing.T, s *xorm.Session, inbox int64) {
			_, err := s.Insert(&models.LinkSharing{ProjectID: inbox, Hash: "inbox-by-link", Permission: models.PermissionRead, SharedByID: first})
			require.NoError(t, err)
		},
		"a webhook": func(t *testing.T, s *xorm.Session, inbox int64) {
			_, err := s.Insert(&models.Webhook{ProjectID: inbox, TargetURL: "https://example.com/hook", Events: []string{"task.created"}, CreatedByID: first})
			require.NoError(t, err)
		},
		"being archived": func(t *testing.T, s *xorm.Session, inbox int64) {
			_, err := s.ID(inbox).Cols("is_archived").Update(&models.Project{IsArchived: true})
			require.NoError(t, err)
		},
	} {
		t.Run("leaves an inbox with "+name+" as it is, and is a list beside it", func(t *testing.T) {
			setup(t)
			old := fresh(t, first)
			s := db.NewSession()
			use(t, s, old)
			require.NoError(t, s.Commit())
			s.Close()
			res, brought := bring(t)
			assert.False(t, res.Inbox)
			assert.Equal(t, old, inboxOf(t, first))
			assert.True(t, live(t, old))
			assert.True(t, live(t, brought))
		})
	}

	t.Run("leaves an inbox that is someone else's list", func(t *testing.T) {
		setup(t)
		old := fresh(t, second)
		s := db.NewSession()
		_, err := s.ID(first).Cols("default_project_id").Update(&user.User{DefaultProjectID: old})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		res, _ := bring(t)
		assert.False(t, res.Inbox)
		assert.Equal(t, old, inboxOf(t, first))
	})
}
