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

package todoist

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/modules/migration"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// criaTodoist is a Todoist that answers for its completed tasks as answer
// says, and tells which windows it was asked for.
func criaTodoist(t *testing.T, answer func(w http.ResponseWriter, since, until time.Time, cursor string)) *[]string {
	t.Helper()
	allowed := config.OutgoingRequestsAllowNonRoutableIPs.GetBool()
	config.OutgoingRequestsAllowNonRoutableIPs.Set("true")
	asked := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tasks/completed/by_completion_date" || r.Header.Get("Authorization") != "Bearer token" || r.URL.Query().Get("limit") != "200" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		since, err := time.Parse(time.RFC3339, r.URL.Query().Get("since"))
		if !assert.NoError(t, err) {
			return
		}
		until, err := time.Parse(time.RFC3339, r.URL.Query().Get("until"))
		if !assert.NoError(t, err) {
			return
		}
		*asked = append(*asked, since.Format(time.DateOnly)+" "+r.URL.Query().Get("cursor"))
		answer(w, since, until, r.URL.Query().Get("cursor"))
	}))
	api, wait := apiPrefix, criaBusyWait
	apiPrefix, criaBusyWait = srv.URL+"/api/v1/", time.Millisecond
	t.Cleanup(func() {
		srv.Close()
		apiPrefix, criaBusyWait = api, wait
		config.OutgoingRequestsAllowNonRoutableIPs.Set(allowed)
	})
	return asked
}

var criaToken = map[string]string{"Authorization": "Bearer token"}

// What the account's answer has: an open task that repeats, and when the account began.
func criaJoined(t *testing.T, joined time.Time) *sync {
	t.Helper()
	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(fmt.Sprintf(`{"user": {"id": "u1", "joined_at": %q},
		"projects": [{"id": "p", "name": "P"}],
		"items": [{"id": "open", "project_id": "p", "content": "Water the plants"}]}`, joined.Format(time.RFC3339))), answer))
	return answer
}

