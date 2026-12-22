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
package sentence

import (
	"fmt"
	"net/http"

	"code.vikunja.io/api/pkg/web"
)

// ErrCodeNoSentence continues the AI's codes (90060 on, see package ai).
const ErrCodeNoSentence = 90062

// ErrNoSentence means there was nothing to read, or more than is read.
type ErrNoSentence struct{}

func (*ErrNoSentence) Error() string {
	return fmt.Sprintf("there is no sentence to read, or it is longer than %d characters", MaxText)
}

// HTTPError holds the http error description
func (err *ErrNoSentence) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeNoSentence, Message: err.Error()}
}
