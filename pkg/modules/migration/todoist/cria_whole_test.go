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
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/imported"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A whole import, of two people of a household one after the other, from
// a Todoist that answers as Todoist does: the sync answer has the open
// tasks, the list of completed tasks has everyone's in a shared project,
// window by window and page by page.

// criaSetupDatabase gives the package's tests the database of the
// fixtures, from TestMain: upstream's tests of this package need none.
func criaSetupDatabase() {
	files.InitTests()
	user.InitTests()
	models.SetupTests()
	events.Fake()
}

// criaAccount is one person's Todoist.
type criaAccount struct {
	id string
	// Its open tasks, and its completed ones by the day they were done on, counted back from today.
	open      []map[string]any
	completed map[int][]map[string]any
	own       []string
	// Completed tasks the documented list leaves out, by their id: checked,
	// with no time they were completed at. Only the account's own list has them.
	rest map[string]map[string]any
	// The account's own list of completions, newest first.
	entries []map[string]any
	// The comments of its completed tasks, by the task.
	comments map[string][]map[string]any
}

// criaHousehold is two accounts that share `shared` projects, with as many
// completed tasks in the shared ones and in each one's own as asked for.
func criaHousehold(shared, sharedDone, ownDone int) (accounts map[string]*criaAccount, sharedIDs []string) {
	accounts = map[string]*criaAccount{}
	for n := range shared {
		sharedIDs = append(sharedIDs, "s"+strconv.Itoa(n))
	}
	now := time.Now().UTC()
	done := func(id, project string, n int, by string) (int, map[string]any) {
		// Over two years.
		day := n % 730
		return day, map[string]any{
			"id": id, "project_id": project, "content": "Done " + id, "checked": true,
			"completed_at": now.Add(-time.Duration(day)*24*time.Hour - time.Hour).Format(time.RFC3339), "completed_by_uid": by,
		}
	}
	for _, id := range []string{"u1", "u2"} {
		a := &criaAccount{id: id, completed: map[int][]map[string]any{}, own: []string{"own-" + id}, rest: map[string]map[string]any{}, comments: map[string][]map[string]any{}}
		entry := func(task string, day int) {
			a.entries = append(a.entries, map[string]any{"id": "e" + strconv.Itoa(len(a.entries)), "task_id": task, "completed_at": now.Add(-time.Duration(day) * 24 * time.Hour).Format(time.RFC3339)})
		}
		// A task Todoist no longer has.
		entry("gone-"+id, 0)
		for n, project := range append(append([]string{}, sharedIDs...), a.own...) {
			// It repeats: done twice before, and open.
			entry("open-"+project, 7)
			entry("open-"+project, 14)
			a.open = append(a.open, map[string]any{
				"id": "open-" + project, "project_id": project, "content": "Open in " + project, "responsible_uid": []string{"u1", "u2"}[n%2],
				"due": map[string]any{"date": now.Add(48 * time.Hour).Format(time.DateOnly), "string": "every week", "lang": "en", "is_recurring": true},
			})
		}
		// Everyone's completed tasks of a shared project are in both accounts' lists.
		for n := range sharedDone {
			day, task := done("sd"+strconv.Itoa(n), sharedIDs[n%shared], n, []string{"u1", "u2"}[n%2])
			a.completed[day] = append(a.completed[day], task)
			if task["completed_by_uid"] == id {
				entry(task["id"].(string), day)
			}
			// Every tenth has two comments.
			if n%10 == 0 {
				task["note_count"] = 2
				a.comments[task["id"].(string)] = []map[string]any{
					{"id": "c1-" + task["id"].(string), "item_id": task["id"], "content": "First", "posted_at": now.Format(time.RFC3339), "posted_uid": "u1"},
					{"id": "c2-" + task["id"].(string), "item_id": task["id"], "content": "Second", "posted_at": now.Format(time.RFC3339), "posted_uid": "u2"},
				}
			}
		}
		for n := range ownDone {
			day, task := done(id+"-d"+strconv.Itoa(n), a.own[0], n, id)
			// Every third is a subtask of the one before it.
			if n%3 == 2 {
				task["parent_id"] = id + "-d" + strconv.Itoa(n-1)
			}
			a.completed[day] = append(a.completed[day], task)
			entry(task["id"].(string), day)
			// And for every fifth, one that only the account's own list has.
			if n%5 == 0 {
				rest := id + "-r" + strconv.Itoa(n)
				a.rest[rest] = map[string]any{"id": rest, "project_id": a.own[0], "content": "Done " + rest, "checked": true, "completed_at": nil}
				entry(rest, day)
			}
		}
		// And one of a shared project. The first import brings it. The
		// second, for which the project is here, doesn't ask for it.
		if shared > 0 {
			a.rest["shared-r"] = map[string]any{"id": "shared-r", "project_id": sharedIDs[0], "content": "Done shared-r", "checked": true, "completed_at": nil}
			a.entries = append(a.entries, map[string]any{"id": "e-shared-r", "task_id": "shared-r", "project_id": sharedIDs[0], "completed_at": now.Format(time.RFC3339)})
		}
		// And, for the second person, two of a shared project that the
		// first person's Todoist doesn't tell: one they finished, which
		// only their own list has, with a comment, and one added after the
		// first import. The project is here by then, and they are created in it.
		if shared > 0 && id == "u2" {
			a.rest["late-done"] = map[string]any{"id": "late-done", "project_id": sharedIDs[0], "content": "Done late-done", "checked": true, "completed_at": nil, "labels": []string{"late"}}
			a.entries = append(a.entries, map[string]any{"id": "e-late-done", "task_id": "late-done", "project_id": sharedIDs[0], "completed_at": now.Format(time.RFC3339), "note_count": 1})
			a.comments["late-done"] = []map[string]any{{"id": "c-late", "item_id": "late-done", "content": "Late word", "posted_at": now.Format(time.RFC3339), "posted_uid": "u2"}}
			a.open = append(a.open, map[string]any{"id": "late-open", "project_id": sharedIDs[0], "content": "Late and open", "responsible_uid": "u2"})
		}
		accounts[id] = a
	}
	return accounts, sharedIDs
}

