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
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/speech"
	"code.vikunja.io/api/pkg/cria/speech/speechtest"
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
		assert.Contains(t, rec.Body.String(), `"enabled":false,"ready":false,"model":"","speech":false`)
	})
	t.Run("ready once the model server has the model", func(t *testing.T) {
		aitest.Start(t)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"enabled":true,"ready":true,"model":"`+aitest.Model+`","speech":false`)
	})
}

func clipBody(t *testing.T, field, kind string, audio []byte) (string, string) {
	t.Helper()
	buf := &bytes.Buffer{}
	w := multipart.NewWriter(buf)
	header := textproto.MIMEHeader{"Content-Disposition": {`form-data; name="` + field + `"; filename="blob"`}}
	if kind != "" {
		header.Set("Content-Type", kind)
	}
	part, err := w.CreatePart(header)
	require.NoError(t, err)
	_, err = part.Write(audio)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.String(), w.FormDataContentType()
}

func TestCriaAITranscribe(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	const path = "/api/v2/ai/transcribe"
	send := func(t *testing.T, token, field, kind string, audio []byte) *httptest.ResponseRecorder {
		body, contentType := clipBody(t, field, kind, audio)
		return humaRequest(t, e, http.MethodPost, path, body, token, contentType)
	}

	t.Run("needs a login, and a user", func(t *testing.T) {
		f := speechtest.Start(t)
		rec := send(t, "", "clip", "audio/webm", []byte("\x1A\x45\xDF\xA3audio"))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
		share, err := auth.NewLinkShareJWTAuthtoken(&models.LinkSharing{ID: 1, Hash: "test", ProjectID: 1, Permission: models.PermissionRead, SharingType: models.SharingTypeWithoutPassword, SharedByID: 1})
		require.NoError(t, err)
		rec = send(t, share, "clip", "audio/webm", []byte("\x1A\x45\xDF\xA3audio"))
		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.Empty(t, f.Got())
	})
	t.Run("says so while the server has no speech-to-text", func(t *testing.T) {
		rec := send(t, me, "clip", "audio/webm", []byte("\x1A\x45\xDF\xA3audio"))
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"code":90065`)
	})
	t.Run("the status says that it is set up, without a model too", func(t *testing.T) {
		speechtest.Start(t)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"enabled":false,"ready":false,"model":"","speech":true`)
	})
	t.Run("passes the clip on and returns what was said", func(t *testing.T) {
		f := speechtest.Start(t)
		f.Set(func(f *speechtest.Fake) {
			f.Hears = func(speechtest.Clip) string { return " Take the bins out every Tuesday. " }
		})
		// As a browser's recorder names what it made.
		rec := send(t, me, "clip", "audio/webm;codecs=opus", []byte("\x1A\x45\xDF\xA3some audio"))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"text":"Take the bins out every Tuesday."`)
		got := f.Got()
		require.Len(t, got, 1)
		assert.Equal(t, "audio/webm", got[0].Kind)
		assert.Equal(t, []byte("\x1A\x45\xDF\xA3some audio"), got[0].Audio)
		// The names of the lists the user sees, for the speech model to write them as they are written.
		assert.True(t, strings.HasPrefix(got[0].Prompt, "Lists: "), got[0].Prompt)
		assert.Contains(t, got[0].Prompt, "Test1")
		assert.NotContains(t, got[0].Prompt, "archived", "an archived list is none to speak of")
		assert.NotContains(t, got[0].Prompt, "testfilter", "and a saved filter is no list")
		assert.LessOrEqual(t, len(got[0].Prompt), 400)
	})
	t.Run("refuses what is no clip", func(t *testing.T) {
		f := speechtest.Start(t)
		for name, rec := range map[string]*httptest.ResponseRecorder{
			"another field": send(t, me, "file", "audio/webm", []byte("\x1A\x45\xDF\xA3audio")),
			"no audio":      send(t, me, "clip", "image/png", []byte("\x1A\x45\xDF\xA3audio")),
		} {
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, name+": "+rec.Body.String())
		}
		for name, rec := range map[string]*httptest.ResponseRecorder{
			"audio that isn't taken":  send(t, me, "clip", "audio/midi", []byte("\x1A\x45\xDF\xA3audio")),
			"empty":                   send(t, me, "clip", "audio/webm", nil),
			"no audio under its name": send(t, me, "clip", "audio/webm", []byte("<html>")),
		} {
			assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code, name+": "+rec.Body.String())
			assert.Contains(t, rec.Body.String(), `"code":90067`, name)
		}
		rec := send(t, me, "clip", "audio/webm", make([]byte, speech.MaxClip+100<<10))
		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String()[:min(200, rec.Body.Len())])
		assert.Empty(t, f.Got())
	})
	t.Run("says so when the speech server gives no answer", func(t *testing.T) {
		f := speechtest.Start(t)
		f.Set(func(f *speechtest.Fake) { f.Status = http.StatusInternalServerError })
		rec := send(t, me, "clip", "audio/webm", []byte("\x1A\x45\xDF\xA3audio"))
		assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"code":90066`)
	})
}

func TestCriaAIAsk(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	const path = "/api/v2/ai/ask"

	t.Run("needs a login, a user and a model", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, path, `{"question":"what is overdue?"}`, me, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"code":90060`)
		f := aitest.Start(t)
		rec = humaRequest(t, e, http.MethodPost, path, `{"question":"what is overdue?"}`, "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
		share, err := auth.NewLinkShareJWTAuthtoken(&models.LinkSharing{ID: 1, Hash: "test", ProjectID: 1, Permission: models.PermissionRead, SharingType: models.SharingTypeWithoutPassword, SharedByID: 1})
		require.NoError(t, err)
		rec = humaRequest(t, e, http.MethodPost, path, `{"question":"what is overdue?"}`, share, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.Zero(t, f.Questions())
	})

	t.Run("answers from what the user can see, with the tasks the answer is about", func(t *testing.T) {
		f := aitest.Start(t)
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(asked aitest.Asked) ai.Message {
				if len(asked.Messages) == 2 {
					// Task 34 is in a project of someone else's.
					return ai.Message{Role: "assistant", ToolCalls: []ai.ToolCall{
						{Function: ai.ToolFunction{Name: "search_tasks", Arguments: json.RawMessage(`{"overdue":true}`)}},
						{Function: ai.ToolFunction{Name: "get_task", Arguments: json.RawMessage(`{"id":34}`)}},
					}}
				}
				return aitest.Text("Three tasks are overdue.\nTASKS: #6 #34 #5")
			}
		})
		rec := humaRequest(t, e, http.MethodPost, path, `{"question":"what is overdue?","timezone":"Europe/Berlin"}`, me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got struct {
			Answer string `json:"answer"`
			Tasks  []struct {
				ID      int64  `json:"id"`
				Title   string `json:"title"`
				List    string `json:"list"`
				DueDate string `json:"due_date"`
			} `json:"tasks"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, "Three tasks are overdue.", got.Answer)
		require.Len(t, got.Tasks, 2)
		assert.Equal(t, int64(6), got.Tasks[0].ID)
		assert.Equal(t, "task #6 lower due date", got.Tasks[0].Title)
		assert.Equal(t, "Test1", got.Tasks[0].List)
		assert.Equal(t, "2018-11-30", got.Tasks[0].DueDate)
		assert.Equal(t, int64(5), got.Tasks[1].ID)
		// The model was given the question as data, and asked twice.
		assert.Equal(t, 2, f.Questions())
	})

	t.Run("nothing to answer, a place that is none, and a model that is down", func(t *testing.T) {
		f := aitest.Start(t)
		for _, body := range []string{`{}`, `{"question":""}`, `{"question":"   "}`, `{"question":"` + strings.Repeat("x", 501) + `"}`, `{"question":"x","timezone":"Mars/Olympus"}`} {
			rec := humaRequest(t, e, http.MethodPost, path, body, me, "")
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, body+": "+rec.Body.String())
		}
		assert.Zero(t, f.Questions())
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusServiceUnavailable })
		rec := humaRequest(t, e, http.MethodPost, path, `{"question":"x"}`, me, "")
		assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"code":90061`)
		// A model server that fails, asked again too, is no more there than one that says so.
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusInternalServerError })
		rec = humaRequest(t, e, http.MethodPost, path, `{"question":"x"}`, me, "")
		assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"code":90061`)
		// A model that is there and says nothing, asked again too, made nothing of the question.
		f.Set(func(f *aitest.Fake) {
			f.Status = 0
			f.Answer = func(aitest.Asked) ai.Message { return aitest.Text("") }
		})
		rec = humaRequest(t, e, http.MethodPost, path, `{"question":"x"}`, me, "")
		assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"code":90071`)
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
		says(`{"title":"Take the bins out","more_titles":["Sweep the yard"],"notes":"","list":"Test1","due_date":"2031-03-04","due_time":"20:00","repeat":"FREQ=WEEKLY;BYDAY=TU",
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
			Title     string   `json:"title"`
			More      []string `json:"more_titles"`
			ListID    int64    `json:"list_id"`
			DueDate   string   `json:"due_date"`
			DueTime   string   `json:"due_time"`
			Timezone  string   `json:"timezone"`
			Repeat    string   `json:"repeat"`
			Reminders []int64  `json:"reminders"`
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
		assert.Equal(t, []string{"Sweep the yard"}, got.More)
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

func TestCriaAISchedule(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	const path = "/api/v2/ai/schedule"

	t.Run("needs a login, a user and a model", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, path, `{"task_id":1}`, me, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"code":90060`)
		f := aitest.Start(t)
		rec = humaRequest(t, e, http.MethodPost, path, `{"task_id":1}`, "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
		share, err := auth.NewLinkShareJWTAuthtoken(&models.LinkSharing{ID: 1, Hash: "test", ProjectID: 1, Permission: models.PermissionRead, SharingType: models.SharingTypeWithoutPassword, SharedByID: 1})
		require.NoError(t, err)
		rec = humaRequest(t, e, http.MethodPost, path, `{"task_id":1}`, share, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.Zero(t, f.Questions())
	})

	t.Run("returns the times the model picked of the free ones, and changes nothing", func(t *testing.T) {
		f := aitest.Start(t)
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return aitest.JSON(t, map[string]any{"picks": []map[string]any{{"slot": 2, "why": "Before the weekend."}, {"slot": 1, "why": ""}}})
			}
		})
		rec := humaRequest(t, e, http.MethodPost, path, `{"task_id":1,"minutes":90,"timezone":"Europe/Berlin"}`, me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got struct {
			Slots []struct {
				Start  time.Time `json:"start"`
				End    time.Time `json:"end"`
				Reason string    `json:"reason"`
			} `json:"slots"`
			Timezone string   `json:"timezone"`
			Minutes  int      `json:"minutes"`
			Missing  []string `json:"calendars_missing"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		require.Len(t, got.Slots, 2)
		assert.Equal(t, "Before the weekend.", got.Slots[0].Reason)
		assert.Empty(t, got.Slots[1].Reason)
		assert.True(t, got.Slots[1].Start.Before(got.Slots[0].Start), "the model's order, not the clock's")
		for _, slot := range got.Slots {
			assert.Equal(t, 90*time.Minute, slot.End.Sub(slot.Start))
			assert.True(t, slot.Start.After(time.Now()))
		}
		assert.Equal(t, "Europe/Berlin", got.Timezone)
		assert.Equal(t, 90, got.Minutes)
		assert.NotNil(t, got.Missing)
		assert.Equal(t, 1, f.Questions())

		// The task is as it was.
		rec = humaRequest(t, e, http.MethodGet, "/api/v2/tasks/1", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"due_date":"0001-01-01T00:00:00Z"`)
	})

	t.Run("only for a task the user may change, and for a length there is", func(t *testing.T) {
		f := aitest.Start(t)
		for body, status := range map[string]int{
			`{"task_id":34}`:              http.StatusForbidden,
			`{"task_id":99999}`:           http.StatusNotFound,
			`{}`:                          http.StatusUnprocessableEntity,
			`{"task_id":1,"minutes":5}`:   http.StatusUnprocessableEntity,
			`{"task_id":1,"minutes":481}`: http.StatusUnprocessableEntity,
			`{"task_id":1,"timezone":"Mars/Olympus"}`: http.StatusUnprocessableEntity,
		} {
			rec := humaRequest(t, e, http.MethodPost, path, body, me, "")
			assert.Equal(t, status, rec.Code, body+": "+rec.Body.String())
		}
		assert.Zero(t, f.Questions())

		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		rec := humaRequest(t, e, http.MethodPost, path, `{"task_id":1}`, me, "")
		assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"code":90061`)
	})
}

func TestCriaAIHours(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	const path = "/api/v2/ai/schedule/hours"

	rec := humaRequest(t, e, http.MethodGet, path, "", "", "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	share, err := auth.NewLinkShareJWTAuthtoken(&models.LinkSharing{ID: 1, Hash: "test", ProjectID: 1, Permission: models.PermissionRead, SharingType: models.SharingTypeWithoutPassword, SharedByID: 1})
	require.NoError(t, err)
	rec = humaRequest(t, e, http.MethodGet, path, "", share, "")
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

	// Without a language model too: they are a person's own to say.
	rec = humaRequest(t, e, http.MethodGet, path, "", me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"sleep_from":1320,"sleep_to":420,"work_from":540,"work_to":1020,"work_days":[],"timezone":"","shared_with":[]}`, withoutSchema(t, rec.Body.Bytes()))

	saved := `{"sleep_from":1380,"sleep_to":390,"work_from":480,"work_to":990,"work_days":[5,1,2],"timezone":"Europe/Berlin","shared_with":["user2","nobody-of-that-name"]}`
	rec = humaRequest(t, e, http.MethodPut, path, saved, me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	// A name nobody has is kept like any: the answer doesn't say which are someone's.
	want := `{"sleep_from":1380,"sleep_to":390,"work_from":480,"work_to":990,"work_days":[1,2,5],"timezone":"Europe/Berlin","shared_with":["nobody-of-that-name","user2"]}`
	assert.JSONEq(t, want, withoutSchema(t, rec.Body.Bytes()))
	rec = humaRequest(t, e, http.MethodGet, path, "", me, "")
	assert.JSONEq(t, want, withoutSchema(t, rec.Body.Bytes()))

	// Someone else's are their own.
	rec = humaRequest(t, e, http.MethodGet, path, "", humaTokenFor(t, &testuser2), "")
	assert.Contains(t, rec.Body.String(), `"sleep_from":1320`)

	for body, code := range map[string]string{
		`{"sleep_from":1380,"sleep_to":390,"work_from":480,"work_to":990,"work_days":[1,1],"timezone":"","shared_with":[]}`:          `"code":90075`,
		`{"sleep_from":1380,"sleep_to":390,"work_from":480,"work_to":990,"work_days":[],"timezone":"Mars/Olympus","shared_with":[]}`: `"code":90003`,
		`{"sleep_from":1440,"sleep_to":390,"work_from":480,"work_to":990,"work_days":[],"timezone":"","shared_with":[]}`:             `sleep_from`,
	} {
		rec = humaRequest(t, e, http.MethodPut, path, body, me, "")
		assert.GreaterOrEqual(t, rec.Code, 400, body)
		assert.Less(t, rec.Code, 500, body)
		assert.Contains(t, rec.Body.String(), code, body)
	}
	rec = humaRequest(t, e, http.MethodGet, path, "", me, "")
	assert.JSONEq(t, want, withoutSchema(t, rec.Body.Bytes()), "what was refused changed nothing")
}

// withoutSchema is a response's JSON without the link to its schema.
func withoutSchema(t *testing.T, body []byte) string {
	t.Helper()
	var got map[string]any
	require.NoError(t, json.Unmarshal(body, &got), string(body))
	delete(got, "$schema")
	out, err := json.Marshal(got)
	require.NoError(t, err)
	return string(out)
}
