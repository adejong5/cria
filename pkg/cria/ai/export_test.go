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
package ai

// OnTurn calls a function when a question's turn begins and when it ends,
// and returns the way back.
func OnTurn(fn func(begins bool)) (restore func()) {
	onTurn = fn
	return func() { onTurn = nil }
}

// HoldTurn takes the turn, as a question that doesn't end, and returns what
// gives it back.
func HoldTurn() (release func()) {
	turn <- struct{}{}
	return func() { <-turn }
}
