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

package duration

// Nearest is nearest, for the tests.
var Nearest = nearest

// The queue's handler and the task hooks, for the tests.
var (
	DoJob     = estimate
	Duplicate = duplicate
	Purge     = purge
)

// FillAgain has Fill run as it does after the server has started.
func FillAgain() { filled.Store(false) }

// FillAtOnce is how many tasks Fill queues in one transaction.
const FillAtOnce = fillAtOnce
