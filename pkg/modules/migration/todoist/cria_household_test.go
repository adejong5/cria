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
	"slices"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// criaAnswer is what Todoist gives the second person of a household: a
// private project, a shared one that is new, and a shared one the first
// person imported before.
// Each shared one says so in another way: Todoist's answers
// have "is_shared", its documentation has "shared", and "new" has neither
// and two people in it.
const criaAnswer = `{
	"user": {"id": "u2"},
	"collaborator_states": [
		{"project_id": "new", "user_id": "u1", "state": "active"},
		{"project_id": "new", "user_id": "u2", "state": "active"},
		{"project_id": "new", "user_id": "u3", "state": "invited"},
		{"project_id": "new", "user_id": "u9", "state": "active", "is_deleted": true}
	],
	"collaborators_states": [
		{"project_id": "here", "user_id": "u1", "state": "active"},
		{"project_id": "new", "user_id": "u1", "state": "active"}
	],
	"projects": [
		{"id": "own", "name": "Own"},
		{"id": "new", "name": "New"},
		{"id": "here", "name": "Here", "is_shared": true},
		{"id": "apart", "name": "Apart", "shared": true}
	],
	"labels": [{"id": "l1", "name": "mine", "color": "red"}],
	"items": [
		{"id": "i1", "project_id": "own", "content": "Private", "responsible_uid": "u2"},
		{"id": "i2", "project_id": "new", "content": "Shared", "responsible_uid": "u1", "labels": ["mine", "theirs"]},
		{"id": "i3", "project_id": "new", "content": "Part", "parent_id": "i2"},
		{"id": "i4", "project_id": "here", "content": "Known", "responsible_uid": "u2", "labels": ["mine", "other"]},
		{"id": "i5", "project_id": "apart", "content": "Copied", "responsible_uid": "u2"}
	],
	"sections": [
		{"id": "s1", "project_id": "here", "name": "Gone"},
		{"id": "s2", "project_id": "new", "name": "Kept"}
	],
	"notes": [
		{"id": "n1", "item_id": "i4", "content": "Left out"},
		{"id": "n2", "item_id": "i2", "content": "Stays"}
	],
	"project_notes": [
		{"id": "pn1", "project_id": "here", "content": "Left out"}
	],
	"reminders": [
		{"id": "r1", "item_id": "i4", "notify_uid": "u2", "due": {"date": "2030-01-02T09:00:00Z"}},
		{"id": "r2", "item_id": "i4", "notify_uid": "u1", "due": {"date": "2030-01-03T09:00:00Z"}},
		{"id": "r3", "item_id": "i4", "notify_uid": "u2"},
		{"id": "r4", "item_id": "i2", "notify_uid": "u2", "due": {"date": "2030-01-04T09:00:00Z"}},
		{"id": "r5", "item_id": "i2", "notify_uid": "u1", "due": {"date": "2030-01-05T09:00:00Z"}}
	]
}`

// criaBrought has an earlier import have brought those tasks, or every
// task where none is named, for a test without a database. Such a test
// says which projects are archived too (criaArchived).
func criaBrought(t *testing.T, tasks ...string) {
	t.Helper()
	old := criaTasksBrought
	criaTasksBrought = func(ids []string) (map[string]bool, error) {
		brought := map[string]bool{}
		for _, id := range ids {
			if len(tasks) == 0 || slices.Contains(tasks, id) {
				brought[id] = true
			}
		}
		return brought, nil
	}
	t.Cleanup(func() { criaTasksBrought = old })
}

// criaArchived has those projects here be archived, for a test without a database.
func criaArchived(t *testing.T, projects ...int64) {
	t.Helper()
	old := criaArchivedHere
	criaArchivedHere = func([]int64) (map[int64]bool, error) {
		archived := map[int64]bool{}
		for _, id := range projects {
			archived[id] = true
		}
		return archived, nil
	}
	t.Cleanup(func() { criaArchivedHere = old })
}