// criaServe is a Todoist with those accounts: the code a person signs in
// with is their account's id, and so is their token.
func criaServe(t *testing.T, accounts map[string]*criaAccount, sharedIDs []string) (requests, fetched, commentsOf *int) {
	t.Helper()
	requests, fetched, commentsOf = new(int), new(int), new(int)
	write := func(w http.ResponseWriter, body any) {
		assert.NoError(t, json.NewEncoder(w).Encode(body))
	}
	at := criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
		*requests++
		if r.URL.Path == "/oauth/access_token" {
			write(w, map[string]string{"access_token": r.FormValue("code")})
			return
		}
		account := accounts[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if account == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/sync":
			var projects, states []map[string]any
			for _, id := range sharedIDs {
				projects = append(projects, map[string]any{"id": id, "name": "Shared " + id, "is_shared": true})
				for _, person := range []string{"u1", "u2"} {
					states = append(states, map[string]any{"project_id": id, "user_id": person, "state": "active"})
				}
			}
			// A list under the account's own one, told before it and placed after another of its kind.
			projects = append(projects, map[string]any{"id": "under-" + account.id, "name": "Under the own of " + account.id, "parent_id": account.own[0], "child_order": 2})
			// One of the account's own under a shared one: in Todoist that shares nothing of it.
			projects = append(projects, map[string]any{"id": "below-" + account.id, "name": "Under a shared one, of " + account.id, "parent_id": sharedIDs[0], "child_order": 1})
			for _, id := range account.own {
				// The account's inbox.
				projects = append(projects, map[string]any{"id": id, "name": "Own of " + account.id, "inbox_project": true, "child_order": 9})
			}
			write(w, map[string]any{
				"user":                map[string]any{"id": account.id, "joined_at": time.Now().Add(-800 * 24 * time.Hour).UTC().Format(time.RFC3339), "tz_info": map[string]string{"timezone": "America/Chicago"}},
				"projects":            projects,
				"items":               account.open,
				"collaborator_states": states,
			})
		case "/api/v1/tasks/completed/by_completion_date":
			since, err := time.Parse(time.RFC3339, r.URL.Query().Get("since"))
			assert.NoError(t, err)
			until, err := time.Parse(time.RFC3339, r.URL.Query().Get("until"))
			assert.NoError(t, err)
			var in []map[string]any
			for day := range 731 {
				for _, task := range account.completed[day] {
					at, _ := time.Parse(time.RFC3339, task["completed_at"].(string))
					if !at.Before(since) && at.Before(until) {
						in = append(in, task)
					}
				}
			}
			from := 0
			if cursor := r.URL.Query().Get("cursor"); cursor != "" {
				from, err = strconv.Atoi(strings.TrimPrefix(cursor, "page."))
				assert.NoError(t, err)
			}
			page := map[string]any{"items": in[min(from, len(in)):min(from+200, len(in))]}
			if from+200 < len(in) {
				page["next_cursor"] = "page." + strconv.Itoa(from+200)
			}
			write(w, page)
		case "/api/v1/projects/archived":
			write(w, map[string]any{"results": []any{}})
		case "/api/v1/tasks/completed":
			from, err := strconv.Atoi(r.URL.Query().Get("offset"))
			assert.NoError(t, err)
			write(w, map[string]any{"items": account.entries[min(from, len(account.entries)):min(from+200, len(account.entries))]})
		case "/api/v1/comments":
			*commentsOf++
			write(w, map[string]any{"results": account.comments[r.URL.Query().Get("task_id")]})
		default:
			// A task by itself: only those the lists don't have whole are asked for.
			task, has := account.rest[strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/")]
			if !has {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			*fetched++
			write(w, task)
		}
	})
	token := oauthTokenURL
	oauthTokenURL = at + "/oauth/access_token"
	t.Cleanup(func() { oauthTokenURL = token })
	return requests, fetched, commentsOf
}

