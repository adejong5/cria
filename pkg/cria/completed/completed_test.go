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
// list or deleted after a round picked it is not deleted by the round, and
// the round deletes the rest. Project 10 is shared with user 1 for writing,
// project 3 for reading only, and project 21 is their own, archived.
func TestDeleteLooksAgain(t *testing.T) {
	for _, c := range []struct {
		name string
		// What happens to the task after it was picked.
		change func(t *testing.T, s *xorm.Session, id int64)
		// How often the round picks: again when the lock refuses.
		rounds int
		// Whether the task is still there, not in the trash.
		stays bool
	}{
		{"opened again", func(t *testing.T, s *xorm.Session, id int64) {
			_, err := s.ID(id).Cols("done").Update(&models.Task{Done: false})
			require.NoError(t, err)
		}, 1, true},
		{"moved to a list the person can write to", func(t *testing.T, s *xorm.Session, id int64) {
			_, err := s.ID(id).Cols("project_id").Update(&models.Task{ProjectID: 10})
			require.NoError(t, err)
		}, 1, true},
		{"moved to an archived list", func(t *testing.T, s *xorm.Session, id int64) {
			_, err := s.ID(id).Cols("project_id").Update(&models.Task{ProjectID: 21})
			require.NoError(t, err)
		}, 2, true},
		{"moved to a list the person can't write to", func(t *testing.T, s *xorm.Session, id int64) {
			_, err := s.ID(id).Cols("project_id").Update(&models.Task{ProjectID: 3})
			require.NoError(t, err)
		}, 2, true},
		{"deleted", func(t *testing.T, s *xorm.Session, id int64) {
			_, err := s.ID(id).Delete(&models.Task{})
			require.NoError(t, err)
		}, 2, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			db.LoadAndAssertFixtures(t)
			files.InitTestFileFixtures(t)

			s := db.NewSession()
			defer s.Close()
			changed := &models.Task{Title: "Changed", ProjectID: 1, Done: true, CreatedByID: 1, Index: 9000}
			_, err := s.Insert(changed)
			require.NoError(t, err)
			kept := &models.Task{Title: "Stays done", ProjectID: 1, Done: true, CreatedByID: 1, Index: 9001}
			_, err = s.Insert(kept)
			require.NoError(t, err)
			require.NoError(t, s.Commit())
			before, err := Count(s, 1)
			require.NoError(t, err)

			rounds := 0
			// In the round's own transaction: SQLite has one writer, and to
			// the round it is the same, the task is other than it picked it.
			picked := func(other *xorm.Session, ids []int64) {
				rounds++
				if rounds > 1 {
					assert.NotContains(t, ids, changed.ID, "picked again without it")
					return
				}
				require.Subset(t, ids, []int64{changed.ID, kept.ID})
				c.change(t, other, changed.ID)
			}

			deleted, left, err := deleteRound(s, &user.User{ID: 1}, 1, 0, picked)
			require.NoError(t, err)
			require.NoError(t, s.Commit())
			assert.Equal(t, c.rounds, rounds)
			assert.Equal(t, before-1, deleted, "all but the one that changed")
			assert.Zero(t, left)

			check := db.NewSession()
			defer check.Close()
			has, err := check.ID(changed.ID).Exist(&models.Task{})
			require.NoError(t, err)
			assert.Equal(t, c.stays, has)
			has, err = check.ID(kept.ID).Exist(&models.Task{})
			require.NoError(t, err)
			assert.False(t, has, "the other is in the trash")
		})
	}
}

// A round whose tasks change at every pick deletes none and fails nobody.
func TestDeleteGivesUp(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t)

	s := db.NewSession()
	defer s.Close()
	for n := range tries {
		_, err := s.Insert(&models.Task{Title: "Changes", ProjectID: 1, Done: true, CreatedByID: 1, Index: int64(9000 + n)})
		require.NoError(t, err)
	}
	require.NoError(t, s.Commit())
	before, err := Count(s, 1)
	require.NoError(t, err)

	rounds := 0
	// Each time, the oldest of what was picked is moved to a list the person can't write to.
	picked := func(other *xorm.Session, ids []int64) {
		rounds++
		require.NotEmpty(t, ids)
		_, err := other.ID(ids[0]).Cols("project_id").Update(&models.Task{ProjectID: 3})
		require.NoError(t, err)
	}
	deleted, left, err := deleteRound(s, &user.User{ID: 1}, 1, 0, picked)
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	assert.Equal(t, tries, rounds)
	assert.Zero(t, deleted)
	assert.Equal(t, before-int64(tries), left)
}
