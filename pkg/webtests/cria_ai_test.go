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
	"net/http/httptest"
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/auth"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCriaAIStatus(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)

	t.Run("needs a login", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	})
	t.Run("is for users: a link share isn't told how the server is set up", func(t *testing.T) {
		aitest.Start(t)
		share, err := auth.NewLinkShareJWTAuthtoken(&models.LinkSharing{ID: 1, Hash: "test", ProjectID: 1, Permission: models.PermissionRead, SharingType: models.SharingTypeWithoutPassword, SharedByID: 1})
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", share, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), aitest.Model)
	})
	t.Run("off while the server has no model set up", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"enabled":false,"ready":false,"model":""`)
	})
	t.Run("ready once the model server has the model", func(t *testing.T) {
		aitest.Start(t)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"enabled":true,"ready":true,"model":"`+aitest.Model+`"`)
	})
}

func TestCriaAIParseTask(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	const path = "/api/v2/ai/parse-task"

	t.Run("needs a login, and a language model", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, path, `{"text":"buy milk"}`, "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodPost, path, `{"text":"buy milk"}`, me, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "90060")
	})

	f := aitest.Start(t)
	says := func(fields string) {
		f.Set(func(f *aitest.Fake) { f.Answer = func(aitest.Asked) ai.Message { return aitest.Text(fields) } })
	}
	last := func() (asked aitest.Asked) {
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		return asked
	}

	t.Run("is for users", func(t *testing.T) {
		share, err := auth.NewLinkShareJWTAuthtoken(&models.LinkSharing{ID: 1, Hash: "test", ProjectID: 1, Permission: models.PermissionWrite, SharingType: models.SharingTypeWithoutPassword, SharedByID: 1})
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, path, `{"text":"buy milk"}`, share, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.Zero(t, f.Questions())
	})

	t.Run("a sentence comes back as a task to look at, of what the user has, and nothing is saved", func(t *testing.T) {
		says(`{"title":"Take the bins out","notes":"","list":"Test1","due_date":"2031-03-04","due_time":"20:00","repeat":"FREQ=WEEKLY;BYDAY=TU",
			"reminders_minutes_before":[60],"assignees":["user1","user2"],"priority":"p2","labels":["Label #1","Label #3"]}`)
		count := func() int64 {
			s := db.NewSession()
			defer s.Close()
			tasks, err := s.Count(&models.Task{})
			require.NoError(t, err)
			return tasks
		}
		tasks := count()

		rec := humaRequest(t, e, http.MethodPost, path, `{"text":"take the bins out every tuesday at 8 in test1, important","list_id":13,"timezone":"Europe/Berlin"}`, me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got struct {
			Title     string  `json:"title"`
			ListID    int64   `json:"list_id"`
			DueDate   string  `json:"due_date"`
			DueTime   string  `json:"due_time"`
			Timezone  string  `json:"timezone"`
			Repeat    string  `json:"repeat"`
			Reminders []int64 `json:"reminders"`
			Assignees []struct {
				ID       int64  `json:"id"`
				Username string `json:"username"`
			} `json:"assignees"`
			Priority int64 `json:"priority"`
			Labels   []struct {
				ID    int64  `json:"id"`
				Title string `json:"title"`
			} `json:"labels"`
			LeftOut []string `json:"left_out"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, "Take the bins out", got.Title)
		assert.Equal(t, int64(1), got.ListID)
		assert.Equal(t, "2031-03-04", got.DueDate)
		assert.Equal(t, "20:00", got.DueTime)
		assert.Equal(t, "Europe/Berlin", got.Timezone)
		assert.Equal(t, "FREQ=WEEKLY;BYDAY=TU", got.Repeat)
		assert.Equal(t, []int64{3600}, got.Reminders)
		// User 2 is not someone the tasks of list 1 can be given to; label 3 is not one user 1 has.
		require.Len(t, got.Assignees, 1)
		assert.Equal(t, int64(1), got.Assignees[0].ID)
		assert.Equal(t, int64(3), got.Priority)
		require.Len(t, got.Labels, 1)
		assert.Equal(t, int64(1), got.Labels[0].ID)
		assert.Equal(t, []string{"assignees", "labels"}, got.LeftOut)

		// The model was given what user 1 has, and nothing of anyone else's.
		given := last().Messages[1].Content
		assert.Contains(t, given, `"Test1"`)
		assert.NotContains(t, given, `"Test2"`)
		assert.NotContains(t, given, `"Test9"`)
		assert.Contains(t, given, `"speaker":"user1"`)

		assert.Equal(t, tasks, count())
	})

	t.Run("the time zone is the user's own unless the request names one", func(t *testing.T) {
		says(`{"title":"X","notes":"","list":"","due_date":"","due_time":"","repeat":"","reminders_minutes_before":[],"assignees":[],"priority":"","labels":[]}`)
		rec := humaRequest(t, e, http.MethodPost, path, `{"text":"x"}`, me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"timezone":"`+config.GetTimeZone().String()+`"`)
		assert.Contains(t, rec.Body.String(), `"left_out":[]`)

		for _, zone := range []string{"Mars/Olympus", "Local", "../etc/passwd"} {
			before := f.Questions()
			rec = humaRequest(t, e, http.MethodPost, path, `{"text":"x","timezone":"`+zone+`"}`, me, "")
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, zone+": "+rec.Body.String())
			assert.Equal(t, before, f.Questions())
		}
	})

	t.Run("nothing to read, too much, and a model that is down", func(t *testing.T) {
		before := f.Questions()
		for _, body := range []string{`{}`, `{"text":""}`, `{"text":"   "}`, `{"text":"` + strings.Repeat("x", 1001) + `"}`} {
			rec := humaRequest(t, e, http.MethodPost, path, body, me, "")
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, body+": "+rec.Body.String())
		}
		// The schema refuses the others; one of only spaces is the sentence's own to refuse.
		assert.Contains(t, humaRequest(t, e, http.MethodPost, path, `{"text":"   "}`, me, "").Body.String(), "90062")
		assert.Equal(t, before, f.Questions())
		var rec *httptest.ResponseRecorder

		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		rec = humaRequest(t, e, http.MethodPost, path, `{"text":"buy milk"}`, me, "")
		assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "90061")
	})
}
