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
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/imported"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This package's tests have no database: nobody has a zone of their own
// here, unless a test says so.
func init() {
	criaOwnZone = func(*user.User) (string, error) { return "", nil }
}

// criaDatedAnswer is an account in Chicago with tasks due each way Todoist
// has, repeats, reminders and notes.
const criaDatedAnswer = `{
	"user": {"id": "u1", "tz_info": {"timezone": "America/Chicago"}},
	"collaborators": [{"id": "u2", "full_name": " Robin <Example> "}],
	"projects": [{"id": "p", "name": "List"}],
	"items": [
		{"id": "day", "project_id": "p", "content": "On a day", "due": {"date": "2026-01-17"}},
		{"id": "clock", "project_id": "p", "content": "On the clock", "due": {"date": "2026-01-17T16:40:00.000000"}},
		{"id": "fixed", "project_id": "p", "content": "In a zone", "due": {"date": "2026-01-17T15:40:00.000000Z", "timezone": "Europe/Madrid"}},
		{"id": "none", "project_id": "p", "content": "Whenever"},
		{"id": "weekly", "project_id": "p", "content": "Bins", "due": {"date": "2026-01-19", "is_recurring": true, "string": "every monday", "lang": "en"}},
		{"id": "simple", "project_id": "p", "content": "Water", "due": {"date": "2026-01-17T08:00:00", "is_recurring": true, "string": "every! 3 days at 8am", "lang": "en"}},
		{"id": "odd", "project_id": "p", "content": "Odd", "description": "As it was", "due": {"date": "2026-01-17", "is_recurring": true, "string": "every 3 <workdays>", "lang": "en"}},
		{"id": "partly", "project_id": "p", "content": "Partly", "due": {"date": "2026-01-17T09:00:00", "is_recurring": true, "string": "every day at 9 until 1 May", "lang": "en"}},
		{"id": "foreign", "project_id": "p", "content": "Fremd", "due": {"date": "2026-01-17", "is_recurring": true, "string": "jeden Tag", "lang": "de"}},
		{"id": "part", "project_id": "p", "content": "Part", "parent_id": "clock", "due": {"date": "2026-01-18T09:00:00"}}
	],
	"reminders": [
		{"id": "r1", "item_id": "clock", "type": "relative", "minute_offset": 30},
		{"id": "r2", "item_id": "clock", "type": "absolute", "minute_offset": 180, "due": {"date": "2026-01-17T07:00:00"}},
		{"id": "r3", "item_id": "day", "type": "relative", "minute_offset": 30},
		{"id": "r4", "item_id": "day", "type": "location"},
		{"id": "r5", "item_id": "part", "type": "relative", "minute_offset": 5},
		{"id": "r6", "item_id": "clock", "type": "relative", "minute_offset": 10, "notify_uid": "u2"},
		{"id": "r7", "item_id": "fixed", "type": "relative", "minute_offset": 0}
	],
	"notes": [
		{"id": "n1", "item_id": "clock", "content": "First line\nsecond <b>line</b>\n\nNext paragraph", "posted_uid": "u1", "posted_at": "2025-12-01T10:00:00.000000Z"},
		{"id": "n2", "item_id": "clock", "content": "Theirs", "posted_uid": "u2", "posted_at": "2025-12-02T10:00:00.000000Z"},
		{"id": "n3", "item_id": "clock", "content": "A stranger's", "posted_uid": "u9", "posted_at": "2025-12-03T10:00:00.000000Z"},
		{"id": "n4", "item_id": "part", "content": "On the subtask", "posted_uid": "u1", "posted_at": "2025-12-04T10:00:00.000000Z"},
		{"id": "n5", "item_id": "clock", "content": " \n", "posted_uid": "u1"},
		{"id": "n6", "item_id": "gone", "content": "Of no task", "posted_uid": "u1"}
	]
}`

