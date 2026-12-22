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

// Package speech turns a short clip of someone speaking into text, by
// sending it to a speech-to-text server on the local network that speaks
// the transcription API OpenAI made common (/v1/audio/transcriptions):
// any faster-whisper server does.
//
// The server and its model are settings. Without them the feature is off.
// A clip is passed on and not kept, and neither the clip nor what was
// heard in it is written to the log.
package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/utils"
)

// Config keys, see docs/cria/config.md.
const (
	keyURL      = config.Key("cria.ai.speechurl")
	keyModel    = config.Key("cria.ai.speechmodel")
	keyLanguage = config.Key("cria.ai.speechlanguage")
)

const (
	// MaxClip is the most bytes of a clip: a minute of speech as a
	// browser records it is well under it.
	MaxClip = 10 << 20
	// MaxText is the most of what was heard that is given back, in
	// characters: what the task reader takes.
	MaxText = 1000
	// timeout is how long one clip may take, waiting its turn included.
	timeout = time.Minute
	// maxAnswer is the most of an answer that is read.
	maxAnswer = 1 << 20
)

// BaseURL is the speech-to-text server's address without a trailing slash,
// or empty when none is set or it is no http address.
func BaseURL() string {
	raw := strings.TrimSuffix(strings.TrimSpace(keyURL.GetString()), "/")
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		warnOnce("url", "[Cria speech] Speech stays off: %s is not an http address", keyURL)
		return ""
	}
	return raw
}

// Model is the name of the speech model that is asked for, or empty.
func Model() string { return strings.TrimSpace(keyModel.GetString()) }

// Language is the language clips are in, as a two-letter code, or empty
// for the speech model to tell.
func Language() string { return strings.TrimSpace(keyLanguage.GetString()) }

// Enabled is true when the server has the address of a speech-to-text
// server and the name of its model.
func Enabled() bool {
	if BaseURL() == "" {
		return false
	}
	if Model() == "" {
		warnOnce("model", "[Cria speech] Speech stays off: %s is set and %s is not", keyURL, keyModel)
		return false
	}
	return true
}

var warned sync.Map

func warnOnce(what, format string, args ...any) {
	if _, again := warned.LoadOrStore(what, true); !again {
		log.Errorf(format, args...)
	}
}

var (
	clientMu sync.Mutex
	client   *http.Client
)

// httpClient is shared by all calls. The address is the administrator's,
// and is meant to be on the local network: it needs no guard against
// private addresses. It has no time limit of its own: each call has one.
func httpClient() *http.Client {
	clientMu.Lock()
	defer clientMu.Unlock()
	if client == nil {
		client = utils.NewUnguardedHTTPClient()
		client.Timeout = 0
	}
	return client
}

// The line for the speech server: one clip at a time.
var clips = ai.NewLine()

// Who has a clip waiting or being written down. A person has one
// microphone: a second clip at once is refused, so that nobody's clips
// pile up in memory while they wait.
var (
	sendersMu sync.Mutex
	senders   = map[int64]bool{}
)

// begin notes that a person has a clip under way, and returns what ends
// it; false when they have one already.
func begin(user int64) (end func(), ok bool) {
	sendersMu.Lock()
	defer sendersMu.Unlock()
	if senders[user] {
		return nil, false
	}
	senders[user] = true
	return func() {
		sendersMu.Lock()
		delete(senders, user)
		sendersMu.Unlock()
	}, true
}

// The kinds of audio a browser's recorder makes, and the file name the
// speech server tells them by.
var names = map[string]string{
	"audio/webm":  "clip.webm",
	"audio/ogg":   "clip.ogg",
	"audio/mp4":   "clip.m4a",
	"audio/x-m4a": "clip.m4a",
	"audio/aac":   "clip.aac",
	"audio/mpeg":  "clip.mp3",
	"audio/wav":   "clip.wav",
	"audio/x-wav": "clip.wav",
	"audio/wave":  "clip.wav",
	"audio/flac":  "clip.flac",
}