func TestCriaShared(t *testing.T) {
	criaQuiet(t)
	criaBrought(t)
	criaArchived(t)
	asked := []string(nil)
	old := criaProjectsHere
	criaProjectsHere = func(ids []string, u *user.User, me string) (map[string]int64, map[string]bool, error) {
		asked = ids
		assert.Equal(t, int64(7), u.ID)
		assert.Equal(t, "u2", me)
		return map[string]int64{"here": 42}, map[string]bool{"apart": true}, nil
	}
	t.Cleanup(func() { criaProjectsHere = old })

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(criaAnswer), answer))
	require.NoError(t, answer.criaBefore(&user.User{ID: 7}, criaToken, new(int64)))

	assert.Equal(t, []string{"new", "here", "apart"}, asked, "only shared projects are looked up")
	assert.Equal(t, 3, answer.cria.counts.shared, "and counted for the log, however each says it is shared")

	// What upstream still converts: nothing of the project that is here.
	require.Len(t, answer.Projects, 3)
	assert.Equal(t, "own", answer.Projects[0].ID)
	assert.Equal(t, "new", answer.Projects[1].ID)
	assert.Equal(t, "apart", answer.Projects[2].ID)
	require.Len(t, answer.Items, 4)
	require.Len(t, answer.Sections, 1)
	assert.Equal(t, "s2", answer.Sections[0].ID)
	require.Len(t, answer.Notes, 1)
	assert.Equal(t, "n2", answer.Notes[0].ID)
	assert.Empty(t, answer.ProjectNotes)
	assert.Empty(t, answer.Reminders, "read here, not by upstream")
	require.Len(t, answer.cria.reminders, 1, "of a new shared project, only the person's own")
	require.Len(t, answer.cria.reminders["i2"], 1)
	assert.Equal(t, 4, answer.cria.reminders["i2"][0].At.UTC().Day())

	// A label name that isn't the person's own gets a label; one that only
	// a left-out task carries doesn't.
	names := []string{}
	for _, l := range answer.Labels {
		names = append(names, l.Name)
	}
	assert.Equal(t, []string{"mine", "theirs"}, names)

	plan := answer.cria.plan
	assert.Equal(t, "todoist", plan.Source)
	assert.Equal(t, "u2", plan.Me)

	// The project that is here: this person's side of its tasks.
	require.Len(t, plan.Here, 1)
	here := plan.Here[0]
	assert.Equal(t, "here", here.ID)
	assert.Equal(t, int64(42), here.LocalID)
	require.Len(t, here.Tasks, 1)
	known := here.Tasks[0]
	assert.Equal(t, "i4", known.ID)
	assert.Equal(t, "u2", known.Responsible)
	require.Len(t, known.Labels, 2)
	assert.Equal(t, "mine", known.Labels[0].Title)
	assert.Equal(t, todoistColors["red"], known.Labels[0].HexColor)
	assert.Equal(t, "other", known.Labels[1].Title)
	require.Len(t, known.Reminders, 1, "their own reminder that has a moment")
	assert.Equal(t, 2030, known.Reminders[0].At.Year())
	assert.Equal(t, config.GetTimeZone(), known.Reminders[0].At.Location())

	// Upstream converts the rest, and tells which became which.
	hierarchy, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	require.Len(t, hierarchy, 4)
	assert.Equal(t, "New", hierarchy[2].Title)
	// A shared project that is here apart from this person: a copy of their
	// own, which nothing is remembered of.
	assert.Equal(t, "Apart", hierarchy[3].Title)
	require.Len(t, hierarchy[3].Tasks, 1)

	require.Len(t, plan.New, 1, "the private project and the copy are upstream's alone")
	created := plan.New[0]
	assert.Equal(t, "new", created.ID)
	assert.Equal(t, []string{"u1", "u2"}, created.Members, "not who was only invited, nor who left, and nobody twice")
	assert.Same(t, &hierarchy[2].Project, created.Local)

	require.Len(t, created.Tasks, 2)
	assert.Equal(t, "i2", created.Tasks[0].ID)
	assert.Equal(t, "u1", created.Tasks[0].Responsible)
	require.Len(t, hierarchy[2].Tasks, 1)
	parent := &hierarchy[2].Tasks[0].Task
	assert.Same(t, parent, created.Tasks[0].Local)
	// A subtask is created through its parent, as the same task.
	assert.Equal(t, "i3", created.Tasks[1].ID)
	assert.Equal(t, "Part", created.Tasks[1].Local.Title)
	found := false
	for _, related := range parent.RelatedTasks {
		for _, task := range related {
			found = found || task == created.Tasks[1].Local
		}
	}
	assert.True(t, found)

	// The label of someone else's is on the task upstream creates.
	titles := []string{}
	for _, l := range parent.Labels {
		require.NotNil(t, l)
		titles = append(titles, l.Title)
	}
	assert.Equal(t, []string{"mine", "theirs"}, titles)
}