func TestCriaWholeImport(t *testing.T) {
	// As many completed tasks as a household has after years: CRIA_IMPORT_TASKS=60000.
	// A third of each one's own are subtasks, which upstream's conversion
	// looks up in every list for each.
	sharedDone, ownDone := 40, 15
	if asked, err := strconv.Atoi(os.Getenv("CRIA_IMPORT_TASKS")); err == nil && asked > 0 {
		sharedDone, ownDone = asked*2/5, asked*3/10
	}
	const shared = 3
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t)
	accounts, sharedIDs := criaHousehold(shared, sharedDone, ownDone)
	requests, fetched, commentsOf := criaServe(t, accounts, sharedIDs)
	// Each one's own, without the one of a shared project.
	rest := len(accounts["u1"].rest) - 1
	// What only the second person's Todoist has of a shared project: a finished task and an open one.
	const late = 2

	count := func(t *testing.T, where string, args ...any) int64 {
		t.Helper()
		s := db.NewSession()
		defer s.Close()
		n, err := s.Where(where, args...).Count(&models.Task{})
		require.NoError(t, err)
		return n
	}
	// User 2 gets an empty inbox of their own, as someone new has. User 1 gets one with a task in it.
	inboxBefore, spare := map[int64]int64{}, map[int64]bool{2: true}
	func() {
		s := db.NewSession()
		defer s.Close()
		inbox := &models.Project{Title: "Inbox"}
		require.NoError(t, inbox.Create(s, &user.User{ID: 2}))
		_, err := s.ID(2).Cols("default_project_id").Update(&user.User{DefaultProjectID: inbox.ID})
		require.NoError(t, err)
		used := &models.Project{Title: "Inbox"}
		require.NoError(t, used.Create(s, &user.User{ID: 1}))
		require.NoError(t, (&models.Task{Title: "Was here before", ProjectID: used.ID}).Create(s, &user.User{ID: 1}))
		_, err = s.ID(1).Cols("default_project_id").Update(&user.User{DefaultProjectID: used.ID})
		require.NoError(t, err)
		inboxBefore[1], inboxBefore[2] = used.ID, inbox.ID
		require.NoError(t, s.Commit())
	}()
	before := count(t, "1 = 1")

	for n, person := range []int64{1, 2} {
		began, asked := time.Now(), *requests
		require.NoError(t, (&Migration{Code: "u" + strconv.Itoa(n+1)}).Migrate(&user.User{ID: person}))
		t.Logf("user %d: %s, %d requests, %d tasks now", person, time.Since(began).Round(time.Millisecond), *requests-asked, count(t, "1 = 1")-before)
	}

	// Everything once: the shared projects' tasks from the first import, each one's own from theirs.
	assert.Equal(t, int64(shared+sharedDone+1+2*(1+ownDone+rest)+late), count(t, "1 = 1")-before)
	assert.Equal(t, int64(sharedDone+1+2*(ownDone+rest)+1), count(t, "done = ? AND title LIKE ?", true, "Done %"), "every completed task, done")
	assert.Equal(t, 2*rest+1+1, *fetched, "only what no list has whole is fetched by itself, and of a shared project that is here only what no import brought")
	assert.Equal(t, (sharedDone+9)/10+1, *commentsOf, "the comments of a shared project's tasks are asked for by the import that brings them")
	assert.Zero(t, count(t, "title LIKE ? AND (done_at IS NULL OR done_at < ?)", "Done %", time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)), "each with when it was done")
	assert.Equal(t, int64(shared+2), count(t, "done = ? AND title LIKE ?", false, "Open in %"), "every open task, open")
	assert.Zero(t, count(t, "done = ? AND title LIKE ?", true, "Open in %"))
	assert.Zero(t, count(t, "done = ? AND title LIKE ?", false, "Done %"))

	s := db.NewSession()
	defer s.Close()
	lists, err := s.Where("title LIKE ?", "Shared %").Count(&models.Project{})
	require.NoError(t, err)
	assert.Equal(t, int64(shared), lists, "each shared project once")
	comments, err := s.Where("comment LIKE ? OR comment LIKE ?", "%First%", "%Second%").Count(&models.TaskComment{})
	require.NoError(t, err)
	assert.Equal(t, int64(2*((sharedDone+9)/10)), comments, "the comments of completed tasks, once")
	// What only the second person had of a shared project is in that
	// project, which the first person's import created.
	brought := &models.Task{}
	has, err := s.Where("title = ?", "Done shared-r").Get(brought)
	require.NoError(t, err)
	require.True(t, has)
	for _, title := range []string{"Done late-done", "Late and open"} {
		task := &models.Task{}
		has, err := s.Where("title = ?", title).Get(task)
		require.NoError(t, err)
		require.True(t, has, title)
		assert.Equal(t, brought.ProjectID, task.ProjectID, title)
		assert.Equal(t, int64(2), task.CreatedByID, title)
		assert.Equal(t, title == "Done late-done", task.Done, title)
		if task.Done {
			assert.False(t, task.DoneAt.IsZero())
			words, err := s.Where("task_id = ? AND comment LIKE ?", task.ID, "%Late word%").Count(&models.TaskComment{})
			require.NoError(t, err)
			assert.Equal(t, int64(1), words, "with its comment")
			labels, err := s.Where("task_id = ?", task.ID).Count(&models.LabelTask{})
			require.NoError(t, err)
			assert.Equal(t, int64(1), labels, "and its label")
		} else {
			assigned, err := s.Where("task_id = ? AND user_id = ?", task.ID, 2).Count(&models.TaskAssginee{})
			require.NoError(t, err)
			assert.Equal(t, int64(1), assigned, "assigned to the person it is for")
		}
	}
	// No project of the import's own making is above the lists: each is
	// where it was in Todoist, and the account's inbox is the person's.
	above, err := s.Where("title = ?", "Migrated from todoist").Count(&models.Project{})
	require.NoError(t, err)
	assert.Zero(t, above)
	top, err := s.Where("title LIKE ? AND parent_project_id <> 0", "Shared %").Count(&models.Project{})
	require.NoError(t, err)
	assert.Zero(t, top, "a shared list is at the top")
	for _, person := range []int64{1, 2} {
		id := "u" + strconv.FormatInt(person, 10)
		own, under := &models.Project{}, &models.Project{}
		has, err := s.Where("title = ?", "Own of "+id).Get(own)
		require.NoError(t, err)
		require.True(t, has)
		has, err = s.Where("title = ?", "Under the own of "+id).Get(under)
		require.NoError(t, err)
		require.True(t, has)
		assert.True(t, own.ParentProjectID == nil || *own.ParentProjectID == 0)
		require.NotNil(t, under.ParentProjectID)
		assert.Equal(t, own.ID, *under.ParentProjectID, "a list under another stays under it")
		assert.Equal(t, person, own.OwnerID)
		// What was under a shared list is at the top, and the other person is not let into it:
		// under the shared list they would be, and the list could not be joined.
		below := &models.Project{}
		has, err = s.Where("title = ?", "Under a shared one, of "+id).Get(below)
		require.NoError(t, err)
		require.True(t, has)
		assert.True(t, below.ParentProjectID == nil || *below.ParentProjectID == 0)
		can, _, err := below.CanRead(s, &user.User{ID: 3 - person})
		require.NoError(t, err)
		assert.False(t, can, "one's own list is one's own")
		was := inboxBefore[person]
		importer, err := user.GetUserByID(s, person)
		require.NoError(t, err)
		if spare[person] {
			assert.Equal(t, own.ID, importer.DefaultProjectID, "the account's inbox is the person's inbox")
		} else {
			assert.Equal(t, was, importer.DefaultProjectID, "an inbox with something in it stays")
		}
	}
	// The same account a second time: nothing comes.
	// And nothing more is asked of Todoist than whose account it is.
	tasks, asked := count(t, "1 = 1"), *requests
	err = (&Migration{Code: "u1"}).Migrate(&user.User{ID: 1})
	require.ErrorIs(t, err, imported.ErrAgain)
	assert.Contains(t, err.Error(), "cria.todoist.again", "it says what allows it")
	assert.Equal(t, tasks, count(t, "1 = 1"))
	assert.LessOrEqual(t, *requests-asked, 2, "the token and the first answer")

	shares, err := s.Where("user_id = ?", 2).Count(&models.ProjectUser{})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, shares, int64(shared), "the second person was let into each")
}
