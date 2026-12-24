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

package findtime

import (
	"context"
	"time"

	"code.vikunja.io/api/pkg/cria/findtime/internal/often"
	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/user"
)

// Calendars has people's calendars read by read, and returns the way back.
func Calendars(read func(ctx context.Context, userID int64, from, to time.Time) (*google.Events, error)) (restore func()) {
	old := eventsBetween
	eventsBetween = read
	return func() { eventsBetween = old }
}

// Taken are the stretches hours keep free, as pairs of start and end.
func (h *Hours) Taken(from, to time.Time, zone *time.Location) [][2]time.Time {
	out := [][2]time.Time{}
	for _, each := range h.taken(from, to, zone) {
		out = append(out, [2]time.Time{each.start.UTC(), each.end.UTC()})
	}
	return out
}

// Asking has a time being found for a person, until the func returned is called.
func Asking(userID int64) (done func()) {
	asking.Store(userID, true)
	return func() { asking.Delete(userID) }
}

// ForgetAsks forgets how often anyone had times found.
func ForgetAsks() { often.Forget() }

// MaxAsks is how often a person may have times found in a few minutes.
const MaxAsks = often.Max

// SharesWith says whether hours share their person's time with someone.
func SharesWith(h *Hours, asker *user.User) bool {
	shares, _ := h.sharesWith(asker)
	return shares
}

// BindWith ties a name an owner shares with to who asks, doing between
// after the owner's hours were read and before they are written.
func BindWith(ownerID int64, asker *user.User, between func()) error {
	return bindWith(ownerID, asker, between)
}