func TestCriaDates(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	require.NoError(t, err)

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(criaDatedAnswer), answer))
	require.NoError(t, answer.criaBefore(&user.User{ID: 7, Timezone: "Europe/Berlin"}))
	hierarchy, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	plan := answer.cria.plan

	tasks := map[string]*models.Task{}
	for id, task := range answer.cria.all {
		tasks[id] = &task.Task
	}
	schedules := map[*models.Task]*schedule.Schedule{}
	for _, dated := range plan.Dated {
		schedules[dated.Task] = dated.Schedule
	}
	require.Len(t, hierarchy[1].Tasks, 9, "the subtask hangs under its parent")

	t.Run("a day is due all day, in the account's zone", func(t *testing.T) {
		task := tasks["day"]
		assert.True(t, task.DueDate.Equal(time.Date(2026, time.January, 17, 0, 0, 0, 0, chicago)))
		assert.Equal(t, &schedule.Schedule{Timezone: "America/Chicago"}, schedules[task])
	})
	t.Run("a time without a zone is the account's clock", func(t *testing.T) {
		task := tasks["clock"]
		assert.True(t, task.DueDate.Equal(time.Date(2026, time.January, 17, 16, 40, 0, 0, chicago)), "not 16:40 UTC, as upstream reads it")
		assert.Equal(t, &schedule.Schedule{HasTime: true, Timezone: "America/Chicago"}, schedules[task])
	})
	t.Run("a moment in a zone keeps the zone", func(t *testing.T) {
		task := tasks["fixed"]
		assert.True(t, task.DueDate.Equal(time.Date(2026, time.January, 17, 15, 40, 0, 0, time.UTC)))
		assert.Equal(t, &schedule.Schedule{HasTime: true, Timezone: "Europe/Madrid"}, schedules[task])
	})
	t.Run("a task that isn't due has no schedule", func(t *testing.T) {
		assert.True(t, tasks["none"].DueDate.IsZero())
		assert.NotContains(t, schedules, tasks["none"])
	})
	t.Run("a repeat becomes a rule", func(t *testing.T) {
		assert.Equal(t, &schedule.Schedule{Timezone: "America/Chicago", Rule: "FREQ=WEEKLY;BYDAY=MO"}, schedules[tasks["weekly"]])

		task := tasks["simple"]
		assert.Zero(t, task.RepeatAfter, "the rule repeats it, not upstream's interval as well")
		assert.Equal(t, &schedule.Schedule{HasTime: true, Timezone: "America/Chicago", Rule: "FREQ=DAILY;INTERVAL=3", RepeatFrom: schedule.RepeatFromCompletion}, schedules[task])
	})
	t.Run("a repeat there is no rule for is noted on the task", func(t *testing.T) {
		task := tasks["odd"]
		assert.Equal(t, `As it was<p>Repeated in Todoist: &#34;every 3 &lt;workdays&gt;&#34;. Cria has no rule for that, so the task doesn&#39;t repeat here.</p>`, task.Description)
		assert.Equal(t, &schedule.Schedule{Timezone: "America/Chicago"}, schedules[task])
		assert.Contains(t, tasks["foreign"].Description, "jeden Tag")
		// Upstream reads the start of these words as a repeat of its own.
		assert.Zero(t, tasks["partly"].RepeatAfter)
		assert.Contains(t, tasks["partly"].Description, "every day at 9 until 1 May")
		assert.Empty(t, schedules[tasks["partly"]].Rule)
		assert.Equal(t, criaCounts{timed: 5, rules: 2, unread: 3, reminders: 4, lost: 2}, answer.cria.counts)
	})
	t.Run("reminders", func(t *testing.T) {
		assert.Empty(t, tasks["day"].Reminders, "none so long before a day, none at a place")

		reminders := tasks["clock"].Reminders
		require.Len(t, reminders, 2, "not someone else's")
		assert.True(t, reminders[0].Reminder.Equal(time.Date(2026, time.January, 17, 16, 10, 0, 0, chicago)))
		assert.Equal(t, int64(-30*60), reminders[0].RelativePeriod)
		assert.Equal(t, models.ReminderRelationDueDate, reminders[0].RelativeTo)
		assert.True(t, reminders[1].Reminder.Equal(time.Date(2026, time.January, 17, 7, 0, 0, 0, chicago)))
		assert.Zero(t, reminders[1].RelativePeriod)

		// When the task is due: still the task's, and moves with it.
		require.Len(t, tasks["fixed"].Reminders, 1)
		assert.True(t, tasks["fixed"].Reminders[0].Reminder.Equal(tasks["fixed"].DueDate))
		assert.Zero(t, tasks["fixed"].Reminders[0].RelativePeriod)
		assert.Equal(t, models.ReminderRelationDueDate, tasks["fixed"].Reminders[0].RelativeTo)

		// Upstream loses a subtask's.
		require.Len(t, tasks["part"].Reminders, 1)
		assert.Equal(t, int64(-5*60), tasks["part"].Reminders[0].RelativePeriod)
	})
	t.Run("notes are comments", func(t *testing.T) {
		assert.Empty(t, tasks["clock"].Description)
		assert.Empty(t, tasks["part"].Description)
		require.Len(t, plan.Comments, 4, "not an empty one, nor one of no task")

		own := plan.Comments[0]
		assert.Same(t, tasks["clock"], own.Task)
		assert.Equal(t, "<p>First line<br>second &lt;b&gt;line&lt;/b&gt;</p><p>Next paragraph</p>", own.Comment.Comment)
		posted := time.Date(2025, time.December, 1, 10, 0, 0, 0, time.UTC)
		assert.True(t, own.Comment.Created.Equal(posted))
		assert.True(t, own.Comment.Updated.Equal(posted))

		assert.Equal(t, "<p>Written by Robin &lt;Example&gt; in Todoist:</p><p>Theirs</p>", plan.Comments[1].Comment.Comment)
		assert.Equal(t, "<p>Written by someone else in Todoist:</p><p>A stranger&#39;s</p>", plan.Comments[2].Comment.Comment)
		// Upstream loses a subtask's.
		assert.Same(t, tasks["part"], plan.Comments[3].Task)
	})
}