// Kind is the kind of audio a content type names ("audio/webm" for
// "audio/webm;codecs=opus"), or empty for one that isn't taken.
func Kind(contentType string) string {
	kind, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	if _, ok := names[kind]; !ok {
		return ""
	}
	return kind
}

// Transcribe returns what is said in a clip, without the space around it;
// empty when nothing was heard. Clips go one at a time, and a person can
// have one under way: a second at once fails with ErrBusy. A clip of a
// kind that isn't taken fails with ErrNotAudio, one over MaxClip with
// ErrTooLong, and one the speech server gave no answer for with
// ErrUnavailable. When who sent it goes away meanwhile (ctx is done), the
// error is ctx's own, and nothing is logged.
func Transcribe(ctx context.Context, user int64, clip io.Reader, contentType string) (string, error) {
	if !Enabled() {
		return "", &ErrNotConfigured{}
	}
	kind := Kind(contentType)
	if kind == "" {
		return "", &ErrNotAudio{}
	}
	base, model, language := BaseURL(), Model(), Language()
	end, ok := begin(user)
	if !ok {
		return "", &ErrBusy{}
	}
	defer end()

	sender := ctx
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// failed is what no answer comes to: who sent the clip has gone, which
	// is no error of the server's, or the speech server didn't do it.
	failed := func(why string) (string, error) {
		if err := sender.Err(); err != nil {
			return "", err
		}
		log.Errorf("[Cria speech] %s", why)
		return "", &ErrUnavailable{}
	}
	leave, err := clips.Enter(ctx, 0)
	if err != nil {
		return failed("The speech-to-text server was busy for too long")
	}
	defer leave()

	// The form is made only now that it is this clip's turn: a clip that
	// waits is not held a second time.
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="file"; filename=%q`, names[kind])},
		"Content-Type":        {kind},
	})
	if err != nil {
		return "", fmt.Errorf("speech: start the form for the clip: %w", err)
	}
	size, err := io.Copy(part, io.LimitReader(clip, MaxClip+1))
	if err != nil {
		return "", fmt.Errorf("speech: read the clip: %w", err)
	}
	if size > MaxClip {
		return "", &ErrTooLong{}
	}
	if size == 0 {
		return "", &ErrNotAudio{}
	}
	fields := map[string]string{"model": model, "response_format": "json"}
	if language != "" {
		fields["language"] = language
	}
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return "", fmt.Errorf("speech: write the form's %s: %w", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("speech: end the form for the clip: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/audio/transcriptions", &form)
	if err != nil {
		return failed("The speech-to-text server's address is no address")
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := httpClient().Do(req)
	if err != nil {
		// The error of a request names its address, and nothing of its body.
		var of *url.Error
		if errors.As(err, &of) {
			err = of.Err
		}
		return failed(fmt.Sprintf("Sending a clip to the speech-to-text server: no answer: %s", err))
	}
	defer resp.Body.Close()
	defer func() { _, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAnswer)) }()
	if resp.StatusCode != http.StatusOK {
		return failed(fmt.Sprintf("Sending a clip to the speech-to-text server: status %d", resp.StatusCode))
	}
	var answer struct {
		Text *string `json:"text"`
	}
	// Why it couldn't be read is not said: a JSON error can hold some of what was heard.
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer); err != nil || answer.Text == nil {
		return failed("The speech-to-text server's answer is not the JSON with a text that was asked for")
	}
	return short(strings.TrimSpace(*answer.Text)), nil
}

// short cuts what was heard to MaxText characters.
func short(text string) string {
	if utf8.RuneCountInString(text) <= MaxText {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:MaxText]))
}

// StandIn points the package at a speech-to-text server and a model, and
// returns the way back. For tests only, see package speechtest: it changes
// the server's settings and the client every call uses.
func StandIn(base, model string, c *http.Client) (restore func()) {
	oldURL, oldModel := keyURL.GetString(), keyModel.GetString()
	keyURL.Set(base)
	keyModel.Set(model)
	clientMu.Lock()
	oldClient := client
	client = c
	clientMu.Unlock()
	return func() {
		keyURL.Set(oldURL)
		keyModel.Set(oldModel)
		clientMu.Lock()
		client = oldClient
		clientMu.Unlock()
	}
}
