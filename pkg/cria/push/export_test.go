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

package push

import (
	"context"
	"net/http"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/notifications"
	"code.vikunja.io/api/pkg/user"
)

// UseHTTPClient sends pushes with c for the rest of the test.
func UseHTTPClient(t *testing.T, c *http.Client) {
	t.Helper()
	clientMu.Lock()
	old := client
	client = c
	clientMu.Unlock()
	t.Cleanup(func() {
		clientMu.Lock()
		client = old
		clientMu.Unlock()
	})
}

// SweepIsDue makes the next handled notification sweep.
func SweepIsDue() {
	sweepMu.Lock()
	lastSwept = time.Time{}
	sweepMu.Unlock()
}

// LastSwept is when a sweep last worked.
func LastSwept() time.Time {
	sweepMu.Lock()
	defer sweepMu.Unlock()
	return lastSwept
}

func MessageFor(dbn *notifications.DatabaseNotification, u *user.User) *Message {
	return messageFor(dbn, u)
}

// Encode is the message as it is sent.
func Encode(m *Message) ([]byte, error) { return encode(m) }

const MaxPayload = maxPayload

// AllowTest lets every user send a test push again at once.
func AllowTest() {
	testMu.Lock()
	clear(lastTest)
	testMu.Unlock()
}

// OverdueAt is the overdue job at a time of the test's, and how many
// events it dispatched.
func OverdueAt(now time.Time) (int, error) { return overdue(context.Background(), now) }

// OverdueMessage is the push the listener would send for the event, nil
// for none.
func OverdueMessage(event *OverdueEvent) (*Message, error) {
	_, m, err := prepareOverdue(event)
	return m, err
}

// UseFirebaseAt sends the Android app's pushes to the server at base, in
// Firebase's place, for the rest of the test.
func UseFirebaseAt(t *testing.T, base string) {
	t.Helper()
	old := fcmSendURL
	fcmSendURL = base + "/v1/projects/%s/messages:send"
	t.Cleanup(func() { fcmSendURL = old })
}
