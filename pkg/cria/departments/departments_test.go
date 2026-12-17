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

package departments_test

import (
	"fmt"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/departments"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func TestMain(m *testing.M) { criatest.Main(m) }

// From the fixtures: user 1 owns project 1, the store here. Project 2 is
// someone else's.
var doer = &user.User{ID: 1}

const store, otherProject = int64(1), int64(2)

// write runs a change in a transaction of its own.
func write[T any](t *testing.T, change func(s *xorm.Session) (T, error)) T {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	out, err := change(s)
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	return out
}

// fails runs a change that is refused, and returns the error.
func fails(t *testing.T, change func(s *xorm.Session) error) error {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	err := change(s)
	require.Error(t, err)
	require.NoError(t, s.Rollback())
	return err
}

func add(t *testing.T, projectID int64, title string) *departments.Department {
	t.Helper()
	return write(t, func(s *xorm.Session) (*departments.Department, error) {
		return departments.Create(s, projectID, title)
	})
}

func titles(t *testing.T, projectID int64) []string {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	list, err := departments.List(s, projectID)
	require.NoError(t, err)
	out := make([]string, 0, len(list))
	for position, d := range list {
		assert.Equal(t, int64(position), d.Position, d.Title)
		out = append(out, d.Title)
	}
	return out
}

// item makes a task in the store.
func item(t *testing.T, title string) int64 {
	t.Helper()
	task := &models.Task{Title: title, ProjectID: store}
	write(t, func(s *xorm.Session) (any, error) { return nil, task.Create(s, doer) })
	return task.ID
}

func put(t *testing.T, taskID, departmentID int64) {
	t.Helper()
	write(t, func(s *xorm.Session) (*departments.TaskDepartment, error) {
		return departments.Set(s, taskID, departmentID)
	})
}

// of is the id of the department a task is in, 0 for none.
func of(t *testing.T, taskID int64) int64 {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	task := &models.Task{}
	has, err := s.Unscoped().Where("id = ?", taskID).Get(task)
	require.NoError(t, err)
	require.True(t, has)
	row, err := departments.OfTask(s, task)
	require.NoError(t, err)
	return row.DepartmentID
}

// suggested is the title of the department suggested for a task title.
func suggested(t *testing.T, projectID int64, title string) string {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	suggestion, err := departments.Suggest(s, projectID, title)
	require.NoError(t, err)
	if suggestion.Department == nil {
		return ""
	}
	return suggestion.Department.Title
}

func TestNormalize(t *testing.T) {
	for title, item := range map[string]string{
		"milk":                      "milk",
		"  Whole   MILK ":           "whole milk",
		"Eggs":                      "egg",
		"egg":                       "egg",
		"Milk, (2%)":                "milk 2",
		"tomatoes":                  "tomato",
		"Tomato":                    "tomato",
		"cookies":                   "cooky",
		"cookie":                    "cooky",
		"berries":                   "berry",
		"berry":                     "berry",
		"peaches":                   "peach",
		"peach":                     "peach",
		"glasses":                   "glass",
		"glass":                     "glass",
		"loaves":                    "loaf",
		"loaf":                      "loaf",
		"olives":                    "olif",
		"olive":                     "olif",
		"knives":                    "knif",
		"knife":                     "knif",
		"boxes":                     "box",
		"hummus":                    "hummus",
		"swiss cheese":              "swiss cheese",
		"Swiss cheeses":             "swiss cheese",
		"peas":                      "pea",
		"gas":                       "gas",
		"green beans":               "green bean",
		"Äpfel":                     "äpfel",
		"…":                         "",
		" ":                         "",
		"- !":                       "",
		fmt.Sprint(make([]int, 60)): "",
	} {
		assert.Equal(t, item, departments.Normalize(title), "%q", title)
	}
}

func TestDepartments(t *testing.T) {
	db.LoadAndAssertFixtures(t)

	assert.Empty(t, titles(t, store), "a project is no store until it has departments")

	produce := add(t, store, "  Produce ")
	assert.Equal(t, "Produce", produce.Title)
	assert.Equal(t, store, produce.ProjectID)
	assert.False(t, produce.Created.IsZero())
	dairy := add(t, store, "Dairy")
	bakery := add(t, store, "Bakery")
	assert.Equal(t, []string{"Produce", "Dairy", "Bakery"}, titles(t, store))

	t.Run("titles", func(t *testing.T) {
		err := fails(t, func(s *xorm.Session) error {
			_, err := departments.Create(s, store, "dairy")
			return err
		})
		require.ErrorAs(t, err, new(*departments.ErrDepartmentExists))
		for _, title := range []string{"", "   ", string(make([]rune, departments.MaxTitle+1))} {
			err = fails(t, func(s *xorm.Session) error {
				_, err := departments.Create(s, store, title)
				return err
			})
			require.ErrorAs(t, err, new(*departments.ErrInvalidTitle))
		}
		// Another project's departments are its own.
		add(t, otherProject, "Dairy")
		assert.Equal(t, []string{"Dairy"}, titles(t, otherProject))
	})

	t.Run("rename", func(t *testing.T) {
		renamed := write(t, func(s *xorm.Session) (*departments.Department, error) {
			return departments.Rename(s, store, bakery.ID, "Bread")
		})
		assert.Equal(t, "Bread", renamed.Title)
		assert.Equal(t, bakery.Position, renamed.Position)
		// Its own title in another case is no clash.
		write(t, func(s *xorm.Session) (*departments.Department, error) {
			return departments.Rename(s, store, bakery.ID, "BREAD")
		})
		err := fails(t, func(s *xorm.Session) error {
			_, err := departments.Rename(s, store, bakery.ID, "Dairy")
			return err
		})
		require.ErrorAs(t, err, new(*departments.ErrDepartmentExists))
		// Not through another project.
		err = fails(t, func(s *xorm.Session) error {
			_, err := departments.Rename(s, otherProject, bakery.ID, "Mine")
			return err
		})
		require.ErrorAs(t, err, new(*departments.ErrDepartmentDoesNotExist))
		assert.Equal(t, []string{"Produce", "Dairy", "BREAD"}, titles(t, store))
	})

	t.Run("order", func(t *testing.T) {
		reorder := func(ids ...int64) ([]*departments.Department, error) {
			s := db.NewSession()
			defer s.Close()
			list, err := departments.Reorder(s, store, ids)
			if err != nil {
				return nil, s.Rollback()
			}
			return list, s.Commit()
		}
		list, err := reorder(bakery.ID, dairy.ID, produce.ID)
		require.NoError(t, err)
		require.Len(t, list, 3)
		assert.Equal(t, bakery.ID, list[0].ID)
		assert.Equal(t, []string{"BREAD", "Dairy", "Produce"}, titles(t, store))

		// The ones left out follow, as they were.
		_, err = reorder(produce.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{"Produce", "BREAD", "Dairy"}, titles(t, store))

		for _, ids := range [][]int64{{dairy.ID, dairy.ID}, {dairy.ID, 9999}} {
			err := fails(t, func(s *xorm.Session) error {
				_, err := departments.Reorder(s, store, ids)
				return err
			})
			require.ErrorAs(t, err, new(*departments.ErrInvalidOrder))
		}
		assert.Equal(t, []string{"Produce", "BREAD", "Dairy"}, titles(t, store))
	})

	t.Run("delete", func(t *testing.T) {
		milk := item(t, "Milk")
		put(t, milk, dairy.ID)
		assert.Equal(t, "Dairy", suggested(t, store, "milk"))

		err := fails(t, func(s *xorm.Session) error { return departments.Delete(s, otherProject, dairy.ID) })
		require.ErrorAs(t, err, new(*departments.ErrDepartmentDoesNotExist))
		write(t, func(s *xorm.Session) (any, error) { return nil, departments.Delete(s, store, dairy.ID) })

		assert.Equal(t, []string{"Produce", "BREAD"}, titles(t, store))
		assert.Zero(t, of(t, milk))
		assert.Empty(t, suggested(t, store, "milk"))
		db.AssertMissing(t, "cria_task_departments", map[string]interface{}{"department_id": dairy.ID})
		db.AssertMissing(t, "cria_department_memory", map[string]interface{}{"department_id": dairy.ID})
		// A new one still comes last.
		add(t, store, "Frozen")
		assert.Equal(t, []string{"Produce", "BREAD", "Frozen"}, titles(t, store))
	})

	t.Run("a project in the trash", func(t *testing.T) {
		err := fails(t, func(s *xorm.Session) error {
			_, err := departments.Create(s, 99999, "Dairy")
			return err
		})
		assert.True(t, models.IsErrProjectDoesNotExist(err), "%v", err)
	})
}

func TestAProjectHasAtMostSoManyDepartments(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	write(t, func(s *xorm.Session) (any, error) {
		for n := range departments.MaxDepartments {
			if _, err := departments.Create(s, store, fmt.Sprintf("Aisle %d", n)); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	err := fails(t, func(s *xorm.Session) error {
		_, err := departments.Create(s, store, "One more")
		return err
	})
	require.ErrorAs(t, err, new(*departments.ErrTooManyDepartments))
}

func TestTaskDepartments(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	produce, dairy := add(t, store, "Produce"), add(t, store, "Dairy")
	theirs := add(t, otherProject, "Dairy")
	eggs := item(t, "Eggs")

	assert.Zero(t, of(t, eggs))
	assert.Empty(t, suggested(t, store, "eggs"))

	put(t, eggs, produce.ID)
	assert.Equal(t, produce.ID, of(t, eggs))

	t.Run("the project remembers", func(t *testing.T) {
		for _, title := range []string{"Eggs", "egg", "  EGGS ", "eggs!"} {
			assert.Equal(t, "Produce", suggested(t, store, title), "%q", title)
		}
		assert.Empty(t, suggested(t, store, "eggplant"))
		assert.Empty(t, suggested(t, otherProject, "eggs"), "each project its own")

		// A correction replaces it.
		put(t, eggs, dairy.ID)
		assert.Equal(t, dairy.ID, of(t, eggs))
		assert.Equal(t, "Dairy", suggested(t, store, "egg"))
		// Also one made on another task of the same name.
		more := item(t, "egg")
		put(t, more, produce.ID)
		assert.Equal(t, "Produce", suggested(t, store, "Eggs"))
		assert.Equal(t, dairy.ID, of(t, eggs), "the first task stays where it was put")
		put(t, more, dairy.ID)

		s := db.NewReadSession()
		defer s.Close()
		count, err := s.Where("project_id = ?", store).Count(&departments.Remembered{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), count, "one item, however it was written")
	})

	t.Run("only a department of the task's project", func(t *testing.T) {
		for _, id := range []int64{theirs.ID, 0, 9999} {
			err := fails(t, func(s *xorm.Session) error {
				_, err := departments.Set(s, eggs, id)
				return err
			})
			require.ErrorAs(t, err, new(*departments.ErrDepartmentDoesNotExist))
		}
		err := fails(t, func(s *xorm.Session) error {
			_, err := departments.Set(s, 99999, dairy.ID)
			return err
		})
		assert.True(t, models.IsErrTaskDoesNotExist(err), "%v", err)
		assert.Equal(t, dairy.ID, of(t, eggs))
	})

	t.Run("a title that is no item is not remembered", func(t *testing.T) {
		odd := item(t, "!!!")
		put(t, odd, produce.ID)
		assert.Equal(t, produce.ID, of(t, odd))
		db.AssertMissing(t, "cria_department_memory", map[string]interface{}{"item": ""})
	})

	t.Run("taking a task out keeps the memory", func(t *testing.T) {
		write(t, func(s *xorm.Session) (any, error) { return nil, departments.Clear(s, eggs) })
		assert.Zero(t, of(t, eggs))
		assert.Equal(t, "Dairy", suggested(t, store, "eggs"))
		// Again is no error.
		write(t, func(s *xorm.Session) (any, error) { return nil, departments.Clear(s, eggs) })
	})
}

func TestDepartmentsOfAProjectsTasks(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	produce, dairy := add(t, store, "Produce"), add(t, store, "Dairy")
	theirs := add(t, otherProject, "Dairy")

	// Tasks 1 and 3 are open, task 2 is done; all are in the store.
	put(t, 1, produce.ID)
	put(t, 2, dairy.ID)
	put(t, 3, dairy.ID)
	// Task 15 is in another project... and its row here is stale.
	write(t, func(s *xorm.Session) (any, error) {
		return s.Insert(&departments.TaskDepartment{TaskID: 15, DepartmentID: theirs.ID},
			&departments.TaskDepartment{TaskID: 4, DepartmentID: theirs.ID})
	})

	read := func(withDone bool, page, perPage int) (map[int64]int64, int64) {
		s := db.NewReadSession()
		defer s.Close()
		rows, total, err := departments.OfProject(s, store, withDone, page, perPage)
		require.NoError(t, err)
		out := make(map[int64]int64, len(rows))
		for _, row := range rows {
			out[row.TaskID] = row.DepartmentID
		}
		return out, total
	}

	got, total := read(false, 1, 50)
	assert.Equal(t, map[int64]int64{1: produce.ID, 3: dairy.ID}, got)
	assert.Equal(t, int64(2), total)

	got, total = read(true, 1, 50)
	assert.Equal(t, map[int64]int64{1: produce.ID, 2: dairy.ID, 3: dairy.ID}, got)
	assert.Equal(t, int64(3), total)

	got, total = read(true, 2, 2)
	assert.Equal(t, map[int64]int64{3: dairy.ID}, got, "by task id, a page at a time")
	assert.Equal(t, int64(3), total)

	// A task in the trash is left out.
	write(t, func(s *xorm.Session) (any, error) { return nil, (&models.Task{ID: 1}).Delete(s, doer) })
	got, total = read(true, 1, 50)
	assert.Equal(t, map[int64]int64{2: dairy.ID, 3: dairy.ID}, got)
	assert.Equal(t, int64(2), total)
}

func TestTheDepartmentFollowsTheTask(t *testing.T) {
	t.Run("a task moved to another project loses it", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		dairy := add(t, store, "Dairy")
		milk := item(t, "Milk")
		put(t, milk, dairy.ID)
		write(t, func(s *xorm.Session) (any, error) {
			return s.Insert(&models.ProjectUser{UserID: doer.ID, ProjectID: otherProject, Permission: models.PermissionWrite})
		})

		move := func(projectID int64) {
			write(t, func(s *xorm.Session) (any, error) {
				task := &models.Task{ID: milk}
				if err := task.ReadOne(s, doer); err != nil {
					return nil, err
				}
				task.ProjectID = projectID
				return nil, task.Update(s, doer)
			})
		}
		move(otherProject)
		assert.Zero(t, of(t, milk), "at once, before the queue has tidied up")
		db.AssertExists(t, "cria_task_departments", map[string]interface{}{"task_id": milk}, false)

		// The queue's listener, which tests don't run.
		events.TestListener(t, &models.TaskUpdatedEvent{Task: &models.Task{ID: milk}}, &departments.Listener{On: (&models.TaskUpdatedEvent{}).Name()})
		db.AssertMissing(t, "cria_task_departments", map[string]interface{}{"task_id": milk})
		move(store)
		assert.Zero(t, of(t, milk), "nor does it come back with the task")
		assert.Equal(t, "Dairy", suggested(t, store, "milk"), "the store still remembers")
	})

	t.Run("an update that leaves it in its project doesn't", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		dairy := add(t, store, "Dairy")
		put(t, 1, dairy.ID)
		events.TestListener(t, &models.TaskUpdatedEvent{Task: &models.Task{ID: 1}}, &departments.Listener{On: (&models.TaskUpdatedEvent{}).Name()})
		// Nor one for a task in the trash, which may be restored.
		write(t, func(s *xorm.Session) (any, error) { return nil, (&models.Task{ID: 1}).Delete(s, doer) })
		events.TestListener(t, &models.TaskUpdatedEvent{Task: &models.Task{ID: 1}}, &departments.Listener{On: (&models.TaskUpdatedEvent{}).Name()})
		assert.Equal(t, dairy.ID, of(t, 1))
	})

	t.Run("deleting the task for good removes it", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		dairy := add(t, store, "Dairy")
		put(t, 1, dairy.ID)
		write(t, func(s *xorm.Session) (any, error) { return nil, (&models.Task{ID: 1}).Delete(s, doer) })
		write(t, func(s *xorm.Session) (any, error) {
			trashed := &models.Task{}
			if _, err := s.Unscoped().ID(1).Get(trashed); err != nil {
				return nil, err
			}
			return nil, trashed.DeletePermanently(s, doer)
		})
		db.AssertMissing(t, "cria_task_departments", map[string]interface{}{"task_id": 1})
	})

	t.Run("duplicating the task copies it", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		files.InitTestFileFixtures(t) // the task's attachments are copied too
		dairy := add(t, store, "Dairy")
		put(t, 1, dairy.ID)
		td := &models.TaskDuplicate{TaskID: 1}
		write(t, func(s *xorm.Session) (any, error) { return nil, td.Create(s, doer) })
		assert.Equal(t, dairy.ID, of(t, td.Task.ID))
		// A task without one stays without.
		td = &models.TaskDuplicate{TaskID: 3}
		write(t, func(s *xorm.Session) (any, error) { return nil, td.Create(s, doer) })
		assert.Zero(t, of(t, td.Task.ID))
	})
}

