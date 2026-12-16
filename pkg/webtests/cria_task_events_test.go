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
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/cria/google/googletest"
	"code.vikunja.io/api/pkg/cria/taskevents"
	"code.vikunja.io/api/pkg/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCriaTaskCalendarEvent(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	stranger := humaTokenFor(t, &testuser2)
	// Task 5 (fixtures) is testuser1's, in their project 1, with a due date.
	const path = "/api/v2/tasks/5/calendar-event"

	state := func(t *testing.T, token string) (got taskevents.Status) {
		t.Helper()
		rec := humaRequest(t, e, http.MethodGet, path, "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		return got
	}

	rec := humaRequest(t, e, http.MethodGet, path, "", "", "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	rec = humaRequest(t, e, http.MethodGet, path, "", stranger, "")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, taskevents.StateNone, state(t, me).State, "the server has no OAuth client")

	f := googletest.Start(t)
	assert.Equal(t, taskevents.StateNone, state(t, me).State, "an all-day task")
	require.Equal(t, google.OutcomeLinked, f.Link(t, testuser1.ID))
	// Linked a while ago: times are stored to the second, and what follows
	// is a change after the link.
	s := db.NewSession()
	_, err = s.Where("user_id = ?", testuser1.ID).Cols("created").NoAutoTime().Update(&google.Account{Created: time.Now().Add(-time.Minute)})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()

	rec = humaRequest(t, e, http.MethodPut, "/api/v2/tasks/5/schedule", `{"has_time":true}`, me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := state(t, me)
	assert.Equal(t, taskevents.StatePending, got.State, "it has a time now")
	assert.Equal(t, testuser1.ID, got.UserID)
	assert.Empty(t, got.Link)

	// The queue's listener, which tests don't run.
	require.NoError(t, taskevents.Sync(context.Background(), 5))
	got = state(t, me)
	assert.Equal(t, taskevents.StateSynced, got.State)
	assert.NotEmpty(t, got.Link)
	assert.False(t, got.Synced.IsZero())
}
