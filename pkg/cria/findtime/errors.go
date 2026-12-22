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
