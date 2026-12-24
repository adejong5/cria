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
	"fmt"
	"net/http"

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/findtime/internal/often"
	"code.vikunja.io/api/pkg/web"
)

// ErrInvalidHours are hours that can't be saved.
type ErrInvalidHours struct {
	Reason string
}

func (err *ErrInvalidHours) Error() string { return "invalid hours: " + err.Reason }

// HTTPError holds the http error description
func (err *ErrInvalidHours) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ai.ErrCodeInvalidHours, Message: err.Error()}
}

// ErrInvalidLength is a length of time no task is planned for.
type ErrInvalidLength struct{}

func (*ErrInvalidLength) Error() string {
	return fmt.Sprintf("a time is found for %d to %d minutes", MinMinutes, MaxMinutes)
}

// HTTPError holds the http error description
func (err *ErrInvalidLength) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ai.ErrCodeInvalidLength, Message: err.Error()}
}

// ErrBusy means the person is having a time found already: one at a time.
type ErrBusy struct{}

func (*ErrBusy) Error() string {
	return "a time is being found for you already: wait for it"
}

// HTTPError holds the http error description
func (err *ErrBusy) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusTooManyRequests, Code: ai.ErrCodeFindBusy, Message: err.Error()}
}

// ErrTooManyPeople is a time wanted for more people than calendars are read of.
type ErrTooManyPeople struct{}

func (*ErrTooManyPeople) Error() string {
	return fmt.Sprintf("a time is found for at most %d people", MaxPeople)
}

// HTTPError holds the http error description
func (err *ErrTooManyPeople) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ai.ErrCodeTooManyPeople, Message: err.Error()}
}

// ErrTooOften means the person has had times found more often than a
// person looking for one does.
type ErrTooOften struct{}

func (*ErrTooOften) Error() string {
	return fmt.Sprintf("times were found for you %d times in a few minutes: try again in a little while", often.Max)
}

// HTTPError holds the http error description
func (err *ErrTooOften) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusTooManyRequests, Code: ai.ErrCodeFindTooOften, Message: err.Error()}
}

// ErrHoursChanged means a person's hours were written by something else
// every time a save read them: the save is to be sent again.
type ErrHoursChanged struct{}

func (*ErrHoursChanged) Error() string {
	return "the hours were changed while they were being saved: save them again"
}

// HTTPError holds the http error description
func (err *ErrHoursChanged) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusConflict, Code: ai.ErrCodeHoursChanged, Message: err.Error()}
}

// ErrNarrowHours is a time wanted with others in hours of the day that
// who asks names: see FreeAsked.Check.
type ErrNarrowHours struct{}

func (*ErrNarrowHours) Error() string {
	return "a time with others is looked for in whole days, or in daylight"
}

// HTTPError holds the http error description
func (err *ErrNarrowHours) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ai.ErrCodeNarrowHours, Message: err.Error()}
}
