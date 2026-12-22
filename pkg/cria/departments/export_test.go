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
package departments

import (
	"context"
	"time"

	"code.vikunja.io/api/pkg/cria/ai"
)

// KeepGuesses changes how many guesses are kept, and returns the way back.
func KeepGuesses(n int) (restore func()) {
	old := maxGuesses
	maxGuesses = n
	return func() { maxGuesses = old }
}

// Guess asks the model once, as the server itself: without the keeping and
// the sharing of GuessOnce, which is what the routes call.
func Guess(ctx context.Context, all []*Department, title string) (*Department, error) {
	item, ok := askable(all, title)
	if !ok {
		return nil, nil
	}
	return ask(ctx, all, title, item, ai.Request{})
}

// SetClock has guesses kept by another clock, and returns the way back.
func SetClock(now func() time.Time) (restore func()) {
	old := clock
	clock = now
	return func() { clock = old }
}
