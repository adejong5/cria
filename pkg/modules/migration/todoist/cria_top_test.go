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

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The lists come where they were in Todoist, in its order, and not under
// a project of the import's own.
func TestCriaTopLevel(t *testing.T) {
	criaQuiet(t)
	answer := &sync{}
	require.NoError(t, json.Unmarshal([]byte(`{
		"user": {"id": "top-level"},
		"projects": [
			{"id": "c", "name": "Third", "child_order": 3},
			{"id": "b2", "name": "Second, under", "parent_id": "b", "child_order": 2},
			{"id": "inbox", "name": "Inbox", "child_order": 0, "inbox_project": true},
			{"id": "b", "name": "Second", "child_order": 2},
			{"id": "b1", "name": "First, under", "parent_id": "b", "child_order": 1},
			{"id": "b1a", "name": "Under that", "parent_id": "b1", "child_order": 1},
			{"id": "lost", "name": "Under one that is not here", "parent_id": "nowhere", "child_order": 4},
			{"id": "open", "name": "Shared", "child_order": 6, "is_shared": true},
			{"id": "open1", "name": "Private, under a shared one", "parent_id": "open", "child_order": 1},
			{"id": "open1a", "name": "Under the private one", "parent_id": "open1", "child_order": 1},
			{"id": "b3", "name": "Shared, under a private one", "parent_id": "b", "child_order": 3, "is_shared": true},
			{"id": "b4", "name": "Shared as documented, under a private one", "parent_id": "b", "child_order": 4, "shared": true},
			{"id": "b5", "name": "With two people in it, under a private one", "parent_id": "b", "child_order": 5},
			{"id": "b5a", "name": "Private, under the one with two people", "parent_id": "b5", "child_order": 1},
			{"id": "z", "name": "Under the round", "parent_id": "x", "child_order": 2},
			{"id": "x", "name": "Round", "parent_id": "y", "child_order": 5},
			{"id": "y", "name": "And round", "parent_id": "x", "child_order": 1},
			{"id": "c", "name": "Third again", "child_order": 0}
		],
		"collaborator_states": [
			{"project_id": "b5", "user_id": "top-level", "state": "active"},
			{"project_id": "b5", "user_id": "another", "state": "active"}
		],
		"items": [
			{"id": "i", "project_id": "inbox", "content": "In the inbox"},
			{"id": "j", "project_id": "c", "content": "In the one that is named twice"}
		]
	}`), answer))
	require.NoError(t, answer.criaBefore(&user.User{ID: 7}, criaToken, new(int64)))
	converted, err := convertTodoistToVikunja(answer, map[string]*doneItem{}, nil, "")
	require.NoError(t, err)
	// As upstream leaves them: all under its own project.
	require.Equal(t, "Migrated from todoist", converted[0].Title)

	placed := answer.criaTopLevel(converted)
	byID := map[int64]*models.ProjectWithTasksAndBuckets{}
	for _, list := range converted {
		byID[list.ID] = list
	}
	var got []string
	for _, list := range placed {
		line := list.Title
		if list.ParentProjectID != nil {
			line += " < " + byID[*list.ParentProjectID].Title
		}
		got = append(got, line)
	}
	assert.Equal(t, []string{
		"Inbox",
		"Second",
		"First, under < Second",
		"Under that < First, under",
		"Second, under < Second",
		"Third",
		// A shared one is at the top, wherever it was.
		"Shared",
		// After the ones that were at the top in Todoist, those that were not, by their place where they were:
		// what was under a shared one, with what is under it,
		"Private, under a shared one",
		"Under the private one < Private, under a shared one",
		"Private, under the one with two people",
		// a shared one that was under another, whichever way it is shared (Todoist's two names for it, or two people in it),
		"Shared, under a private one",
		// one whose parent is not converted,
		"Under one that is not here",
		"Shared as documented, under a private one",
		"With two people in it, under a private one",
		// and one of two that are under each other, with the other under it.
		"Round",
		"And round < Round",
		// What is under one of them is no part of their round, and stays there.
		"Under the round < Round",
	}, got)
	// What Todoist names twice comes once, as it is named first, with what is in it.
	for _, list := range placed {
		if list.Title == "Third" {
			assert.Len(t, list.Tasks, 1)
		}
	}
	require.NotNil(t, answer.cria.plan.Inbox)
	assert.Equal(t, "Inbox", answer.cria.plan.Inbox.Title)

	// An import Cria does nothing with is left as upstream made it.
	plain := &sync{}
	assert.Equal(t, converted, plain.criaTopLevel(converted))
}