func TestCriaCompleted(t *testing.T) {
	joined := time.Now().Add(-200 * 24 * time.Hour)
	first := joined.Add(-24 * time.Hour)

	t.Run("reads every window from when the account began, and every page of each", func(t *testing.T) {
		done := first.Add(24 * time.Hour).UTC().Truncate(time.Second)
		asked := criaTodoist(t, func(w http.ResponseWriter, since, until time.Time, cursor string) {
			assert.Equal(t, criaWindow, until.Sub(since), "no more than Todoist answers for")
			switch {
			case since.Format(time.DateOnly) != first.UTC().Format(time.DateOnly):
				// A later window has what an earlier one had, and nothing new.
				_, _ = w.Write([]byte(`{"items": [{"id": "old", "project_id": "p", "content": "Again"}]}`))
			case cursor == "":
				_, _ = fmt.Fprintf(w, `{"items": [
					{"id": "old", "project_id": "p", "content": "Mow the lawn", "checked": true, "completed_at": %q},
					{"id": "open", "project_id": "p", "content": "Not this one", "checked": true},
					null, {"content": "No id"}
				], "next_cursor": "next.page"}`, done.Format(time.RFC3339))
			default:
				assert.Equal(t, "next.page", cursor)
				// The documentation's own example has a completed task unchecked.
				_, _ = w.Write([]byte(`{"items": [{"id": "older", "project_id": "p", "content": "Buy paint", "checked": false, "completed_at": "2020-01-02T03:04:05Z"}]}`))
			}
		})
		answer := criaJoined(t, joined)
		count := int64(3)
		read, err := answer.criaCompleted(criaToken, &count)
		require.NoError(t, err)
		assert.True(t, read)

		day := func(windows int) string {
			return first.Add(time.Duration(windows) * criaWindow).UTC().Format(time.DateOnly)
		}
		assert.Equal(t, []string{day(0) + " ", day(0) + " next.page", day(1) + " ", day(2) + " "}, *asked, "until past now")
		assert.Equal(t, int64(5), count, "counted against the limit of an import")
		assert.Equal(t, 2, answer.completed)

		converted, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
		require.NoError(t, err)
		require.Len(t, converted, 2)
		tasks := converted[1].Tasks
		require.Len(t, tasks, 3, "each task once")
		assert.Equal(t, "Water the plants", tasks[0].Title)
		assert.False(t, tasks[0].Done, "what the account's answer has open stays open")
		assert.Equal(t, "Mow the lawn", tasks[1].Title)
		assert.True(t, tasks[1].Done)
		assert.True(t, tasks[1].DoneAt.Equal(done), "done when Todoist says")
		assert.Equal(t, "Buy paint", tasks[2].Title)
		assert.True(t, tasks[2].Done, "in the list of completed tasks: done")
	})

	t.Run("asks from Todoist's beginning where the account doesn't say when it began", func(t *testing.T) {
		asked := criaTodoist(t, func(w http.ResponseWriter, _, _ time.Time, _ string) {
			_, _ = w.Write([]byte(`{"items": []}`))
		})
		answer := &sync{}
		count := int64(0)
		_, err := answer.criaCompleted(criaToken, &count)
		require.NoError(t, err)
		require.NotEmpty(t, *asked)
		assert.Equal(t, "2007-01-01 ", (*asked)[0])
		assert.Len(t, *asked, int(time.Now().Add(24*time.Hour).Sub(criaTodoistBegan)/criaWindow)+1)
	})

	t.Run("fails when one window can't be read: a part is not all", func(t *testing.T) {
		asked := criaTodoist(t, func(w http.ResponseWriter, _, _ time.Time, _ string) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error": "not yours"}`))
		})
		answer := criaJoined(t, joined)
		count := int64(0)
		read, err := answer.criaCompleted(criaToken, &count)
		var failed *migration.ErrUpstreamRequestFailed
		require.ErrorAs(t, err, &failed)
		assert.Equal(t, http.StatusForbidden, failed.StatusCode)
		assert.Contains(t, failed.Body, "not yours", "with what Todoist said")
		assert.False(t, read)
		assert.Len(t, *asked, 1, "not asked again")
	})

	t.Run("asks again when Todoist has too many requests, and gives up after a few times", func(t *testing.T) {
		busy := 2
		asked := criaTodoist(t, func(w http.ResponseWriter, _, _ time.Time, _ string) {
			if busy > 0 {
				busy--
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write([]byte(`{"items": []}`))
		})
		count := int64(0)
		_, err := criaJoined(t, joined).criaCompleted(criaToken, &count)
		require.NoError(t, err)
		assert.Len(t, *asked, 2+3, "the first window three times")

		busy = criaBusyTries
		*asked = nil
		_, err = criaJoined(t, joined).criaCompleted(criaToken, &count)
		var failed *migration.ErrUpstreamRequestFailed
		require.ErrorAs(t, err, &failed)
		assert.Equal(t, http.StatusTooManyRequests, failed.StatusCode)
		assert.Len(t, *asked, criaBusyTries)
	})

	t.Run("waits as long as Todoist asks, and fails at once when that is too long", func(t *testing.T) {
		rest := "1"
		busy := 1
		asked := criaTodoist(t, func(w http.ResponseWriter, _, _ time.Time, _ string) {
			if busy > 0 {
				busy--
				w.Header().Set("Retry-After", rest)
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write([]byte(`{"items": []}`))
		})
		count := int64(0)
		began := time.Now()
		_, err := criaJoined(t, joined).criaCompleted(criaToken, &count)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, time.Since(began), time.Second, "longer than where Todoist doesn't say")

		rest, busy = "3600", 1
		*asked = nil
		_, err = criaJoined(t, joined).criaCompleted(criaToken, &count)
		require.ErrorContains(t, err, "1h0m0s of rest")
		assert.Len(t, *asked, 1)

		// Every wait is short enough, and together they are too many.
		inAll := criaBusyInAll
		criaBusyInAll = 1500 * time.Millisecond
		t.Cleanup(func() { criaBusyInAll = inAll })
		rest, busy = "1", 2
		*asked = nil
		_, err = criaJoined(t, joined).criaCompleted(criaToken, &count)
		require.ErrorContains(t, err, "after 1s of it in this import")
		assert.Len(t, *asked, 2)
	})

	t.Run("stops at the limit of an import", func(t *testing.T) {
		page := 0
		criaTodoist(t, func(w http.ResponseWriter, _, _ time.Time, _ string) {
			page++
			_, _ = fmt.Fprintf(w, `{"items": [{"id": "done%d"}], "next_cursor": "c.%d"}`, page, page)
		})
		config.MigrationMaxItems.Set(5)
		t.Cleanup(func() { config.MigrationMaxItems.Set(100000) })
		count := int64(1)
		_, err := criaJoined(t, joined).criaCompleted(criaToken, &count)
		var limit *migration.ErrImportItemLimitExceeded
		require.ErrorAs(t, err, &limit)
		assert.Equal(t, int64(6), count)
	})
}
