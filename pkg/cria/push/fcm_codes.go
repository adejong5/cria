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
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/modules/keyvalue"
)

// The codes that show a phone to be in a user's hands (SubscribeDevice,
// ConfirmDevice in fcm.go): what is kept for one that is awaited, and how
// many may be asked for.

const (
	// A code is good for this long: the message is waited for by an app
	// that is running.
	confirmFor = 10 * time.Minute
	// ConfirmEvery is how often one user may ask for a code. Each one makes
	// the server send a message through Firebase.
	ConfirmEvery = 10 * time.Second
	// How many codes one user may have sent to one phone while a code is
	// good. An app needs one.
	codesOfOneUser = 3
)

// How many codes all users together may have sent to one phone while a code
// is good: what keeps many accounts from sending one phone message after
// message. Above what one user may, so that one account asking for a phone
// that is not theirs does not use up its owner's.
var codesToOnePhone int64 = 20

// awaited is a token a user said is theirs, until the app shows it: one for
// each login session, since each is one installation of the app, kept in
// upstream's key-value store for confirmFor.
type awaited struct {
	TokenHash string
	CodeHash  string
	Label     string
}

func awaitedKey(userID int64, sessionID string) string {
	return "cria_push_confirm_" + strconv.FormatInt(userID, 10) + "_" + sessionID
}

// askedKey is there for ConfirmEvery after a user was sent a code, on
// whichever of their devices.
func askedKey(userID int64) string {
	return "cria_push_confirm_asked_" + strconv.FormatInt(userID, 10)
}

// sentToKey counts the codes sent to a token while a code is good: those
// one user asked for, and with userID 0 those of everyone.
func sentToKey(tokenHash string, userID int64) string {
	key := "cria_push_confirm_asked_token_" + tokenHash
	if userID != 0 {
		key += "_" + strconv.FormatInt(userID, 10)
	}
	return key
}

// codeNotSent undoes awaitCode for a code that never reached the phone:
// nothing waits for it, and it counts against no phone. The user's own
// wait of ConfirmEvery stays: it is what keeps a request that fails from
// being sent to Firebase over and over.
func codeNotSent(userID int64, sessionID, tokenHash string) {
	_ = keyvalue.Del(awaitedKey(userID, sessionID))
	takeBack([]codeLimit{
		{sentToKey(tokenHash, userID), codesOfOneUser, confirmFor},
		{sentToKey(tokenHash, 0), codesToOnePhone, confirmFor},
	})
}

// A limit on codes: how many may be counted under key within the time.
type codeLimit struct {
	key    string
	most   int64
	within time.Duration
}

// awaitCode makes the code the user's app is to send back for the token,
// and keeps what it is checked against. Kept before the code is sent: the
// app may answer at once.
//
// Refused when the user was sent a code a moment ago, or had several sent
// to this phone, or the phone was sent many by whoever: each code is a
// message through Firebase to a phone that may be someone else's. What one
// user asks for counts against that user first, so that asking for a phone
// does not keep its owner from subscribing it.
func awaitCode(userID int64, sessionID, tokenHash, label string) (code string, err error) {
	limits := []codeLimit{
		{askedKey(userID), 1, ConfirmEvery},
		{sentToKey(tokenHash, userID), codesOfOneUser, confirmFor},
		{sentToKey(tokenHash, 0), codesToOnePhone, confirmFor},
	}
	// Looked at first, all of them: a request that is refused counts
	// against nothing, the user's own allowance included.
	for _, limit := range limits {
		count, _, err := keyvalue.GetInt64(limit.key)
		if err != nil {
			return "", err
		}
		if count >= limit.most {
			return "", &ErrConfirmTooSoon{}
		}
	}
	// Then counted and checked in one step each, in the store itself: it
	// may be one that several instances of the server share, and two
	// requests at the same moment both got past the look above.
	for i, limit := range limits {
		count, err := keyvalue.IncrByWithTTL(limit.key, 1, limit.within)
		if err != nil {
			takeBack(limits[:i])
			return "", err
		}
		if count > limit.most {
			// Refused after all: what this request counted is taken back.
			takeBack(limits[:i+1])
			return "", &ErrConfirmTooSoon{}
		}
	}
	// From here on a failure means no code: what was counted is taken back.
	defer func() {
		if err != nil {
			takeBack(limits)
		}
	}()
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	code = hex.EncodeToString(random)
	return code, keyvalue.PutWithTTL(awaitedKey(userID, sessionID), awaited{
		TokenHash: tokenHash,
		CodeHash:  sha256Hex(code),
		Label:     label,
	}, confirmFor)
}

// takeBack lowers the counts a request raised that got no code after all.
func takeBack(limits []codeLimit) {
	for _, counted := range limits {
		// Only from a count that is still there: one that has run out
		// meanwhile would begin anew below nothing, and allow one more.
		count, exists, err := keyvalue.GetInt64(counted.key)
		if err == nil && exists && count > 0 {
			count, err = keyvalue.IncrByWithTTL(counted.key, -1, counted.within)
			// The store has no one step that lowers a count only while it
			// is there. One that ran out between the look and the lowering
			// is below nothing now, and is removed: as it was, run out.
			if err == nil && count < 0 {
				err = keyvalue.Del(counted.key)
			}
		}
		if err != nil {
			log.Warningf("[Cria push] A count of codes could not be taken back: %s", err)
		}
	}
}
