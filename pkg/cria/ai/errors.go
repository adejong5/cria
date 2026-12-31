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
package ai

import (
	"net/http"

	"code.vikunja.io/api/pkg/web"
)

// Cria's error codes start at 90000, clear of upstream's. AI has 90060 on,
// and every one of them is here, whichever package its error is in. Each
// part has a few numbers of its own, so that its codes stay together: the
// model 90060 and 90061, the task reader 90062 to 90064, speech 90065 to
// 90069, questions 90070 to 90074, finding a time 90075 on.
const (
	ErrCodeNotConfigured = 90060
	ErrCodeUnavailable   = 90061
	// ErrCodeNoSentence is package sentence's: nothing to read.
	ErrCodeNoSentence = 90062
	// Package speech's, for what is said aloud.
	ErrCodeSpeechNotConfigured = 90065
	ErrCodeSpeechUnavailable   = 90066
	ErrCodeNotAudio            = 90067
	ErrCodeClipTooLarge        = 90068
	ErrCodeSpeechBusy          = 90069
	// ErrCodeNoQuestion is package ask's: nothing to answer.
	ErrCodeNoQuestion = 90070
	// ErrCodeNotWorkedOut is package ask's: the model made nothing of the question.
	ErrCodeNotWorkedOut = 90071
	// Package findtime's, for finding a time.
	ErrCodeInvalidHours  = 90075
	ErrCodeInvalidLength = 90076
	ErrCodeFindBusy      = 90077
	ErrCodeTooManyPeople = 90078
	ErrCodeFindTooOften  = 90079
	ErrCodeHoursChanged  = 90080
	ErrCodeNarrowHours   = 90081
)

// ErrNotConfigured means the server has no language model set up.
type ErrNotConfigured struct{}

func (*ErrNotConfigured) Error() string { return "this server has no language model set up" }

// HTTPError holds the http error description
func (err *ErrNotConfigured) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusServiceUnavailable, Code: ErrCodeNotConfigured, Message: err.Error()}
}

// ErrUnavailable means the model gave no answer that can be used: it
// couldn't be reached, was busy for too long, or answered something else
// than was asked. What went wrong is in the server's log. Package ask
// has an error of its own, ErrNotWorkedOut, for a model that was reached
// and made nothing of a question: that one is not this.
type ErrUnavailable struct {
	// Failed is set where the model server was reached and was asked, and
	// answered that it failed (status 500): not where it couldn't be
	// reached, took too long, or said it is not there for now. A model
	// that wrote what its server can't read fails so.
	Failed bool
	// Cut is set where the model was still writing when its answer was as
	// long as it may be (Request.Most): what there is of it is no answer.
	Cut bool
	// Slow is set where the model was asked and hadn't answered when the
	// time for it was up: a model that is too slow for what was asked,
	// or a server that says nothing at all.
	Slow bool
}

func (*ErrUnavailable) Error() string { return "the language model gave no answer, try again later" }

// HTTPError holds the http error description
func (err *ErrUnavailable) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusBadGateway, Code: ErrCodeUnavailable, Message: err.Error()}
}
