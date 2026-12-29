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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A task that repeats is among the completed ones for every time it was
// done, and is open: it comes over open, and once.
func TestCriaListed(t *testing.T) {
	const answered = `{"user": {"id": "u1"},
		"projects": [{"id": "p", "name": "P"}],
		"items": [
			{"id": "repeats", "project_id": "p", "content": "Water the plants", "due": {"date": "2030-01-07", "string": "every week", "lang": "en", "is_recurring": true}},
			{"id": "reopened", "project_id": "p", "content": "Paint the fence"},
			{"id": "checked", "project_id": "p", "content": "Buy paint", "checked": true}
		]}`
	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(answered), answer))
	last := time.Date(2029, time.December, 31, 9, 0, 0, 0, time.UTC)
	done := map[string]*doneItem{}

	// Newest first, as upstream reads them.
	for _, completion := range []*doneItem{
		{TaskID: "repeats", ProjectID: "p", CompletedDate: last},
		{TaskID: "repeats", ProjectID: "p", CompletedDate: last.AddDate(0, 0, -7)},
		{TaskID: "reopened", ProjectID: "p", CompletedDate: last},
		{TaskID: "checked", ProjectID: "p", CompletedDate: last},
		{TaskID: "checked", ProjectID: "p", CompletedDate: last.AddDate(0, 0, -1)},
	} {
		assert.True(t, answer.criaListed(completion, done), "%s is in the answer: not fetched again", completion.TaskID)
	}
	gone := &doneItem{TaskID: "gone", ProjectID: "p", CompletedDate: last}
	assert.False(t, answer.criaListed(gone, done), "what the answer doesn't have is upstream's to fetch")
	// Upstream adds what it fetched to the tasks: the next completion of it is upstream's too.
	done["gone"] = gone
	answer.Items = append(answer.Items, &item{ID: "gone", ProjectID: "p", Content: "Mow the lawn", Checked: true})
	assert.False(t, answer.criaListed(gone, done))

	require.Len(t, done, 2, "only what is checked, and what upstream fetched, is done")
	assert.Equal(t, last, done["checked"].CompletedDate, "when it was last done")

	converted, err := convertTodoistToVikunja(answer, done, nil, "")
	require.NoError(t, err)
	// Under upstream's parent for everything that is imported.
	require.Len(t, converted, 2)
	tasks := converted[1].Tasks
	require.Len(t, tasks, 4, "each task once")
	isDone := map[string]bool{}
	for _, task := range tasks {
		isDone[task.Title] = task.Done
	}
	assert.Equal(t, map[string]bool{"Water the plants": false, "Paint the fence": false, "Buy paint": true, "Mow the lawn": true}, isDone)
}
