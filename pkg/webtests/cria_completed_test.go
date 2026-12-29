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

package webtests

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"code.vikunja.io/api/pkg/cria/completed"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Project 1 is user1's, with one completed task in the fixtures; user2 has
// nothing to do with it. Project 3 is one user1 may only read.
func TestCriaCompletedTasks(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	stranger := humaTokenFor(t, &testuser2)
	const path = "/api/v2/projects/1/completed-tasks"

	// More completed tasks than the fixtures' one, and the open ones stay open.
	s := db.NewSession()
	_, err = s.Where("project_id = ?", 1).In("id", 3, 4, 5).Cols("done").Update(&models.Task{Done: true})
	require.NoError(t, err)
	total, err := s.Where("project_id = ? AND done = ?", 1, true).Count(&models.Task{})
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(4))
	open, err := s.Where("project_id = ? AND done = ?", 1, false).Count(&models.Task{})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()
	require.Positive(t, open)

	count := func(t *testing.T) int64 {
		t.Helper()
		rec := humaRequest(t, e, http.MethodGet, path, "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body struct {
			Count int64 `json:"count"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body.Count
	}
	remove := func(t *testing.T, query string) (deleted, left int64) {
		t.Helper()
		rec := humaRequest(t, e, http.MethodDelete, path+query, "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body struct {
			Deleted int64 `json:"deleted"`
			Left    int64 `json:"left"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body.Deleted, body.Left
	}

	t.Run("counts the list's completed tasks", func(t *testing.T) {
		assert.Equal(t, total, count(t))
	})

	t.Run("is not for someone who can't see the list, and deleting not for someone who may only read it", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, path, "", stranger, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodDelete, path, "", stranger, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/projects/3/completed-tasks", "", owner, "")
		assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodDelete, "/api/v2/projects/3/completed-tasks", "", owner, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.Equal(t, total, count(t), "nothing was deleted")
	})

	t.Run("refuses a limit past the most at once", func(t *testing.T) {
		// The route's own limit is the package's: one past it is refused, and it is taken (below).
		rec := humaRequest(t, e, http.MethodDelete, path+"?limit="+strconv.Itoa(completed.MaxAtOnce+1), "", owner, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodDelete, path+"?limit=0", "", owner, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	})

	t.Run("deletes so many at once, the oldest first, then the rest, and leaves the open tasks", func(t *testing.T) {
		var oldest []int64
		s := db.NewSession()
		require.NoError(t, s.Table(&models.Task{}).Where("project_id = ? AND done = ?", 1, true).Cols("id").OrderBy("id").Limit(3).Find(&oldest))
		s.Close()
		require.Len(t, oldest, 3)

		events.ClearDispatchedEvents()
		deleted, left := remove(t, "?limit=2")
		assert.Equal(t, int64(2), deleted)
		assert.Equal(t, total-2, left)
		s = db.NewSession()
		for n, id := range oldest {
			has, err := s.ID(id).Exist(&models.Task{})
			require.NoError(t, err)
			assert.Equal(t, n == 2, has, "the two oldest are in the trash, the third is not: task %d", id)
		}
		s.Close()
		assert.Equal(t, 2, events.CountDispatchedEvents((&models.TaskDeletedEvent{}).Name()), "each with its event")
		for _, event := range events.GetDispatchedEvents((&models.TaskDeletedEvent{}).Name()) {
			assert.True(t, event.(*models.TaskDeletedEvent).CriaQuiet, "which notifies nobody: whoever follows the list would hear of every task")
		}

		deleted, left = remove(t, "")
		assert.Equal(t, total-2, deleted)
		assert.Zero(t, left)
		assert.Zero(t, count(t))

		// What is in the trash is not counted, and not deleted again.
		deleted, left = remove(t, "?limit="+strconv.Itoa(completed.MaxAtOnce))
		assert.Zero(t, deleted, "nothing left to delete")
		assert.Zero(t, left)

		s = db.NewSession()
		defer s.Close()
		still, err := s.Where("project_id = ? AND done = ?", 1, false).Count(&models.Task{})
		require.NoError(t, err)
		assert.Equal(t, open, still, "the open tasks are all there")
		// In the trash, to be had back.
		trashed, err := s.Unscoped().Where("project_id = ? AND done = ? AND deleted_at IS NOT NULL", 1, true).Count(&models.Task{})
		require.NoError(t, err)
		assert.GreaterOrEqual(t, trashed, total)
	})
}
