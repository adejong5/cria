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

import "code.vikunja.io/api/pkg/cria/ai"

// GiveAtMost changes how much the tools give the model for one question,
// and returns the way back.
func GiveAtMost(characters int) (restore func()) {
	old := maxGiven
	maxGiven = characters
	return func() { maxGiven = old }
}

// Watch has every tool call the model makes told to see, and returns the way back.
func Watch(see func(name, arguments string)) (restore func()) {
	old := called
	called = func(call ai.ToolCall) { see(call.Function.Name, string(call.Function.Arguments)) }
	return func() { called = old }
}

// Room is how much the tools may give for a question of a size.
func Room(said int) int { return room(said) }
