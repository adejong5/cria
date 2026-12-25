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
	"net/http"

	"code.vikunja.io/api/pkg/web"
)

// Cria's error codes start at 90000, clear of upstream's. Push has 90010 on.
const (
	ErrCodeNotConfigured        = 90010
	ErrCodeInvalidSubscription  = 90011
	ErrCodeSubscriptionNotFound = 90012
	ErrCodeEndpointTaken        = 90013
	ErrCodeUnknownType          = 90014
	ErrCodeTestTooSoon          = 90015
	ErrCodeNeedsSession         = 90016
	ErrCodeConfirmTooSoon       = 90017
	ErrCodeFirebaseAway         = 90018
)

// ErrNotConfigured means the server lacks what this kind of push takes:
// VAPID keys for a browser, a Firebase project for the Android app.
type ErrNotConfigured struct{}

func (*ErrNotConfigured) Error() string {
	return "push notifications are not set up on this server"
}

// HTTPError holds the http error description
func (err *ErrNotConfigured) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusServiceUnavailable, Code: ErrCodeNotConfigured, Message: err.Error()}
}

// ErrInvalidSubscription is a subscription the server can't push to.
type ErrInvalidSubscription struct {
	Reason string
}

func (err *ErrInvalidSubscription) Error() string { return "invalid push subscription: " + err.Reason }

// HTTPError holds the http error description
func (err *ErrInvalidSubscription) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeInvalidSubscription, Message: err.Error()}
}

// ErrSubscriptionNotFound is a subscription that doesn't exist or belongs to
// someone else. The two are not told apart.
type ErrSubscriptionNotFound struct{}

func (*ErrSubscriptionNotFound) Error() string { return "this push subscription does not exist" }

// HTTPError holds the http error description
func (err *ErrSubscriptionNotFound) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusNotFound, Code: ErrCodeSubscriptionNotFound, Message: err.Error()}
}

// ErrEndpointTaken is an endpoint another user subscribed, sent with keys
// other than the stored ones. The same browser signing in as someone else
// sends the same keys, and takes the subscription over.
type ErrEndpointTaken struct{}

func (*ErrEndpointTaken) Error() string { return "this push subscription can't be saved" }

// HTTPError holds the http error description
func (err *ErrEndpointTaken) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusConflict, Code: ErrCodeEndpointTaken, Message: err.Error()}
}

// ErrUnknownType is a notification type the server doesn't have.
type ErrUnknownType struct {
	Name string
}

func (err *ErrUnknownType) Error() string { return "unknown notification type: " + err.Name }

// HTTPError holds the http error description
func (err *ErrUnknownType) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeUnknownType, Message: err.Error()}
}

// ErrTestTooSoon is a test push asked for right after another.
type ErrTestTooSoon struct{}

func (*ErrTestTooSoon) Error() string { return "a test push was just sent: wait a few seconds" }

// HTTPError holds the http error description
func (err *ErrTestTooSoon) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusTooManyRequests, Code: ErrCodeTestTooSoon, Message: err.Error()}
}

// ErrNeedsSession is a subscription asked for without a login session, with
// an API token for example. A subscription lasts as long as the session it
// was made in, so it needs one.
type ErrNeedsSession struct{}

func (*ErrNeedsSession) Error() string {
	return "subscribing to push notifications needs a login session, not an API token"
}

// HTTPError holds the http error description
func (err *ErrNeedsSession) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusForbidden, Code: ErrCodeNeedsSession, Message: err.Error()}
}

// ErrConfirmTooSoon is a code asked for right after another, or after too
// many for one phone: each one makes the server send a message through
// Firebase.
type ErrConfirmTooSoon struct{}

func (*ErrConfirmTooSoon) Error() string {
	return "a code was just sent to the app, or too many were: wait, and try again"
}

// HTTPError holds the http error description
func (err *ErrConfirmTooSoon) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusTooManyRequests, Code: ErrCodeConfirmTooSoon, Message: err.Error()}
}

// ErrFirebaseAway means Firebase could not be asked, or refused for a
// reason that is not the token's: the same request may work later.
type ErrFirebaseAway struct{}

func (*ErrFirebaseAway) Error() string {
	return "the code could not be sent to the app through Firebase"
}

// HTTPError holds the http error description
func (err *ErrFirebaseAway) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusBadGateway, Code: ErrCodeFirebaseAway, Message: err.Error()}
}
