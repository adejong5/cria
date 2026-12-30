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

package google

import (
	"context"
	"io"
	"time"
)

// Seal and Open are seal and open.
func Seal(userID int64, plain string) (string, error)  { return seal(userID, plain) }
func Open(userID int64, sealed string) (string, error) { return open(userID, sealed) }

// StateFor signs a linking state as Begin does, with the given end.
func StateFor(userID int64, expires time.Time, browserKey string) (string, error) {
	return signState(&linkState{UserID: userID, Nonce: "nonce", Expires: expires.Unix(), Browser: hashOf(browserKey)})
}

// AppStateFor signs the state of a linking the Android app began, with the
// given end.
func AppStateFor(userID int64, expires time.Time, key string) (string, error) {
	return signState(&linkState{UserID: userID, Nonce: "nonce", Expires: expires.Unix(), Browser: hashOf(key), App: true})
}

// ReasonOf is reasonOf.
func ReasonOf(body io.Reader) string { return reasonOf(body) }

// ForgetAccessTokens empties the access tokens kept in memory, as a restart.
func ForgetAccessTokens() { tokens.Clear() }

// Forget is forget: Unlink's last step, for the link with this sealed token.
func Forget(userID int64, sealed string) error { return forget(userID, sealed) }

// Expire is expire: what a refused refresh does to the link with this sealed
// token.
func Expire(userID int64, sealed string) (bool, error) { return expire(userID, sealed) }

// ForgetEvents empties the events kept in memory, as when their time is up.
func ForgetEvents() { clearEvents() }

// ReadsRunning is how many reads of events the user has running at Google.
func ReadsRunning(userID int64) int {
	eventsState.Lock()
	defer eventsState.Unlock()
	return eventsState.atGoogle[userID]
}

// EventsMemory is the rough size of the answers in memory, and how many
// users have a current epoch.
func EventsMemory() (bytes, epochs int) {
	eventsState.Lock()
	defer eventsState.Unlock()
	return eventsState.bytes, len(eventsState.epochs)
}

// Limits of the cache.
const (
	MaxEventID           = maxEventID
	MaxCachedAnswerBytes = maxCachedAnswerBytes
	MaxCachedUserBytes   = maxCachedUserBytes
)

// CalendarsAtOnce is calendarsAtOnce.
const CalendarsAtOnce = calendarsAtOnce

// MaxReadsPerUser is maxReadsPerUser.
const MaxReadsPerUser = maxReadsPerUser

// SetReadsPerMinute changes how many reads one user may start at Google in
// a minute, and returns the way back.
func SetReadsPerMinute(n int) (restore func()) {
	old := readsPerMinute
	readsPerMinute = n
	return func() { readsPerMinute = old }
}

// SetMaxKept changes how many users' budgets and calendar lists are kept in
// memory, and returns the way back.
func SetMaxKept(budgets, lists int) (restore func()) {
	oldBudgets, oldLists := maxKeptBudgets, maxKeptLists
	maxKeptBudgets, maxKeptLists = budgets, lists
	return func() { maxKeptBudgets, maxKeptLists = oldBudgets, oldLists }
}

// Kept is how many users' budgets and calendar lists are in memory.
func Kept() (budgets, lists int) {
	eventsState.Lock()
	defer eventsState.Unlock()
	return len(eventsState.budgets), len(eventsState.lists)
}

// SpendRead is spendRead at a time of the test's.
func SpendRead(userID int64, now time.Time) bool {
	eventsState.Lock()
	defer eventsState.Unlock()
	return spendRead(userID, now)
}

// PanicInReads makes every read of events panic, and returns the way back.
func PanicInReads() (restore func()) {
	readEventsFn = func(context.Context, int64, *epoch, time.Time, time.Time) (*Events, error) {
		panic("a read that panics")
	}
	return func() { readEventsFn = readEvents }
}

// SetMaxEvents changes how many events one answer holds, and returns the
// way back.
func SetMaxEvents(n int) (restore func()) {
	old := maxEvents
	maxEvents = n
	return func() { maxEvents = old }
}

// MaxEventText is maxEventText.
const MaxEventText = maxEventText
