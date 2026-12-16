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

package schedule

import (
	"net/http"

	"code.vikunja.io/api/pkg/web"
)

// Cria's error codes start at 90000, clear of upstream's.
const (
	ErrCodeInvalidRule       = 90001
	ErrCodeInvalidRepeatFrom = 90002
	ErrCodeInvalidTimezone   = 90003
)

// ErrInvalidRule is a recurrence rule Cria can't use.
type ErrInvalidRule struct {
	Reason string
}

func (err *ErrInvalidRule) Error() string { return "invalid recurrence rule: " + err.Reason }

// HTTPError holds the http error description
func (err *ErrInvalidRule) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeInvalidRule, Message: err.Error()}
}

// ErrInvalidRepeatFrom is a repeat_from other than "due" or "completion".
type ErrInvalidRepeatFrom struct {
	Value string
}

func (err *ErrInvalidRepeatFrom) Error() string {
	return `repeat_from must be "due" or "completion", not "` + err.Value + `"`
}

// HTTPError holds the http error description
func (err *ErrInvalidRepeatFrom) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeInvalidRepeatFrom, Message: err.Error()}
}

// ErrInvalidTimezone is a time zone name that isn't in the time zone database.
type ErrInvalidTimezone struct {
	Name string
}

func (err *ErrInvalidTimezone) Error() string { return "unknown time zone: " + err.Name }

// HTTPError holds the http error description
func (err *ErrInvalidTimezone) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeInvalidTimezone, Message: err.Error()}
}
