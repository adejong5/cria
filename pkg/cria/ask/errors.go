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

package ask

import (
	"fmt"
	"net/http"

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/web"
)

// ErrNoQuestion means there was nothing to answer (no question, or only
// spaces), or more than is answered.
type ErrNoQuestion struct{}

func (*ErrNoQuestion) Error() string {
	return fmt.Sprintf("there is no question to answer, or it is longer than %d characters", MaxQuestion)
}

// HTTPError holds the http error description
func (err *ErrNoQuestion) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ai.ErrCodeNoQuestion, Message: err.Error()}
}

// ErrNotWorkedOut means the model made nothing of the question: it said
// nothing, or wrote what its server couldn't read, also when asked again.
// The model is there, and the question put another way may be answered.
type ErrNotWorkedOut struct{}

func (*ErrNotWorkedOut) Error() string {
	return "the question could not be worked out, try asking it another way"
}

// HTTPError holds the http error description
func (err *ErrNotWorkedOut) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusBadGateway, Code: ai.ErrCodeNotWorkedOut, Message: err.Error()}
}