// Without a zone from Todoist, the importing person's own here: the one
// their saved account has, not the user the import was handed, who comes
// from a sign-in's token and has none.
func TestCriaZone(t *testing.T) {
	old := criaOwnZone
	t.Cleanup(func() { criaOwnZone = old })
	own := "Europe/Berlin"
	criaOwnZone = func(u *user.User) (string, error) {
		assert.Equal(t, int64(7), u.ID)
		return own, nil
	}

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{"user": {"id": "u1", "tz_info": {"timezone": "Not/AZone"}}}`), answer))
	zone, err := answer.criaZone(&user.User{ID: 7})
	require.NoError(t, err)
	assert.Equal(t, "Europe/Berlin", zone.String())

	own = "Nor/This"
	zone, err = answer.criaZone(&user.User{ID: 7})
	require.NoError(t, err)
	assert.Equal(t, config.GetTimeZone(), zone)

	criaOwnZone = func(*user.User) (string, error) { return "", assert.AnError }
	require.ErrorIs(t, answer.criaBefore(&user.User{ID: 7}), assert.AnError)
}

// The next person's reminders of a task that is here are read the same way.
func TestCriaDatesHere(t *testing.T) {
	old := criaProjectsHere
	criaProjectsHere = func([]string, *user.User, string) (map[string]int64, map[string]bool, error) {
		return map[string]int64{"p": 42}, nil, nil
	}
	t.Cleanup(func() { criaProjectsHere = old })

	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{
		"user": {"id": "u2", "tz_info": {"timezone": "America/Chicago"}},
		"projects": [{"id": "p", "name": "List", "shared": true}],
		"items": [{"id": "i", "project_id": "p", "content": "Known", "due": {"date": "2026-01-17T16:40:00"}}],
		"reminders": [
			{"id": "r1", "item_id": "i", "type": "relative", "minute_offset": 30},
			{"id": "r2", "item_id": "i", "type": "location"}
		]
	}`), answer))
	require.NoError(t, answer.criaBefore(&user.User{ID: 7}))

	chicago, err := time.LoadLocation("America/Chicago")
	require.NoError(t, err)
	require.Len(t, answer.cria.plan.Here, 1)
	known := answer.cria.plan.Here[0].Tasks[0]
	require.Len(t, known.Reminders, 1)
	assert.True(t, known.Reminders[0].At.Equal(time.Date(2026, time.January, 17, 16, 10, 0, 0, chicago)))
	assert.Equal(t, imported.Reminder{At: known.Reminders[0].At, Relative: true, Before: 30 * 60}, known.Reminders[0])
	assert.Equal(t, criaCounts{reminders: 1, lost: 1}, answer.cria.counts, "counted like those of a created task")
}
