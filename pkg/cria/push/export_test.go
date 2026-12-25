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

	"code.vikunja.io/api/pkg/modules/keyvalue"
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

// AllowConfirm lets everyone ask for a code again at once, for any token.
func AllowConfirm() {
	_ = keyvalue.DelPrefix("cria_push_confirm_asked_")
}

// TenSecondsLater lets the user ask for a code again, as when ConfirmEvery
// has passed: what was sent to each phone is still counted.
func TenSecondsLater(userID int64) {
	_ = keyvalue.Del(askedKey(userID))
}

// CodesToOnePhone sets how many codes all users together may have sent to
// one phone, and returns the way back.
func CodesToOnePhone(most int64) (restore func()) {
	old := codesToOnePhone
	codesToOnePhone = most
	return func() { codesToOnePhone = old }
}

// CodeNotSent is codeNotSent for the token as the app gives it, and
// CodesCounted what is counted for the user and the token afterwards.
func CodeNotSent(userID int64, sessionID, token string) {
	codeNotSent(userID, sessionID, fcmTokenHash(token))
}

func CodesCounted(userID int64, token string) (count int64, exists bool) {
	count, exists, _ = keyvalue.GetInt64(sentToKey(fcmTokenHash(token), userID))
	return count, exists
}
