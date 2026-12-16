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
	"time"

	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type criaScheduleJSON struct {
	TaskID     int64  `json:"task_id"`
	HasTime    bool   `json:"has_time"`
	Rule       string `json:"rrule"`
	Stalled    *bool  `json:"rule_stalled"`
	RepeatFrom string `json:"repeat_from"`
	Timezone   string `json:"timezone"`
}

func criaSchedule(t *testing.T, e *echo.Echo, method, path, body, token string) (int, criaScheduleJSON) {
	t.Helper()
	contentType := ""
	if method == http.MethodPatch {
		contentType = "application/merge-patch+json"
	}
	rec := humaRequest(t, e, method, path, body, token, contentType)
	var sch criaScheduleJSON
	if rec.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sch), rec.Body.String())
	}
	return rec.Code, sch
}

// Fixture loads reset upstream's tables only, and a schedule left on a task
// would change how upstream's own tests see it.
func criaCleanSchedules(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		s := db.NewSession()
		defer s.Close()
		_, err := s.Where("1 = 1").Delete(&schedule.Schedule{})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
	})
}

// Task 28 belongs to user1 and repeats every hour by upstream's repeat_after.
func TestCriaTaskSchedule(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	criaCleanSchedules(t)
	owner := humaTokenFor(t, &testuser1)
	stranger := humaTokenFor(t, &testuser2)
	const path = "/api/v2/tasks/28/schedule"

	t.Run("a task without a schedule is all-day with no rule", func(t *testing.T) {
		code, sch := criaSchedule(t, e, http.MethodGet, path, "", owner)
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, int64(28), sch.TaskID)
		assert.False(t, sch.HasTime)
		assert.Empty(t, sch.Rule)
		assert.Equal(t, "due", sch.RepeatFrom)
	})

	t.Run("set, patch and remove", func(t *testing.T) {
		code, sch := criaSchedule(t, e, http.MethodPut, path, `{"has_time":true,"rrule":"RRULE:FREQ=WEEKLY;BYDAY=MO,TH","timezone":"America/New_York"}`, owner)
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, "FREQ=WEEKLY;BYDAY=MO,TH", sch.Rule)
		assert.Equal(t, "America/New_York", sch.Timezone)

		rec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/28", "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"repeat_after":0`, "the rule clears upstream's repeat")

		code, sch = criaSchedule(t, e, http.MethodPatch, path, `{"repeat_from":"completion"}`, owner)
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, "completion", sch.RepeatFrom)
		assert.Equal(t, "FREQ=WEEKLY;BYDAY=MO,TH", sch.Rule, "PATCH keeps the rest")
		assert.True(t, sch.HasTime)

		rec = humaRequest(t, e, http.MethodDelete, path, "", owner, "")
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
		code, sch = criaSchedule(t, e, http.MethodGet, path, "", owner)
		require.Equal(t, http.StatusOK, code)
		assert.Empty(t, sch.Rule)
	})

	t.Run("an invalid rule is refused", func(t *testing.T) {
		code, _ := criaSchedule(t, e, http.MethodPut, path, `{"rrule":"FREQ=HOURLY"}`, owner)
		assert.Equal(t, http.StatusUnprocessableEntity, code)
		code, _ = criaSchedule(t, e, http.MethodPut, path, `{"repeat_from":"whenever"}`, owner)
		assert.Equal(t, http.StatusUnprocessableEntity, code)
	})

	t.Run("someone without access to the task", func(t *testing.T) {
		code, _ := criaSchedule(t, e, http.MethodGet, path, "", stranger)
		assert.Equal(t, http.StatusForbidden, code)
		code, _ = criaSchedule(t, e, http.MethodPut, path, `{"has_time":true}`, stranger)
		assert.Equal(t, http.StatusForbidden, code)
		rec := humaRequest(t, e, http.MethodDelete, path, "", stranger, "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("a task that doesn't exist", func(t *testing.T) {
		code, _ := criaSchedule(t, e, http.MethodGet, "/api/v2/tasks/999999/schedule", "", owner)
		assert.Equal(t, http.StatusNotFound, code)
	})

	t.Run("needs authentication", func(t *testing.T) {
		code, _ := criaSchedule(t, e, http.MethodGet, path, "", "")
		assert.Equal(t, http.StatusUnauthorized, code)
	})
}

// Task 28 is due in December. Once its due date moves to January, "every 12th
// month, in December" has nothing left to produce, and reads say so.
func TestCriaTaskScheduleReportsAStalledRule(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	criaCleanSchedules(t)
	owner := humaTokenFor(t, &testuser1)
	const path = "/api/v2/tasks/28/schedule"

	code, sch := criaSchedule(t, e, http.MethodPut, path, `{"rrule":"FREQ=MONTHLY;INTERVAL=12;BYMONTH=12","timezone":"UTC","rule_stalled":true}`, owner)
	require.Equal(t, http.StatusOK, code)
	require.NotNil(t, sch.Stalled)
	assert.False(t, *sch.Stalled, "worked out by the server, whatever the client sent")

	s := db.NewSession()
	defer s.Close()
	_, err = s.Exec("UPDATE tasks SET due_date = ? WHERE id = 28", time.Date(2019, time.January, 2, 22, 25, 24, 0, time.UTC))
	require.NoError(t, err)
	require.NoError(t, s.Commit())

	code, sch = criaSchedule(t, e, http.MethodGet, path, "", owner)
	require.Equal(t, http.StatusOK, code)
	require.NotNil(t, sch.Stalled)
	assert.True(t, *sch.Stalled)

	rec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/schedules?task_ids=1,28", "", owner, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var got []criaScheduleJSON
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Len(t, got, 2)
	require.NotNil(t, got[0].Stalled)
	assert.False(t, *got[0].Stalled, "no rule")
	require.NotNil(t, got[1].Stalled)
	assert.True(t, *got[1].Stalled)
}

func TestCriaTaskSchedulesList(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	criaCleanSchedules(t)
	owner := humaTokenFor(t, &testuser1)

	code, _ := criaSchedule(t, e, http.MethodPut, "/api/v2/tasks/28/schedule", `{"has_time":true,"timezone":"UTC"}`, owner)
	require.Equal(t, http.StatusOK, code)

	t.Run("readable tasks in the order asked, others left out", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/schedules?task_ids=28,1,999999,28", "", owner, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got []criaScheduleJSON
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		require.Len(t, got, 2)
		assert.Equal(t, int64(28), got[0].TaskID)
		assert.True(t, got[0].HasTime)
		assert.Equal(t, int64(1), got[1].TaskID)
		assert.False(t, got[1].HasTime)
	})

	t.Run("someone else gets nothing", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/schedules?task_ids=28", "", humaTokenFor(t, &testuser2), "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `[]`, rec.Body.String())
	})

	t.Run("task_ids is required", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/schedules", "", owner, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})
}

// Marking the task done through the API moves it to the rule's next occurrence.
func TestCriaTaskScheduleRepeatsOnDone(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	criaCleanSchedules(t)
	owner := humaTokenFor(t, &testuser1)

	code, _ := criaSchedule(t, e, http.MethodPut, "/api/v2/tasks/28/schedule", `{"has_time":true,"rrule":"FREQ=DAILY","timezone":"UTC"}`, owner)
	require.Equal(t, http.StatusOK, code)

	rec := humaRequest(t, e, http.MethodPatch, "/api/v2/tasks/28", `{"done":true}`, owner, "application/merge-patch+json")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var task struct {
		Done        bool      `json:"done"`
		DueDate     time.Time `json:"due_date"`
		RepeatAfter int64     `json:"repeat_after"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
	assert.False(t, task.Done)
	assert.True(t, task.DueDate.After(time.Now()), "due %s is not in the future", task.DueDate)
	assert.Equal(t, "22:25:24", task.DueDate.UTC().Format("15:04:05"))
	assert.Zero(t, task.RepeatAfter)
}