func TestAStoreIsDuplicatedWithItsDepartments(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t) // the project's attachments are copied too
	add(t, store, "Produce")
	dairy := add(t, store, "Dairy")
	add(t, store, "Empty")
	put(t, 1, dairy.ID)
	// Remembered a while ago, and the copy knows since when.
	long := time.Now().Add(-time.Hour).Truncate(time.Second)
	write(t, func(s *xorm.Session) (any, error) {
		return s.Where("project_id = ?", store).Cols("updated").NoAutoTime().Update(&departments.Remembered{Updated: long})
	})

	pd := &models.ProjectDuplicate{ProjectID: store}
	write(t, func(s *xorm.Session) (any, error) {
		can, err := pd.CanCreate(s, doer) // also loads the project Create copies
		if err != nil || !can {
			return nil, fmt.Errorf("may not duplicate: %v %w", can, err)
		}
		return nil, pd.Create(s, doer)
	})
	copyID := pd.Project.ID
	require.NotEqual(t, store, copyID)

	assert.Equal(t, []string{"Produce", "Dairy", "Empty"}, titles(t, copyID))
	assert.Equal(t, "Dairy", suggested(t, copyID, "task #1"))

	s := db.NewReadSession()
	defer s.Close()
	remembered := &departments.Remembered{}
	has, err := s.Where("project_id = ?", copyID).Get(remembered)
	require.NoError(t, err)
	require.True(t, has)
	assert.WithinDuration(t, long, remembered.Updated, time.Second)
	rows, total, err := departments.OfProject(s, copyID, true, 1, 50)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	copied, err := departments.Get(s, copyID, rows[0].DepartmentID)
	require.NoError(t, err)
	assert.Equal(t, "Dairy", copied.Title)
	assert.NotEqual(t, dairy.ID, copied.ID, "the copy has departments of its own")
	assert.NotEqual(t, int64(1), rows[0].TaskID)
	// The original is as it was.
	assert.Equal(t, dairy.ID, of(t, 1))
	assert.Equal(t, []string{"Produce", "Dairy", "Empty"}, titles(t, store))
}

