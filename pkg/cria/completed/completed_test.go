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

package completed

import (
	"testing"

	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func TestMain(m *testing.M) { criatest.Main(m) }

// Project 1 is user 1's. A task that is opened again, moved to another
// list or deleted after a round picked it is not deleted by the round.
func TestDeleteLooksAgain(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t)

	s := db.NewSession()
	completedTasks := []*models.Task{}
	for n, title := range []string{"Stays done", "Opened again", "Moved", "Deleted"} {
		task := &models.Task{Title: title, ProjectID: 1, Done: true, CreatedByID: 1, Index: int64(9000 + n)}
		// One by one: each gets its id.
		_, err := s.Insert(task)
		require.NoError(t, err)
		completedTasks = append(completedTasks, task)
	}
	require.NoError(t, s.Commit())
	s.Close()
	stays, opened, moved, gone := completedTasks[0].ID, completedTasks[1].ID, completedTasks[2].ID, completedTasks[3].ID

	rounds := 0
	// In the round's own transaction: SQLite has one writer, and to the round it is the same, the tasks are other than it picked them.
	picked = func(other *xorm.Session, ids []int64) {
		rounds++
		if rounds > 1 {
			assert.NotContains(t, ids, gone, "picked again without what is gone")
			return
		}
		require.Subset(t, ids, []int64{stays, opened, moved, gone})
		_, err := other.ID(opened).Cols("done").Update(&models.Task{Done: false})
		require.NoError(t, err)
		_, err = other.ID(moved).Cols("project_id").Update(&models.Task{ProjectID: 2})
		require.NoError(t, err)
		_, err = other.ID(gone).Delete(&models.Task{})
		require.NoError(t, err)
	}
	t.Cleanup(func() { picked = func(*xorm.Session, []int64) {} })

	s = db.NewSession()
	defer s.Close()
	before, err := Count(s, 1)
	require.NoError(t, err)
	deleted, left, err := Delete(s, &user.User{ID: 1}, 1, 0)
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	assert.Equal(t, 2, rounds)
	// Three of what was counted are no longer the list's completed tasks.
	assert.Equal(t, before-3, deleted)
	assert.Zero(t, left)

	check := db.NewSession()
	defer check.Close()
	for id, here := range map[int64]bool{stays: false, opened: true, moved: true} {
		has, err := check.ID(id).Exist(&models.Task{})
		require.NoError(t, err)
		assert.Equal(t, here, has, "task %d", id)
	}
}