// A project that is archived in Todoist comes in an answer of its own, with
// the people it is shared with.
func TestCriaSharedArchived(t *testing.T) {
	criaQuiet(t)
	old := criaProjectsHere
	criaProjectsHere = func(_ []string, _ *user.User, _ string) (map[string]int64, map[string]bool, error) {
		return map[string]int64{}, map[string]bool{}, nil
	}
	t.Cleanup(func() { criaProjectsHere = old })

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{"user": {"id": "u1"}, "projects": []}`), answer))
	answer.Projects = append(answer.Projects, &project{ID: "old", Name: "Old", Shared: true, IsArchived: true})
	for _, full := range []string{
		`{"items": [{"id": "i1", "project_id": "old", "content": "Kept", "responsible_uid": "u1"}],
		  "collaborator_states": [{"project_id": "old", "user_id": "u1", "state": "active"}, {"project_id": "old", "user_id": "u2", "state": "active"}]}`,
		// The other spelling, and someone named a second time.
		`{"collaborators_states": [{"project_id": "old", "user_id": "u2", "state": "active"}, {"project_id": "old", "user_id": "u3", "state": "active"}]}`,
	} {
		archived := &sync{}
		require.NoError(t, json.Unmarshal([]byte(full), archived))
		answer.Items = append(answer.Items, archived.Items...)
		answer.criaMerge(archived)
	}

	require.NoError(t, answer.criaBefore(&user.User{ID: 7}, criaToken, new(int64)))
	hierarchy, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	plan := answer.cria.plan
	require.Len(t, plan.New, 1)
	assert.Equal(t, "old", plan.New[0].ID)
	assert.Equal(t, []string{"u1", "u2", "u3"}, plan.New[0].Members)
	require.Len(t, plan.New[0].Tasks, 1)
	var found bool
	for _, p := range hierarchy {
		if p.Title == "Old" {
			found = true
			assert.True(t, p.IsArchived)
			assert.Same(t, &p.Project, plan.New[0].Local)
		}
	}
	assert.True(t, found)
}

// A task that is among the completed ones and in an archived project's
// answer as well comes over once, done: the completed tasks are read first.
func TestCriaTaskTwice(t *testing.T) {
	criaQuiet(t)
	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{"user": {"id": "u1"},
		"projects": [{"id": "old", "name": "Old", "is_archived": true}],
		"items": [{"id": "open", "project_id": "old", "content": "Open"}]}`), answer))
	// As criaCompleted adds it, and then upstream from the archived project's answer.
	answer.Items = append(answer.Items,
		&item{ID: "done", ProjectID: "old", Content: "Done", Checked: true, DateCompleted: time.Date(2029, time.May, 1, 9, 0, 0, 0, time.UTC)},
		&item{ID: "done", ProjectID: "old", Content: "Done"},
		&item{ID: "open", ProjectID: "old", Content: "Open"},
	)

	require.NoError(t, answer.criaBefore(&user.User{ID: 7}, criaToken, new(int64)))
	require.Len(t, answer.Items, 2)
	converted, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	require.Len(t, converted, 2)
	tasks := converted[1].Tasks
	require.Len(t, tasks, 2, "each once")
	assert.Equal(t, "Open", tasks[0].Title)
	assert.False(t, tasks[0].Done)
	assert.Equal(t, "Done", tasks[1].Title)
	assert.True(t, tasks[1].Done, "as the list of completed tasks has it")
}

// What Todoist names twice is taken once, and a reminder that can't be read
// fails the import.
func TestCriaSharedTwice(t *testing.T) {
	criaQuiet(t)
	criaBrought(t)
	criaArchived(t)
	old := criaProjectsHere
	here := map[string]int64{}
	criaProjectsHere = func(_ []string, _ *user.User, _ string) (map[string]int64, map[string]bool, error) {
		return here, map[string]bool{}, nil
	}
	t.Cleanup(func() { criaProjectsHere = old })
	const twice = `{"user": {"id": "u1"},
		"projects": [{"id": "p", "name": "P", "shared": true}, {"id": "p", "name": "P", "shared": true}],
		"items": [{"id": "i", "project_id": "p", "content": "T", "responsible_uid": "u1"}],
		"reminders": [{"id": "r", "item_id": "i", "notify_uid": "u1", "due": {"date": "not a date"}}],
		"collaborator_states": [{"project_id": "p", "user_id": "u1", "state": "active"}]}`

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(twice), answer))
	answer.Reminders = nil
	require.NoError(t, answer.criaBefore(&user.User{ID: 7}, criaToken, new(int64)))
	_, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	require.Len(t, answer.cria.plan.New, 1, "one project to remember")
	assert.Equal(t, 1, answer.cria.counts.shared, "and one counted")
	assert.Len(t, answer.cria.plan.New[0].Tasks, 1)

	// The project is here: the reminder is this import's to read.
	here["p"] = 42
	answer = &sync{}
	require.NoError(t, json.Unmarshal([]byte(twice), answer))
	err = answer.criaBefore(&user.User{ID: 7}, criaToken, new(int64))
	require.ErrorContains(t, err, "reminder r")
}

