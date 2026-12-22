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

package speech

import (
	"net/http"

	"code.vikunja.io/api/pkg/web"
)

// Cria's error codes start at 90000, clear of upstream's. Speech has 90065 on.
const (
	ErrCodeNotConfigured = 90065
	ErrCodeUnavailable   = 90066
	ErrCodeNotAudio      = 90067
	ErrCodeTooLong       = 90068
	ErrCodeBusy          = 90069
)

// ErrBusy means the person has a clip under way already: one at a time.
type ErrBusy struct{}

func (*ErrBusy) Error() string {
	return "a clip of yours is still being written down, wait for it"
}

// HTTPError holds the http error description
func (err *ErrBusy) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusTooManyRequests, Code: ErrCodeBusy, Message: err.Error()}
}

// ErrNotConfigured means the server has no speech-to-text server set up.
type ErrNotConfigured struct{}

func (*ErrNotConfigured) Error() string { return "this server has no speech-to-text set up" }

// HTTPError holds the http error description
func (err *ErrNotConfigured) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusServiceUnavailable, Code: ErrCodeNotConfigured, Message: err.Error()}
}

// ErrUnavailable means the speech-to-text server gave no answer that can
// be used: it couldn't be reached, was busy for too long, or couldn't make
// anything of the clip. What went wrong is in the server's log.
type ErrUnavailable struct{}

func (*ErrUnavailable) Error() string {
	return "the speech-to-text server gave no answer, try again later"
}

// HTTPError holds the http error description
func (err *ErrUnavailable) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusBadGateway, Code: ErrCodeUnavailable, Message: err.Error()}
}

// ErrNotAudio means a clip is empty, of a kind of audio that isn't taken,
// or doesn't start the way audio of its kind does.
type ErrNotAudio struct{}

func (*ErrNotAudio) Error() string {
	return "the clip is empty or no audio of a kind that is taken: webm, ogg, mp4, aac, mp3, wav or flac"
}

// HTTPError holds the http error description
func (err *ErrNotAudio) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnsupportedMediaType, Code: ErrCodeNotAudio, Message: err.Error()}
}

// ErrTooLong means a clip has more bytes than MaxClip.
type ErrTooLong struct{}

func (*ErrTooLong) Error() string { return "the clip is too long" }

// HTTPError holds the http error description
func (err *ErrTooLong) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusRequestEntityTooLarge, Code: ErrCodeTooLong, Message: err.Error()}
}