// Project 6 has one task. Whatever the hooks' order, its copy
// gets one department: the copied project's.
func TestAStoreWithOneTaskIsDuplicated(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t)
	owner := &user.User{ID: 6}
	var tasks []*models.Task
	write(t, func(s *xorm.Session) (any, error) { return nil, s.Where("project_id = ?", 6).Find(&tasks) })
	require.Len(t, tasks, 1, "the fixtures changed: pick a project with one task")
	dairy := add(t, 6, "Dairy")
	put(t, tasks[0].ID, dairy.ID)

	pd := &models.ProjectDuplicate{ProjectID: 6}
	write(t, func(s *xorm.Session) (any, error) {
		can, err := pd.CanCreate(s, owner)
		if err != nil || !can {
			return nil, fmt.Errorf("may not duplicate: %v %w", can, err)
		}
		return nil, pd.Create(s, owner)
	})
	s := db.NewReadSession()
	defer s.Close()
	rows, total, err := departments.OfProject(s, pd.Project.ID, true, 1, 50)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	assert.NotEqual(t, dairy.ID, rows[0].DepartmentID)
}

func TestAProjectDeletedForGoodLosesItsDepartments(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	dairy := add(t, store, "Dairy")
	theirs := add(t, otherProject, "Dairy")
	put(t, 1, dairy.ID)

	events.TestListener(t, &models.ProjectPurgedEvent{Project: &models.Project{ID: store}}, &departments.Listener{On: (&models.ProjectPurgedEvent{}).Name()})

	db.AssertMissing(t, "cria_store_departments", map[string]interface{}{"project_id": store})
	db.AssertMissing(t, "cria_task_departments", map[string]interface{}{"department_id": dairy.ID})
	db.AssertMissing(t, "cria_department_memory", map[string]interface{}{"project_id": store})
	db.AssertExists(t, "cria_store_departments", map[string]interface{}{"id": theirs.ID}, false)
}

