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

import "context"

// Room is how much the tools may give for a question of a size.
func Room(said int) int { return room(said) }

// QuestionWith is Question with what a test changes about it: how much
// the tools give at most (0: what there is room for), and who is told of
// every tool call the model makes.
func QuestionWith(ctx context.Context, asked Asked, mostGiven int, looked func(name, arguments string)) (*Answer, error) {
	return question(ctx, asked, options{mostGiven: mostGiven, looked: looked})
}
