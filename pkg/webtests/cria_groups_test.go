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
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type criaProjectJSON struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// User 1 owns project 1, which has tasks, and can only read project 9;
// user 2 has nothing to do with what user 1 makes here.
func TestCriaGroups(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	stranger := humaTokenFor(t, &testuser2)

	do := func(t *testing.T, method, path, body, token string, want int, into any) {
		t.Helper()
		contentType := ""
		if method == http.MethodPatch {
			contentType = "application/merge-patch+json"
		}
		rec := humaRequest(t, e, method, path, body, token, contentType)
		require.Equal(t, want, rec.Code, rec.Body.String())
		if into != nil {
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), into), rec.Body.String())
		}
	}
	groupsAmong := func(t *testing.T, token string, ids ...int64) (found []int64) {
		t.Helper()
		query := ""
		for i, id := range ids {
			if i > 0 {
				query += ","
			}
			query += fmt.Sprint(id)
		}
		var got []struct {
			ProjectID int64 `json:"project_id"`
		}
		do(t, http.MethodGet, "/api/v2/cria/groups?project_ids="+query, "", token, http.StatusOK, &got)
		for _, g := range got {
			found = append(found, g.ProjectID)
		}
		return found
	}
	newList := func(t *testing.T, title string, parent int64) (p criaProjectJSON) {
		t.Helper()
		do(t, http.MethodPost, "/api/v2/projects", fmt.Sprintf(`{"title":%q,"parent_project_id":%d}`, title, parent), owner, http.StatusCreated, &p)
		return p
	}
	groupPath := func(id int64) string { return fmt.Sprintf("/api/v2/projects/%d/group", id) }
	newTask := func(t *testing.T, project int64, want int) (task struct {
		ID int64 `json:"id"`
	}) {
		t.Helper()
		do(t, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/tasks", project), `{"title":"milk"}`, owner, want, &task)
		return task
	}

	var group criaProjectJSON
	do(t, http.MethodPost, "/api/v2/cria/groups", `{"title":"Shops","hex_color":"ff0000"}`, owner, http.StatusCreated, &group)
	assert.Equal(t, "Shops", group.Title)
	require.NotZero(t, group.ID)
	list := newList(t, "Corner shop", group.ID)

	t.Run("create", func(t *testing.T) {
		do(t, http.MethodPost, "/api/v2/cria/groups", `{}`, owner, http.StatusUnprocessableEntity, nil)
		do(t, http.MethodPost, "/api/v2/cria/groups", `{"title":""}`, owner, http.StatusUnprocessableEntity, nil)
		do(t, http.MethodPost, "/api/v2/cria/groups", `{"title":"x"}`, "", http.StatusUnauthorized, nil)
	})

	t.Run("which are groups", func(t *testing.T) {
		assert.Equal(t, []int64{group.ID}, groupsAmong(t, owner, 1, group.ID, list.ID, 99999))
		assert.Empty(t, groupsAmong(t, owner, 1))
		// Not someone else's.
		assert.Empty(t, groupsAmong(t, stranger, group.ID))
		do(t, http.MethodGet, "/api/v2/cria/groups", "", owner, http.StatusUnprocessableEntity, nil)
	})

	t.Run("a group takes no tasks", func(t *testing.T) {
		newTask(t, group.ID, http.StatusConflict)
		task := newTask(t, list.ID, http.StatusCreated)
		// Nor one that is moved into it.
		path := fmt.Sprintf("/api/v2/tasks/%d", task.ID)
		rec := humaRequest(t, e, http.MethodPatch, path, fmt.Sprintf(`{"project_id":%d}`, group.ID), owner, "application/merge-patch+json")
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		var read struct {
			ProjectID int64 `json:"project_id"`
		}
		do(t, http.MethodGet, path, "", owner, http.StatusOK, &read)
		assert.Equal(t, list.ID, read.ProjectID)
	})

	t.Run("make and unmake", func(t *testing.T) {
		plain := newList(t, "Plans", 0)
		do(t, http.MethodPut, groupPath(plain.ID), "", stranger, http.StatusForbidden, nil)
		do(t, http.MethodPut, groupPath(plain.ID), "", owner, http.StatusNoContent, nil)
		do(t, http.MethodPut, groupPath(plain.ID), "", owner, http.StatusNoContent, nil)
		assert.Equal(t, []int64{plain.ID}, groupsAmong(t, owner, plain.ID))
		newTask(t, plain.ID, http.StatusConflict)

		do(t, http.MethodDelete, groupPath(plain.ID), "", stranger, http.StatusForbidden, nil)
		do(t, http.MethodDelete, groupPath(plain.ID), "", owner, http.StatusNoContent, nil)
		do(t, http.MethodDelete, groupPath(plain.ID), "", owner, http.StatusNoContent, nil)
		assert.Empty(t, groupsAmong(t, owner, plain.ID))

		// With a task in it, it stays a list: also when the task is in the trash.
		task := newTask(t, plain.ID, http.StatusCreated)
		do(t, http.MethodPut, groupPath(plain.ID), "", owner, http.StatusConflict, nil)
		do(t, http.MethodDelete, fmt.Sprintf("/api/v2/tasks/%d", task.ID), "", owner, http.StatusNoContent, nil)
		do(t, http.MethodPut, groupPath(plain.ID), "", owner, http.StatusConflict, nil)
		assert.Empty(t, groupsAmong(t, owner, plain.ID))

		// Read access is not enough, and a project that isn't there is not found.
		do(t, http.MethodPut, groupPath(9), "", owner, http.StatusForbidden, nil)
		do(t, http.MethodPut, groupPath(99999), "", owner, http.StatusNotFound, nil)
	})

	t.Run("the default project stays a list", func(t *testing.T) {
		inbox := newList(t, "Inbox of mine", 0)
		do(t, http.MethodPatch, "/api/v2/user/settings/general", fmt.Sprintf(`{"default_project_id":%d}`, inbox.ID), owner, http.StatusOK, nil)
		do(t, http.MethodPut, groupPath(inbox.ID), "", owner, http.StatusConflict, nil)
	})

	t.Run("a group is no one's default project", func(t *testing.T) {
		do(t, http.MethodPatch, "/api/v2/user/settings/general", fmt.Sprintf(`{"default_project_id":%d}`, group.ID), owner, http.StatusConflict, nil)
		var settings struct {
			DefaultProjectID int64 `json:"default_project_id"`
		}
		do(t, http.MethodGet, "/api/v2/user/settings/general", "", owner, http.StatusOK, &settings)
		assert.NotEqual(t, group.ID, settings.DefaultProjectID)
	})
}
