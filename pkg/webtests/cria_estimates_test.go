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
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/duration"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/auth"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

// criaEstimatesOn has the server estimate tasks, with a stand-in model.
func criaEstimatesOn(t *testing.T) *aitest.Fake {
	t.Helper()
	f := aitest.Start(t)
	key := config.Key("cria.ai.estimates.enabled")
	key.Set(true)
	t.Cleanup(func() { key.Set(false) })
	return f
}

func criaSaveEstimates(t *testing.T, estimates ...*duration.Saved) {
	t.Helper()
	require.NoError(t, cria.InWriteSession(func(s *xorm.Session) error {
		_, err := s.Insert(&estimates)
		return err
	}))
}

func TestCriaTaskEstimatesList(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	// Task 34 is in a list user 1 can't read.
	criaSaveEstimates(t, &duration.Saved{TaskID: 1, Minutes: 45}, &duration.Saved{TaskID: 3, None: true}, &duration.Saved{TaskID: 4}, &duration.Saved{TaskID: 34, Minutes: 90})
	const path = "/api/v2/tasks/estimates?task_ids=3,1,999999,3,4,5,34"

	t.Run("nothing on a server that makes no estimates", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, path, "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `[]`, rec.Body.String())
	})

	t.Run("the estimates of readable tasks in the order asked, others left out", func(t *testing.T) {
		criaEstimatesOn(t)
		rec := humaRequest(t, e, http.MethodGet, path, "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `[{"task_id":3,"minutes":0,"no_length":true},{"task_id":1,"minutes":45,"no_length":false},{"task_id":4,"minutes":0,"no_length":false}]`, rec.Body.String())
	})

	t.Run("someone else gets nothing", func(t *testing.T) {
		criaEstimatesOn(t)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/estimates?task_ids=1", "", humaTokenFor(t, &testuser15), "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `[]`, rec.Body.String())
	})

	t.Run("needs a login and task_ids", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, path, "", "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodGet, "/api/v2/tasks/estimates", "", owner, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})
}

func TestCriaEstimateSettings(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	const path = "/api/v2/ai/estimates"

	rec := humaRequest(t, e, http.MethodGet, path, "", "", "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	share, err := auth.NewLinkShareJWTAuthtoken(&models.LinkSharing{ID: 1, Hash: "test", ProjectID: 1, Permission: models.PermissionRead, SharingType: models.SharingTypeWithoutPassword, SharedByID: 1})
	require.NoError(t, err)
	rec = humaRequest(t, e, http.MethodGet, path, "", share, "")
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

	// Wanted until said otherwise, also where the server makes none.
	rec = humaRequest(t, e, http.MethodGet, path, "", me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"enabled":false,"wanted":true}`, withoutSchema(t, rec.Body.Bytes()))

	criaEstimatesOn(t)
	// User 1 made task 1, user 6 made task 15.
	criaSaveEstimates(t, &duration.Saved{TaskID: 1, Minutes: 45}, &duration.Saved{TaskID: 15, Minutes: 30})

	rec = humaRequest(t, e, http.MethodPut, path, `{"wanted":false,"enabled":false}`, me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"enabled":true,"wanted":false}`, withoutSchema(t, rec.Body.Bytes()))
	rec = humaRequest(t, e, http.MethodGet, path, "", me, "")
	assert.JSONEq(t, `{"enabled":true,"wanted":false}`, withoutSchema(t, rec.Body.Bytes()))

	// Their own tasks' estimates are gone, other people's are there.
	rec = humaRequest(t, e, http.MethodGet, "/api/v2/tasks/estimates?task_ids=1,15", "", me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var got []struct {
		TaskID int64 `json:"task_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	for _, each := range got {
		assert.NotEqual(t, int64(1), each.TaskID)
	}
	// Someone else's setting is their own.
	rec = humaRequest(t, e, http.MethodGet, path, "", humaTokenFor(t, &testuser2), "")
	assert.JSONEq(t, `{"enabled":true,"wanted":true}`, withoutSchema(t, rec.Body.Bytes()))

	rec = humaRequest(t, e, http.MethodPut, path, `{"wanted":true}`, me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"enabled":true,"wanted":true}`, withoutSchema(t, rec.Body.Bytes()))
}

// Find a time looks for a time as long as the task is estimated to take.
func TestCriaAIScheduleFromEstimate(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	f := criaEstimatesOn(t)
	f.Set(func(f *aitest.Fake) {
		f.Answer = func(aitest.Asked) ai.Message {
			return aitest.JSON(t, map[string]any{"picks": []map[string]any{{"slot": 1, "why": ""}}})
		}
	})
	criaSaveEstimates(t, &duration.Saved{TaskID: 1, Minutes: 45}, &duration.Saved{TaskID: 3, None: true})

	for body, minutes := range map[string]int{
		`{"task_id":1}`:              45,
		`{"task_id":1,"minutes":90}`: 90,
		// No length: an hour, as for a task without an estimate.
		`{"task_id":3}`: 60,
		`{"task_id":4}`: 60,
	} {
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/ai/schedule", body, me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got struct {
			Minutes int `json:"minutes"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, minutes, got.Minutes, body)
	}
}