func TestTheMemoryForgetsWhatWasSetLongestAgo(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	dairy := add(t, store, "Dairy")
	write(t, func(s *xorm.Session) (any, error) {
		long := time.Now().Add(-time.Hour)
		rows := make([]*departments.Remembered, 0, departments.MaxRemembered)
		for n := range departments.MaxRemembered {
			rows = append(rows, &departments.Remembered{
				ProjectID: store, Item: fmt.Sprintf("item %d", n), DepartmentID: dairy.ID,
				Updated: long.Add(time.Duration(n) * time.Second),
			})
		}
		for len(rows) > 0 {
			part := rows[:500]
			rows = rows[500:]
			if _, err := s.NoAutoTime().Insert(&part); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	require.Equal(t, "Dairy", suggested(t, store, "item 0"))

	// The oldest is set again, to the department it has: it is no longer
	// the one to go.
	put(t, item(t, "Item 0"), dairy.ID)
	put(t, item(t, "Milk"), dairy.ID)

	assert.Equal(t, "Dairy", suggested(t, store, "milk"))
	assert.Equal(t, "Dairy", suggested(t, store, "item 0"), "set again just now")
	assert.Empty(t, suggested(t, store, "item 1"), "the one set longest ago made room")
	assert.Equal(t, "Dairy", suggested(t, store, "item 2"))
	s := db.NewReadSession()
	defer s.Close()
	count, err := s.Where("project_id = ?", store).Count(&departments.Remembered{})
	require.NoError(t, err)
	assert.Equal(t, int64(departments.MaxRemembered), count)
}
