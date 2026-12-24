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

package ask

import (
	"context"
	"encoding/json"
	"time"

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"
)

// Room is how much the tools may give for a question of a size.
func Room(said int) int { return room(said) }

// QuestionWith is Question with what a test changes about it: how much
// the tools give at most (0: what there is room for), and who is told of
// every tool call the model makes.
func QuestionWith(ctx context.Context, asked Asked, mostGiven int, looked func(name, arguments string)) (*Answer, error) {
	return question(ctx, asked, options{mostGiven: mostGiven, looked: looked})
}

// NameOf is the name of someone who gave themselves this one, as the model is told it.
func NameOf(name string) string { return nameOf(&user.User{Name: name}) }

// QuestionFew is Question with the model told of no more than so many
// people, of no more than so many lists.
func QuestionFew(ctx context.Context, asked Asked, people, lists int) (*Answer, error) {
	return question(ctx, asked, options{mostPeople: people, mostLists: lists})
}

// QuestionCounting is Question with a search that reads no more than so
// many tasks to count them by something, and gives no more than so many counts.
func QuestionCounting(ctx context.Context, asked Asked, counted, groups int) (*Answer, error) {
	return question(ctx, asked, options{mostCounted: counted, mostGroups: groups})
}

// QuestionSoon is Question with the model given less time for a turn,
// and fewer tokens to write in one (0: what a turn has), and with who is
// told of every tool call: for a real model that others wait for too.
func QuestionSoon(ctx context.Context, asked Asked, turn time.Duration, tokens int, looked func(name, arguments string)) (*Answer, error) {
	return question(ctx, asked, options{turnTime: turn, mostTokens: tokens, looked: looked})
}

// Offered is how long what the model is told of its tools is, for someone
// with these lists and labels, and the lists it is told of.
func Offered(lists []*models.Project, labels []*models.Label) (size int, told []string) {
	offered := tools(&has{lists: lists, labels: labels})
	described, err := json.Marshal(offered)
	if err != nil {
		panic(err)
	}
	parameters, _ := offered[0].Parameters.(map[string]any)
	properties, _ := parameters["properties"].(map[string]any)
	list, _ := properties["list"].(map[string]any)
	told, _ = list["enum"].([]string)
	return len(described), told
}