// Upstream's own conversion, and an import nothing is shared in, go on as
// before.
func TestCriaSharedNothing(t *testing.T) {
	criaQuiet(t)
	old := criaProjectsHere
	criaProjectsHere = func(_ []string, _ *user.User, _ string) (map[string]int64, map[string]bool, error) {
		t.Error("nothing is looked up for an import nothing is shared in")
		return map[string]int64{}, map[string]bool{}, nil
	}
	t.Cleanup(func() { criaProjectsHere = old })

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{"projects": [{"id": "own", "name": "Own"}], "items": [{"id": "i1", "project_id": "own", "content": "Private"}]}`), answer))
	require.NoError(t, answer.criaBefore(&user.User{ID: 7}, criaToken, new(int64)))
	_, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	assert.Empty(t, answer.cria.plan.New)
	assert.Empty(t, answer.cria.plan.Here)

	// Without Cria's part, as in upstream's tests.
	plain := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{"projects": [{"id": "p", "name": "P", "shared": true}], "items": [{"id": "i", "project_id": "p", "content": "T"}]}`), plain))
	_, err = convertTodoistToVikunja(plain, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	assert.Nil(t, plain.criaAfter(nil))
}

// A task of a shared project that is here which no import brought stays
// in what upstream converts, with its comments and its reminders, and is
// given to the project that is here to be created in it.
func TestCriaSharedLate(t *testing.T) {
	criaQuiet(t)
	criaBrought(t, "known", "done-known")
	criaArchived(t)
	old := criaProjectsHere
	criaProjectsHere = func([]string, *user.User, string) (map[string]int64, map[string]bool, error) {
		return map[string]int64{"p": 42}, nil, nil
	}
	t.Cleanup(func() { criaProjectsHere = old })
	var fetched []string
	criaAnswers(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/tasks/completed" && r.URL.Query().Get("offset") == "0":
			_, _ = w.Write([]byte(`{"items": [
				{"id": "e1", "task_id": "done-known", "project_id": "p", "completed_at": "2029-01-03T00:00:00Z"},
				{"id": "e2", "task_id": "done-late", "project_id": "p", "completed_at": "2029-01-02T00:00:00Z"}
			]}`))
		case r.URL.Path == "/api/v1/tasks/completed":
			_, _ = w.Write([]byte(`{"items": []}`))
		case r.URL.Path == "/api/v1/tasks/done-late":
			fetched = append(fetched, "done-late")
			_, _ = w.Write([]byte(`{"id": "done-late", "project_id": "p", "content": "Finished by this person", "checked": true, "parent_id": "late"}`))
		default:
			t.Errorf("asked for %s", r.URL.Path)
		}
	})

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{
		"user": {"id": "u2"},
		"projects": [{"id": "p", "name": "List", "shared": true}],
		"sections": [{"id": "s", "project_id": "p", "name": "Section"}],
		"items": [
			{"id": "known", "project_id": "p", "content": "Known", "labels": ["mine"]},
			{"id": "late", "project_id": "p", "section_id": "s", "content": "Added since", "responsible_uid": "u2", "labels": ["mine"], "due": {"date": "2030-01-17T16:40:00"}}
		],
		"notes": [{"id": "n1", "item_id": "known", "content": "Of the known one"}, {"id": "n2", "item_id": "late", "content": "Of the late one", "file_attachment": {"file_name": "a.txt", "file_url": "https://files.example.com/a.txt"}}],
		"reminders": [
			{"id": "r1", "item_id": "known", "type": "relative", "minute_offset": 30},
			{"id": "r2", "item_id": "late", "type": "relative", "minute_offset": 30}
		]
	}`), answer))
	count := int64(0)
	require.NoError(t, answer.criaBefore(&user.User{ID: 7}, criaToken, &count))

	assert.Equal(t, []string{"done-late"}, fetched, "what an import brought is not asked for")
	assert.Empty(t, answer.Projects, "the project is here")
	require.Len(t, answer.Items, 2)
	assert.Equal(t, "late", answer.Items[0].ID)
	assert.Equal(t, "done-late", answer.Items[1].ID)
	require.Len(t, answer.Notes, 1)
	assert.Equal(t, "late", answer.Notes[0].ItemID)
	assert.Nil(t, answer.Notes[0].FileAttachment, "no file is downloaded for a task whose files are not brought")
	assert.Equal(t, 1, answer.cria.counts.unasked)

	converted, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	for _, list := range converted {
		assert.Empty(t, list.Tasks, "upstream puts them in no project")
	}
	require.Len(t, answer.cria.plan.Here, 1)
	list := answer.cria.plan.Here[0]
	assert.Equal(t, int64(42), list.LocalID)
	require.Len(t, list.Tasks, 3)
	assert.Equal(t, "known", list.Tasks[0].ID)
	assert.Nil(t, list.Tasks[0].New)
	assert.Len(t, list.Tasks[0].Labels, 1, "the known task's side is added as before")

	late, done := list.Tasks[1], list.Tasks[2]
	assert.Equal(t, "late", late.ID)
	assert.Equal(t, "u2", late.Responsible)
	require.NotNil(t, late.New)
	assert.Equal(t, "Added since", late.New.Title)
	assert.Zero(t, late.New.BucketID, "the project's sections are not brought again")
	require.Len(t, late.New.Labels, 1)
	assert.Equal(t, "mine", late.New.Labels[0].Title)
	assert.Len(t, late.New.Reminders, 1, "with its reminder")
	require.NotNil(t, done.New)
	assert.True(t, done.New.Done)
	assert.Same(t, done.New, late.New.RelatedTasks[models.RelationKindSubtask][0], "and its subtask")
	assert.Equal(t, 2, answer.cria.counts.created)
	// Its schedule and its comment are saved with the tasks the import creates.
	require.Len(t, answer.cria.plan.Dated, 1)
	assert.Same(t, late.New, answer.cria.plan.Dated[0].Task)
	require.Len(t, answer.cria.plan.Comments, 1)
	assert.Same(t, late.New, answer.cria.plan.Comments[0].Task)
}

// A shared project that is archived here takes no writing: the tasks of it
// that no import brought come as a list of the person's own, archived
// too. Where there is none, no list comes.
func TestCriaSharedLateArchived(t *testing.T) {
	criaQuiet(t)
	old := criaProjectsHere
	criaProjectsHere = func([]string, *user.User, string) (map[string]int64, map[string]bool, error) {
		return map[string]int64{"p": 42, "q": 43}, nil, nil
	}
	t.Cleanup(func() { criaProjectsHere = old })
	criaAnswers(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"items": []}`))
	})
	criaBrought(t, "known", "other")
	criaArchived(t, 42, 43)

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{
		"user": {"id": "u2"},
		"projects": [{"id": "p", "name": "Old list", "shared": true}, {"id": "p", "name": "Old list", "shared": true}, {"id": "q", "name": "Other old list", "shared": true}],
		"items": [
			{"id": "known", "project_id": "p", "content": "Known"},
			{"id": "late", "project_id": "p", "section_id": "s", "content": "Added since", "checked": true},
			{"id": "other", "project_id": "q", "content": "Known too"}
		],
		"sections": [{"id": "s", "project_id": "p", "name": "Section"}, {"id": "t", "project_id": "q", "name": "Of the other"}],
		"notes": [{"id": "n", "item_id": "late", "content": "With a file", "file_attachment": {"file_name": "a.txt", "file_url": "https://files.example.com/a.txt"}}]
	}`), answer))
	require.NoError(t, answer.criaBefore(&user.User{ID: 7}, criaToken, new(int64)))

	require.Len(t, answer.Projects, 1, "once, and not the one without such a task")
	assert.Equal(t, "p", answer.Projects[0].ID)
	assert.True(t, answer.Projects[0].IsArchived)
	require.Len(t, answer.Items, 1)
	assert.NotNil(t, answer.Notes[0].FileAttachment, "its files come, as of any task upstream creates")

	// No file is fetched in this test.
	answer.Notes[0].FileAttachment = nil
	converted, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	var own *models.ProjectWithTasksAndBuckets
	for _, list := range converted {
		if list.Title == "Old list" {
			own = list
		}
	}
	require.NotNil(t, own)
	assert.True(t, own.IsArchived)
	require.Len(t, own.Tasks, 1)
	assert.Equal(t, "Added since", own.Tasks[0].Title)
	require.Len(t, own.Buckets, 1, "with its sections")
	assert.Equal(t, "Section", own.Buckets[0].Title)
	assert.Equal(t, own.Buckets[0].ID, own.Tasks[0].BucketID)
	assert.Empty(t, answer.cria.plan.New, "it is not shared: the one that is here is")
	require.Len(t, answer.cria.plan.Here, 2)
	require.Len(t, answer.cria.plan.Here[0].Tasks, 1)
	assert.Equal(t, "known", answer.cria.plan.Here[0].Tasks[0].ID)
	assert.Zero(t, answer.cria.counts.created)
}
