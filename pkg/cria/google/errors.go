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
	"net/http"
	"strconv"

	"code.vikunja.io/api/pkg/web"
)

// Cria's error codes start at 90000, clear of upstream's. Google has 90020 on.
const (
	ErrCodeNotConfigured   = 90020
	ErrCodeNotLinked       = 90021
	ErrCodeNeedsRelink     = 90022
	ErrCodeUnreachable     = 90023
	ErrCodeUnknownCalendar = 90024
	ErrCodeInvalidRange    = 90025
	ErrCodeTooManyReads    = 90026
	ErrCodeTooManyShown    = 90027
	ErrCodeAPIDisabled     = 90028
)

// ErrNotConfigured means the server has no Google OAuth client set up.
type ErrNotConfigured struct{}

func (*ErrNotConfigured) Error() string { return "Google accounts are not set up on this server" }

// HTTPError holds the http error description
func (err *ErrNotConfigured) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusServiceUnavailable, Code: ErrCodeNotConfigured, Message: err.Error()}
}

// ErrNotLinked means the user has no Google account linked.
type ErrNotLinked struct{}

func (*ErrNotLinked) Error() string { return "no Google account is linked" }

// HTTPError holds the http error description
func (err *ErrNotLinked) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusNotFound, Code: ErrCodeNotLinked, Message: err.Error()}
}

// ErrNeedsRelink means Google no longer takes the stored token: the user
// removed Cria's access, or it ran out. Linking again fixes it.
type ErrNeedsRelink struct{}

func (*ErrNeedsRelink) Error() string {
	return "Google no longer accepts this link, link the Google account again"
}

// HTTPError holds the http error description
func (err *ErrNeedsRelink) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusConflict, Code: ErrCodeNeedsRelink, Message: err.Error()}
}

// ErrUnreachable means Google didn't answer, or answered with an error that
// is not about this user's link. What went wrong is in the server's log.
type ErrUnreachable struct{}

func (*ErrUnreachable) Error() string { return "Google could not be reached, try again later" }

// HTTPError holds the http error description
func (err *ErrUnreachable) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusBadGateway, Code: ErrCodeUnreachable, Message: err.Error()}
}

// ErrUnknownCalendar is a calendar the user's Google account doesn't have.
type ErrUnknownCalendar struct {
	ID string
}

func (err *ErrUnknownCalendar) Error() string {
	return "the Google account has no calendar " + err.ID
}

// HTTPError holds the http error description
func (err *ErrUnknownCalendar) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeUnknownCalendar, Message: err.Error()}
}

// ErrInvalidRange is a range of time events can't be read for.
type ErrInvalidRange struct {
	Reason string
}

func (err *ErrInvalidRange) Error() string { return "invalid range: " + err.Reason }

// HTTPError holds the http error description
func (err *ErrInvalidRange) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeInvalidRange, Message: err.Error()}
}

// ErrTooManyReads means the user already has as many reads of events
// running at Google as one user may, or started as many in the last minute
// as one user may.
type ErrTooManyReads struct{}

func (*ErrTooManyReads) Error() string {
	return "too many calendar reads, try again in a moment"
}

// HTTPError holds the http error description
func (err *ErrTooManyReads) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusTooManyRequests, Code: ErrCodeTooManyReads, Message: err.Error()}
}

// ErrTooManyShown is a choice of more calendars than can be shown.
type ErrTooManyShown struct{}

func (*ErrTooManyShown) Error() string {
	return "at most " + strconv.Itoa(MaxShownCalendars) + " calendars can be shown"
}

// HTTPError holds the http error description
func (err *ErrTooManyShown) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeTooManyShown, Message: err.Error()}
}

// ErrAPIDisabled means Google refuses every Calendar call of this server:
// the Calendar API is not enabled in the Google Cloud project the OAuth
// client belongs to. Linking works all the same, so this is the first place
// it shows. Whoever runs the server fixes it, not the user.
type ErrAPIDisabled struct{}

func (*ErrAPIDisabled) Error() string {
	return "the Google Calendar API is not enabled for this server's Google Cloud project"
}

// HTTPError holds the http error description
func (err *ErrAPIDisabled) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusBadGateway, Code: ErrCodeAPIDisabled, Message: err.Error()}
}
