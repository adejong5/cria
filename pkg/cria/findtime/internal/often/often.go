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

// Package often counts how often a person has times found, so that it
// isn't too often. It is apart from findtime for its tests' sake, and
// those of the packages that find times through it: they ask often, all
// at one made-up minute, and start the count over (findtimetest, which
// does so in a test and nowhere else). A server never has a reason to.
package often

import (
	"sync"
	"time"
)

const (
	// Max is how often a person may have times found in Window: more than
	// someone planning their tasks asks, and too few to map out what
	// another person's days are like by asking again and again.
	Max    = 20
	Window = 10 * time.Minute
)

// asks are the times each person last had times found at.
var asks = struct {
	sync.Mutex
	at map[int64][]time.Time
	// swept is when those who haven't asked in a while were last let go of.
	swept time.Time
}{at: map[int64][]time.Time{}}

// Asked counts a person's asking now, and says whether it is one too
// many. It is kept in memory: a server that starts again forgets.
func Asked(userID int64, now time.Time) (tooOften bool) {
	asks.Lock()
	defer asks.Unlock()
	recent := asks.at[userID][:0]
	for _, at := range asks.at[userID] {
		if now.Sub(at) < Window {
			recent = append(recent, at)
		}
	}
	if len(recent) >= Max {
		asks.at[userID] = recent
		return true
	}
	asks.at[userID] = append(recent, now)
	// Those who haven't asked in a while are not kept: looked for once in a while, not at every asking.
	if now.Sub(asks.swept) >= Window {
		asks.swept = now
		for id, times := range asks.at {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= Window {
				delete(asks.at, id)
			}
		}
	}
	return false
}

// Forget forgets how often anyone had times found.
func Forget() {
	asks.Lock()
	defer asks.Unlock()
	asks.at = map[int64][]time.Time{}
}
