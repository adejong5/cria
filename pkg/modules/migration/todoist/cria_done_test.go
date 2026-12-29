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
	"strconv"
	"strings"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/modules/migration"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// criaAnswers is a Todoist that answers each request as answer says. It
// returns where it is.
func criaAnswers(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) string {
	t.Helper()
	allowed := config.OutgoingRequestsAllowNonRoutableIPs.GetBool()
	config.OutgoingRequestsAllowNonRoutableIPs.Set("true")
	srv := httptest.NewServer(http.HandlerFunc(answer))
	api := apiPrefix
	apiPrefix = srv.URL + "/api/v1/"
	t.Cleanup(func() {
		srv.Close()
		apiPrefix = api
		config.OutgoingRequestsAllowNonRoutableIPs.Set(allowed)
	})
	return srv.URL
}

// criaTodoist is a Todoist that answers for its completed tasks as answer
// says, and tells which windows it was asked for.
func criaTodoist(t *testing.T, answer func(w http.ResponseWriter, since, until time.Time, cursor string)) *[]string {
	t.Helper()
	asked := &[]string{}
	criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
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
	})
	wait := criaBusyWait
	criaBusyWait = time.Millisecond
	t.Cleanup(func() { criaBusyWait = wait })
	return asked
}

// criaQuiet is a Todoist that has nothing more to give: no completed tasks
// beyond the answer's, for a test of what is done with the answer.
func criaQuiet(t *testing.T) {
	t.Helper()
	criaAnswers(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"items": []}`))
	})
}

func TestCriaBusyInAll(t *testing.T) {
	set := criaKeyWait.GetInt()
	t.Cleanup(func() { criaKeyWait.Set(set) })
	criaKeyWait.Set(0)
	assert.Equal(t, 30*time.Minute, criaBusyInAll(), "unless set")
	criaKeyWait.Set(180)
	assert.Equal(t, 3*time.Hour, criaBusyInAll())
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
		criaBusyInAll = func() time.Duration { return 1500 * time.Millisecond }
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

func TestCriaCompletedCursorTwice(t *testing.T) {
	asked := criaTodoist(t, func(w http.ResponseWriter, _, _ time.Time, _ string) {
		_, _ = w.Write([]byte(`{"items": [], "next_cursor": "again"}`))
	})
	count := int64(0)
	_, err := criaJoined(t, time.Now().Add(-48*time.Hour)).criaCompleted(criaToken, &count)
	require.ErrorContains(t, err, "the same page twice")
	assert.Len(t, *asked, 2)
}

func TestCriaRestCompleted(t *testing.T) {
	when := time.Date(2029, time.March, 4, 5, 6, 7, 0, time.UTC)

	t.Run("fetches what is not held, once, and nothing of a project that is here or deleted", func(t *testing.T) {
		criaBrought(t)
		criaArchived(t)
		var fetched []string
		criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/tasks/completed":
				assert.Equal(t, "200", r.URL.Query().Get("limit"))
				switch r.URL.Query().Get("offset") {
				case "0":
					_, _ = fmt.Fprintf(w, `{"items": [
						{"id": "e1", "task_id": "held", "completed_at": %[1]q},
						{"id": "e2", "task_id": "left", "completed_at": %[1]q},
						{"id": "e3", "task_id": "left", "completed_at": "2028-01-01T00:00:00Z"},
						null, {"id": "e4"},
						{"id": "e5", "task_id": "gone", "completed_at": %[1]q},
						{"id": "e6", "task_id": "other", "completed_at": %[1]q},
						{"id": "e7", "task_id": "dated", "completed_at": %[1]q},
						{"id": "e8", "task_id": "theirs", "project_id": "shared", "completed_at": %[1]q},
						{"id": "e9", "task_id": "theirs", "project_id": "shared", "completed_at": "2028-01-01T00:00:00Z"},
						{"id": "e10", "task_id": "dead", "project_id": "deleted", "completed_at": %[1]q},
						{"id": "e11", "task_id": "moved", "project_id": "p", "completed_at": %[1]q},
						{"id": "e12", "task_id": "nowhere", "project_id": "unknown", "completed_at": %[1]q},
						{"id": "e13", "task_id": "strayed", "completed_at": %[1]q}
					], "projects": {"deleted": {"id": "deleted", "is_deleted": true}, "p": {"id": "p"}}}`, when.Format(time.RFC3339))
				default:
					_, _ = w.Write([]byte(`{"items": []}`))
				}
			case "/api/v1/tasks/left":
				fetched = append(fetched, "left")
				_, _ = w.Write([]byte(`{"id": "left", "project_id": "p", "content": "Left out", "checked": false, "completed_at": null}`))
			case "/api/v1/tasks/dated":
				fetched = append(fetched, "dated")
				_, _ = w.Write([]byte(`{"id": "dated", "project_id": "p", "content": "Dated", "checked": true, "completed_at": "2027-02-03T04:05:06Z"}`))
			case "/api/v1/tasks/other":
				fetched = append(fetched, "other")
				_, _ = w.Write([]byte(`{"id": "another", "content": "Not what was asked for"}`))
			case "/api/v1/tasks/moved":
				fetched = append(fetched, "moved")
				_, _ = w.Write([]byte(`{"id": "moved", "project_id": "shared", "content": "In a project that is here after all"}`))
			case "/api/v1/tasks/strayed":
				fetched = append(fetched, "strayed")
				_, _ = w.Write([]byte(`{"id": "strayed", "project_id": "unknown", "content": "In a project the answer has not"}`))
			default:
				fetched = append(fetched, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})
		count := int64(10)
		answer := &sync{Projects: []*project{nil, {ID: "p"}}}
		held := map[string]bool{"held": true}
		rest, err := answer.criaRestCompleted(criaToken, &count, held, map[string]int64{"shared": 7})
		require.NoError(t, err)
		// What the list told of comments is another test's.
		rest.notes, rest.noteCount = nil, nil
		assert.Equal(t, criaRest{
			added: 2,
			// One the list says so of, one the task does.
			unasked:  2,
			deleted:  1,
			homeless: 2,
			// One Todoist answers 404 for, one it answers another task for.
			gone: 2,
		}, rest)
		assert.Equal(t, int64(12), count)
		assert.Equal(t, []string{"left", "/api/v1/tasks/gone", "other", "dated", "moved", "strayed"}, fetched, "nothing is asked for what the list tells is not brought")
		require.Len(t, answer.Items, 2)
		assert.Equal(t, "left", answer.Items[0].ID)
		assert.True(t, answer.Items[0].Checked, "it was completed: the list says so")
		assert.True(t, answer.Items[0].DateCompleted.Equal(when), "when the list says, the newest time")
		assert.True(t, answer.Items[1].DateCompleted.Equal(time.Date(2027, time.February, 3, 4, 5, 6, 0, time.UTC)), "when the task says, where it does")
		assert.Equal(t, map[string]bool{"left": true, "dated": true}, answer.fromLists)
		assert.Len(t, held, 10, "every task of the list is held afterwards")
	})

	t.Run("follows a cursor where Todoist names one", func(t *testing.T) {
		var asked []string
		criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Query().Get("offset")+" "+r.URL.Query().Get("cursor"))
			switch r.URL.Query().Get("cursor") {
			case "":
				_, _ = w.Write([]byte(`{"items": [{"id": "e1", "task_id": "a", "completed_at": "2029-01-03T00:00:00Z"}], "next_cursor": "second"}`))
			case "second":
				_, _ = w.Write([]byte(`{"items": [{"id": "e2", "task_id": "b", "completed_at": "2029-01-02T00:00:00Z"}], "next_cursor": "third"}`))
			default:
				_, _ = w.Write([]byte(`{"items": [{"id": "e3", "task_id": "c", "completed_at": "2029-01-01T00:00:00Z"}]}`))
			}
		})
		count := int64(0)
		_, err := (&sync{}).criaRestCompleted(criaToken, &count, map[string]bool{"a": true, "b": true, "c": true}, nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"0 ", " second", " third"}, asked)
	})

	t.Run("takes the task and its comments from the list where it tells them", func(t *testing.T) {
		var asked []string
		criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
			// The empty pages that end the list are not told again here.
			if from, _ := strconv.Atoi(r.URL.Query().Get("offset")); from <= paginationLimit {
				asked = append(asked, r.URL.Path+" "+r.URL.Query().Get("annotate_items")+r.URL.Query().Get("annotate_notes")+" "+r.URL.Query().Get("offset")+r.URL.Query().Get("task_id"))
			}
			switch {
			case r.URL.Path == "/api/v1/tasks/completed" && r.URL.Query().Get("offset") == "0":
				_, _ = w.Write([]byte(`{"items": [
					{"id": "e1", "task_id": "whole", "completed_at": "2029-01-03T00:00:00Z", "note_count": 1,
						"item_object": {"id": "whole", "project_id": "p", "content": "Told whole", "description": "", "priority": 1, "due": null, "parent_id": null, "section_id": null, "labels": [], "responsible_uid": null, "checked": true, "added_at": "2028-12-01T00:00:00Z"},
						"notes": [{"id": "c1", "content": "Told too", "posted_uid": "u2"}, null]},
					{"id": "e2", "task_id": "another", "completed_at": "2029-01-02T00:00:00Z", "item_object": {"id": "not-it", "project_id": "p", "content": "Another task", "description": "", "priority": 1, "due": null, "parent_id": null, "section_id": null, "labels": [], "responsible_uid": null, "checked": true, "added_at": "2028-12-01T00:00:00Z"}, "notes": "none"},
					{"id": "e3", "task_id": "odd", "completed_at": "2029-01-01T00:00:00Z", "item_object": "what", "note_count": 2},
					{"id": "e4", "task_id": "listed", "completed_at": "2029-01-01T00:00:00Z", "note_count": 1},
					{"id": "e6", "task_id": "thin", "completed_at": "2029-01-01T00:00:00Z", "item_object": {"id": "thin", "project_id": "p", "content": "Told without its labels and the rest"}},
					{"id": "e5", "task_id": "partly", "completed_at": "2029-01-01T00:00:00Z", "note_count": 3,
						"item_object": {"id": "partly", "project_id": "p", "content": "With more comments than told", "description": "", "priority": 1, "due": null, "parent_id": null, "section_id": null, "labels": [], "responsible_uid": null, "checked": true, "added_at": "2028-12-01T00:00:00Z"},
						"notes": [{"id": "c9", "content": "One of three"}]}
				]}`))
			case r.URL.Path == "/api/v1/tasks/completed":
				_, _ = w.Write([]byte(`{"items": []}`))
			case r.URL.Path == "/api/v1/comments":
				_, _ = w.Write([]byte(`{"results": [{"id": "c", "content": "Asked for"}]}`))
			default:
				assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"id": strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/"), "project_id": "p", "content": "Asked for"}))
			}
		})
		count := int64(0)
		// A task of the documented list, which says nothing of its comments: the account's own list does.
		answer := &sync{Projects: []*project{{ID: "p"}}, Items: []*item{{ID: "listed", ProjectID: "p"}}, fromLists: map[string]bool{"listed": true}}
		rest, err := answer.criaRestCompleted(criaToken, &count, map[string]bool{"listed": true}, nil)
		require.NoError(t, err)
		assert.Equal(t, 5, rest.added)
		assert.Equal(t, 2, rest.told, "of those added, the ones the list told whole")
		require.NoError(t, answer.criaCompletedComments(criaToken, &count, rest))
		assert.Equal(t, []string{
			"/api/v1/tasks/completed truetrue 0",
			// What the list didn't tell as expected is asked for by itself.
			"/api/v1/tasks/another  ", "/api/v1/tasks/odd  ", "/api/v1/tasks/thin  ",
			"/api/v1/tasks/completed truetrue 200",
			// And comments only where not all were told and some are counted.
			"/api/v1/comments  listed", "/api/v1/comments  odd", "/api/v1/comments  partly",
		}, asked)
		require.Len(t, answer.Items, 6)
		assert.Equal(t, "Told whole", answer.Items[1].Content)
		assert.True(t, answer.Items[1].Checked)
		require.Len(t, answer.Notes, 4)
		assert.Equal(t, "Asked for", answer.Notes[3].Content, "not the one of three the list told")
		// In the order of the tasks: the listed one's, asked for, then the one told.
		assert.Equal(t, "listed", answer.Notes[0].ItemID)
		assert.Equal(t, "Told too", answer.Notes[1].Content)
		assert.Equal(t, "whole", answer.Notes[1].ItemID)
		assert.Equal(t, "u2", answer.Notes[1].PostedUID)
		assert.Equal(t, int64(9), count, "five tasks and four comments")
	})

	t.Run("reads on past pages that are short or empty, a whole page each time", func(t *testing.T) {
		// As Todoist does: it passes over as many as it is told, takes a
		// page, and then leaves out what it doesn't show. Of 3,000
		// completions it shows these: a few here and there, none on the
		// pages from 800 and 1,000, and the oldest far behind them.
		shown := map[int]string{0: "a", 7: "b", 199: "c", 410: "d", 411: "e", 1200: "f", 1399: "g", 2999: "h"}
		var asked []string
		criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Query().Get("offset"))
			from, err := strconv.Atoi(r.URL.Query().Get("offset"))
			assert.NoError(t, err)
			entries := []string{}
			for n := from; n < from+paginationLimit && n < 3000; n++ {
				if task, is := shown[n]; is {
					entries = append(entries, fmt.Sprintf(`{"id": "e%d", "task_id": %q, "completed_at": "2029-01-03T00:00:00Z"}`, n, task))
				}
			}
			_, _ = w.Write([]byte(`{"items": [` + strings.Join(entries, ",") + `]}`))
		})
		var read []string
		pages, entries, last, err := (&sync{}).criaRestPages(criaToken, func(page *criaRestPage) error {
			for _, entry := range page.Items {
				read = append(read, entry.TaskID)
			}
			return nil
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"a", "b", "c", "d", "e", "f", "g", "h"}, read, "every completion, once")
		assert.Equal(t, 8, entries)
		assert.Equal(t, len(asked), pages)
		assert.Equal(t, 15, last, "the last page with entries")
		// 15 pages to the last entry, and ten empty ones after it.
		assert.Len(t, asked, 15+criaEmptyPages)
		assert.Equal(t, []string{"0", "200", "400", "600"}, asked[:4], "a whole page further each time, however many entries a page had")
		assert.Equal(t, "4800", asked[len(asked)-1])
	})

	t.Run("reads on past a page that has no task to it", func(t *testing.T) {
		criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("offset") {
			case "0":
				_, _ = w.Write([]byte(`{"items": [{"id": "e1"}, null]}`))
			case "200":
				_, _ = w.Write([]byte(`{"items": [{"id": "e2", "task_id": "a", "completed_at": "2029-01-03T00:00:00Z"}]}`))
			default:
				_, _ = w.Write([]byte(`{"items": []}`))
			}
		})
		count := int64(0)
		held := map[string]bool{}
		_, err := (&sync{}).criaRestCompleted(criaToken, &count, held, nil)
		require.NoError(t, err)
		assert.True(t, held["a"], "the task of the second page was read")
	})

	t.Run("fails when Todoist names a cursor twice", func(t *testing.T) {
		asked := 0
		criaAnswers(t, func(w http.ResponseWriter, _ *http.Request) {
			asked++
			// Another page each time, round and round.
			_, _ = fmt.Fprintf(w, `{"items": [{"id": "e%[1]d", "task_id": "t%[1]d", "completed_at": "2029-01-03T00:00:00Z"}], "next_cursor": %[2]q}`, asked, []string{"a", "b"}[asked%2])
		})
		count := int64(0)
		_, err := (&sync{}).criaRestCompleted(criaToken, &count, map[string]bool{"t1": true, "t2": true, "t3": true}, nil)
		require.ErrorContains(t, err, "the same page twice")
		assert.Equal(t, 3, asked)
	})

	t.Run("the same short page twice is the end of a list that takes neither", func(t *testing.T) {
		asked := 0
		criaAnswers(t, func(w http.ResponseWriter, _ *http.Request) {
			asked++
			_, _ = w.Write([]byte(`{"items": [{"id": "e1", "task_id": "a", "completed_at": "2029-01-03T00:00:00Z"}]}`))
		})
		count := int64(0)
		_, err := (&sync{}).criaRestCompleted(criaToken, &count, map[string]bool{"a": true}, nil)
		require.NoError(t, err)
		assert.Equal(t, 2, asked)
	})

	t.Run("fails when a task can't be read, and when the list has no end", func(t *testing.T) {
		full := false
		criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/tasks/completed" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			entries := []string{`{"id": "e1", "task_id": "broken", "completed_at": "2029-01-01T00:00:00Z"}`}
			for n := 1; full && n < 200; n++ {
				entries = append(entries, fmt.Sprintf(`{"id": "f%d", "task_id": "broken", "completed_at": "2029-01-01T00:00:00Z"}`, n))
			}
			_, _ = w.Write([]byte(`{"items": [` + strings.Join(entries, ",") + `]}`))
		})
		count := int64(0)
		_, err := (&sync{}).criaRestCompleted(criaToken, &count, map[string]bool{}, nil)
		require.ErrorContains(t, err, "completed task broken")

		// Whatever is passed over, the same full page comes back.
		full = true
		_, err = (&sync{}).criaRestCompleted(criaToken, &count, map[string]bool{"broken": true}, nil)
		require.ErrorContains(t, err, "the same page twice")
	})
}

func TestCriaCompletedComments(t *testing.T) {
	var asked []string
	criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
		if !assert.Equal(t, "/api/v1/comments", r.URL.Path) {
			return
		}
		asked = append(asked, r.URL.Query().Get("task_id")+" "+r.URL.Query().Get("cursor"))
		if r.URL.Query().Get("cursor") == "" {
			_, _ = w.Write([]byte(`{"results": [{"id": "c1", "item_id": "talked", "content": "First", "posted_uid": "u2", "posted_at": "2029-01-01T00:00:00Z"}, null], "next_cursor": "more.here"}`))
			return
		}
		_, _ = w.Write([]byte(`{"results": [{"id": "c2", "content": "Second"}]}`))
	})
	count := int64(0)
	answer := &sync{
		Notes: []*note{{ID: "n", ItemID: "open", Content: "Of an open task"}},
		// The sync answer has an open task's comments: it is not asked for them again.
		Items:     []*item{{ID: "open", CriaNoteCount: 1}, nil, {ID: "quiet"}, {ID: "talked", CriaNoteCount: 2}},
		fromLists: map[string]bool{"quiet": true, "talked": true},
	}
	require.NoError(t, answer.criaCompletedComments(criaToken, &count, criaRest{}))

	assert.Equal(t, []string{"talked ", "talked more.here"}, asked, "only of a completed task that says it has comments, every page")
	assert.Equal(t, int64(2), count)
	require.Len(t, answer.Notes, 3)
	assert.Equal(t, "First", answer.Notes[1].Content)
	assert.Equal(t, "u2", answer.Notes[1].PostedUID)
	assert.Equal(t, "talked", answer.Notes[2].ItemID, "of the task it was asked for by")
}

func TestCriaCompletedCommentsOnce(t *testing.T) {
	t.Run("a task whose comments the answer has is not asked for them", func(t *testing.T) {
		criaAnswers(t, func(http.ResponseWriter, *http.Request) {
			t.Error("asked for comments that are here")
		})
		count := int64(0)
		// As when an archived project's answer has a completed task with its comments.
		answer := &sync{
			Notes:     []*note{nil, {ID: "c1", ItemID: "talked", Content: "First"}},
			Items:     []*item{{ID: "talked", CriaNoteCount: 1}},
			fromLists: map[string]bool{"talked": true},
		}
		require.NoError(t, answer.criaCompletedComments(criaToken, &count, criaRest{}))
		assert.Len(t, answer.Notes, 2)
		assert.Zero(t, count)
	})

	t.Run("fails when Todoist names the same page of comments twice", func(t *testing.T) {
		asked := 0
		criaAnswers(t, func(w http.ResponseWriter, _ *http.Request) {
			asked++
			_, _ = w.Write([]byte(`{"results": [], "next_cursor": "again"}`))
		})
		count := int64(0)
		answer := &sync{Items: []*item{{ID: "talked", CriaNoteCount: 1}}, fromLists: map[string]bool{"talked": true}}
		require.ErrorContains(t, answer.criaCompletedComments(criaToken, &count, criaRest{}), "the same page twice")
		assert.Equal(t, 2, asked)
	})
}
