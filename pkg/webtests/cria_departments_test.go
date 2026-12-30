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

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/departments"
	"code.vikunja.io/api/pkg/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type criaDepartmentJSON struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Title     string `json:"title"`
	Position  int64  `json:"position"`
}

// User 1 owns project 1 (tasks 1 to 3 are in it) and can only read project
// 9; user 2 has nothing to do with project 1.
func TestCriaDepartments(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	stranger := humaTokenFor(t, &testuser2)
	const base = "/api/v2/projects/1/departments"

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
	create := func(t *testing.T, title string) (d criaDepartmentJSON) {
		t.Helper()
		do(t, http.MethodPost, base, fmt.Sprintf(`{"title":%q}`, title), owner, http.StatusCreated, &d)
		return d
	}
	list := func(t *testing.T) (titles []string) {
		t.Helper()
		var got []criaDepartmentJSON
		do(t, http.MethodGet, base, "", owner, http.StatusOK, &got)
		for _, d := range got {
			titles = append(titles, d.Title)
		}
		return titles
	}

	var none []criaDepartmentJSON
	do(t, http.MethodGet, base, "", owner, http.StatusOK, &none)
	assert.Empty(t, none)

	produce := create(t, "Produce")
	dairy := create(t, " Dairy ")
	bakery := create(t, "Bakery")
	assert.Equal(t, "Dairy", dairy.Title)
	assert.Equal(t, int64(1), dairy.ProjectID)
	assert.Equal(t, []string{"Produce", "Dairy", "Bakery"}, list(t))

	t.Run("create", func(t *testing.T) {
		do(t, http.MethodPost, base, `{"title":"DAIRY"}`, owner, http.StatusConflict, nil)
		do(t, http.MethodPost, base, `{"title":"   "}`, owner, http.StatusUnprocessableEntity, nil)
		do(t, http.MethodPost, base, `{}`, owner, http.StatusUnprocessableEntity, nil)
		// What the server sets is not the client's to send.
		var d criaDepartmentJSON
		do(t, http.MethodPost, base, `{"title":"Frozen","id":77,"project_id":2,"position":0}`, owner, http.StatusCreated, &d)
		assert.NotEqual(t, int64(77), d.ID)
		assert.Equal(t, int64(1), d.ProjectID)
		assert.Equal(t, int64(3), d.Position)
		do(t, http.MethodDelete, fmt.Sprintf("%s/%d", base, d.ID), "", owner, http.StatusNoContent, nil)
	})

	t.Run("rename", func(t *testing.T) {
		path := fmt.Sprintf("%s/%d", base, bakery.ID)
		var d criaDepartmentJSON
		do(t, http.MethodPut, path, `{"title":"Bread"}`, owner, http.StatusOK, &d)
		assert.Equal(t, "Bread", d.Title)
		assert.Equal(t, int64(2), d.Position)
		do(t, http.MethodPut, path, `{"title":"Bakery","position":0}`, owner, http.StatusOK, &d)
		assert.Equal(t, int64(2), d.Position, "the order endpoint's to change")
		do(t, http.MethodPut, path, `{"title":"Dairy"}`, owner, http.StatusConflict, nil)
		do(t, http.MethodPut, base+"/9999", `{"title":"x"}`, owner, http.StatusNotFound, nil)
		// Not through another project.
		do(t, http.MethodPut, fmt.Sprintf("/api/v2/projects/10/departments/%d", bakery.ID), `{"title":"x"}`, owner, http.StatusNotFound, nil)
	})

	t.Run("order", func(t *testing.T) {
		var got []criaDepartmentJSON
		do(t, http.MethodPut, base+"/order", fmt.Sprintf(`{"department_ids":[%d,%d]}`, bakery.ID, produce.ID), owner, http.StatusOK, &got)
		require.Len(t, got, 3)
		assert.Equal(t, bakery.ID, got[0].ID)
		assert.Equal(t, []string{"Bakery", "Produce", "Dairy"}, list(t))
		do(t, http.MethodPut, base+"/order", fmt.Sprintf(`{"department_ids":[%d,%d]}`, bakery.ID, bakery.ID), owner, http.StatusUnprocessableEntity, nil)
		do(t, http.MethodPut, base+"/order", `{"department_ids":[9999]}`, owner, http.StatusUnprocessableEntity, nil)
		do(t, http.MethodPut, base+"/order", `{}`, owner, http.StatusUnprocessableEntity, nil)
	})

	type taskDepartment struct {
		TaskID       int64 `json:"task_id"`
		DepartmentID int64 `json:"department_id"`
	}
	type suggestion struct {
		Item       string              `json:"item"`
		Department *criaDepartmentJSON `json:"department"`
	}

	t.Run("a task's department and the memory", func(t *testing.T) {
		const path = "/api/v2/tasks/1/department"
		var got taskDepartment
		do(t, http.MethodGet, path, "", owner, http.StatusOK, &got)
		assert.Equal(t, taskDepartment{TaskID: 1}, got)

		var s suggestion
		do(t, http.MethodGet, base+"/suggest?title=Task%20%231", "", owner, http.StatusOK, &s)
		assert.Equal(t, "task 1", s.Item)
		assert.Nil(t, s.Department)
		rec := humaRequest(t, e, http.MethodGet, base+"/suggest?title=nothing", "", owner, "")
		assert.NotContains(t, rec.Body.String(), "department", "left out, not null")

		do(t, http.MethodPut, path, fmt.Sprintf(`{"department_id":%d}`, dairy.ID), owner, http.StatusOK, &got)
		assert.Equal(t, taskDepartment{TaskID: 1, DepartmentID: dairy.ID}, got)
		do(t, http.MethodGet, path, "", owner, http.StatusOK, &got)
		assert.Equal(t, dairy.ID, got.DepartmentID)

		do(t, http.MethodGet, base+"/suggest?title=%20TASKS%20%231.", "", owner, http.StatusOK, &s)
		require.NotNil(t, s.Department)
		assert.Equal(t, "Dairy", s.Department.Title)
		do(t, http.MethodGet, base+"/suggest", "", owner, http.StatusUnprocessableEntity, nil)

		do(t, http.MethodPut, path, `{"department_id":9999}`, owner, http.StatusNotFound, nil)
		do(t, http.MethodPut, path, `{}`, owner, http.StatusNotFound, nil)
		do(t, http.MethodPut, "/api/v2/tasks/999999/department", fmt.Sprintf(`{"department_id":%d}`, dairy.ID), owner, http.StatusNotFound, nil)

		// Task 2 is done.
		do(t, http.MethodPut, "/api/v2/tasks/2/department", fmt.Sprintf(`{"department_id":%d}`, produce.ID), owner, http.StatusOK, nil)
		var page struct {
			Items []taskDepartment `json:"items"`
			Total int64            `json:"total"`
		}
		do(t, http.MethodGet, base+"/tasks", "", owner, http.StatusOK, &page)
		assert.Equal(t, []taskDepartment{{TaskID: 1, DepartmentID: dairy.ID}}, page.Items)
		assert.Equal(t, int64(1), page.Total)
		do(t, http.MethodGet, base+"/tasks?done=true&per_page=1&page=2", "", owner, http.StatusOK, &page)
		assert.Equal(t, []taskDepartment{{TaskID: 2, DepartmentID: produce.ID}}, page.Items)
		assert.Equal(t, int64(2), page.Total)

		do(t, http.MethodDelete, path, "", owner, http.StatusNoContent, nil)
		do(t, http.MethodGet, path, "", owner, http.StatusOK, &got)
		assert.Zero(t, got.DepartmentID)
		do(t, http.MethodPut, path, fmt.Sprintf(`{"department_id":%d}`, dairy.ID), owner, http.StatusOK, nil)
	})

	t.Run("the model is asked for a name the project remembers nothing for", func(t *testing.T) {
		f := aitest.Start(t)
		departments.ForgetGuesses()
		t.Cleanup(departments.ForgetGuesses)
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, map[string]string{"department": "Dairy"}) }
		})
		rec := humaRequest(t, e, http.MethodGet, base+"/suggest?title=oat%20milk", "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"title":"Dairy"`)
		assert.Contains(t, rec.Body.String(), `"source":"model"`)
		assert.Equal(t, 1, f.Questions())

		// What the project remembers needs no model.
		rec = humaRequest(t, e, http.MethodGet, base+"/suggest?title=task%20%231", "", owner, "")
		assert.Contains(t, rec.Body.String(), `"source":"remembered"`)
		assert.Equal(t, 1, f.Questions())

		// The answer is kept for a while: the same name costs the model nothing more.
		rec = humaRequest(t, e, http.MethodGet, base+"/suggest?title=Oat%20Milk", "", owner, "")
		assert.Contains(t, rec.Body.String(), `"source":"model"`)
		assert.Equal(t, 1, f.Questions())

		// Someone who can only read the project can't put a task there: the model isn't asked for them.
		// Project 9 is one of those, here with a department of its own.
		s := db.NewSession()
		_, err := departments.Create(s, 9, "Dairy")
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		rec = humaRequest(t, e, http.MethodGet, "/api/v2/projects/9/departments/suggest?title=yogurt", "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "source")
		assert.Equal(t, 1, f.Questions())

		// An archived project takes no tasks: no suggestion, and no error, as without a model.
		// Project 22 is one of user 1's, here with a department of its own.
		s = db.NewSession()
		_, err = departments.Create(s, 22, "Dairy")
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		rec = humaRequest(t, e, http.MethodGet, "/api/v2/projects/22/departments/suggest?title=yogurt", "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "source")
		assert.Equal(t, 1, f.Questions())

		// A model that doesn't answer leaves the suggestion out, and is no error.
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		rec = humaRequest(t, e, http.MethodGet, base+"/suggest?title=rye%20bread", "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "department")
		assert.NotContains(t, rec.Body.String(), "source")
	})

	t.Run("deleting a department", func(t *testing.T) {
		do(t, http.MethodDelete, fmt.Sprintf("%s/%d", base, dairy.ID), "", owner, http.StatusNoContent, nil)
		do(t, http.MethodDelete, fmt.Sprintf("%s/%d", base, dairy.ID), "", owner, http.StatusNotFound, nil)
		assert.Equal(t, []string{"Bakery", "Produce"}, list(t))
		var got taskDepartment
		do(t, http.MethodGet, "/api/v2/tasks/1/department", "", owner, http.StatusOK, &got)
		assert.Zero(t, got.DepartmentID)
		var s suggestion
		do(t, http.MethodGet, base+"/suggest?title=task%20%231", "", owner, http.StatusOK, &s)
		assert.Nil(t, s.Department)
	})

	t.Run("someone without access to the project", func(t *testing.T) {
		one := fmt.Sprintf("%s/%d", base, produce.ID)
		for _, request := range [][3]string{
			{http.MethodGet, base, ""},
			{http.MethodPost, base, `{"title":"Mine"}`},
			{http.MethodPut, one, `{"title":"Mine"}`},
			{http.MethodDelete, one, ""},
			{http.MethodPut, base + "/order", fmt.Sprintf(`{"department_ids":[%d]}`, produce.ID)},
			{http.MethodGet, base + "/suggest?title=milk", ""},
			{http.MethodGet, base + "/tasks", ""},
			{http.MethodGet, "/api/v2/tasks/1/department", ""},
			{http.MethodPut, "/api/v2/tasks/1/department", fmt.Sprintf(`{"department_id":%d}`, produce.ID)},
			{http.MethodDelete, "/api/v2/tasks/1/department", ""},
		} {
			do(t, request[0], request[1], request[2], stranger, http.StatusForbidden, nil)
			do(t, request[0], request[1], request[2], "", http.StatusUnauthorized, nil)
		}
		assert.Equal(t, []string{"Bakery", "Produce"}, list(t))
	})

	t.Run("which projects are stores", func(t *testing.T) {
		// Project 1 has departments by now; project 3 is the owner's too and has none.
		// Only who can read a project is told.
		var got struct {
			ProjectIDs []int64 `json:"project_ids"`
		}
		do(t, http.MethodGet, "/api/v2/stores", "", owner, http.StatusOK, &got)
		assert.Contains(t, got.ProjectIDs, int64(1))
		assert.NotContains(t, got.ProjectIDs, int64(3))
		got.ProjectIDs = nil
		do(t, http.MethodGet, "/api/v2/stores", "", stranger, http.StatusOK, &got)
		assert.NotNil(t, got.ProjectIDs)
		assert.NotContains(t, got.ProjectIDs, int64(1))
		do(t, http.MethodGet, "/api/v2/stores", "", "", http.StatusUnauthorized, nil)
	})

	t.Run("someone who can only read the project", func(t *testing.T) {
		const theirs = "/api/v2/projects/9/departments"
		do(t, http.MethodGet, theirs, "", owner, http.StatusOK, nil)
		do(t, http.MethodGet, theirs+"/suggest?title=milk", "", owner, http.StatusOK, nil)
		do(t, http.MethodGet, theirs+"/tasks", "", owner, http.StatusOK, nil)
		do(t, http.MethodPost, theirs, `{"title":"Mine"}`, owner, http.StatusForbidden, nil)
		do(t, http.MethodPut, theirs+"/order", `{"department_ids":[]}`, owner, http.StatusForbidden, nil)
	})

	t.Run("a project that doesn't exist", func(t *testing.T) {
		do(t, http.MethodGet, "/api/v2/projects/999999/departments", "", owner, http.StatusNotFound, nil)
		do(t, http.MethodPost, "/api/v2/projects/999999/departments", `{"title":"x"}`, owner, http.StatusNotFound, nil)
	})
}
