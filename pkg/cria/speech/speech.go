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
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/log"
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
	// timeout is how long the speech server may take over one clip, once
	// its turn has come. The app records a minute at the most (MAX_SECONDS
	// in web-next/src/tasks/recorder.ts): that is the longest clip this
	// has to be enough for.
	timeout = time.Minute
	// waitFor is how long a clip may wait its turn before that: two
	// clips of others, each taking as long as it may.
	waitFor = 2 * timeout
	// maxAnswer is the most of an answer that is read.
	maxAnswer = 1 << 20
)

// server is the speech-to-text server, as the settings name it.
var server = &ai.Server{URL: keyURL, Model: keyModel, Log: "[Cria speech]", What: "Speech"}

// BaseURL is the speech-to-text server's address without a trailing slash,
// or empty when none is set or it is no http address.
func BaseURL() string { return server.BaseURL() }

// Model is the name of the speech model that is asked for, or empty.
func Model() string { return server.ModelName() }

// Language is the language clips are in, as a two-letter code, or empty
// for the speech model to tell.
func Language() string { return strings.TrimSpace(keyLanguage.GetString()) }

// Enabled is true when the server has the address of a speech-to-text
// server and the name of its model.
func Enabled() bool { return server.Enabled() }

func httpClient() *http.Client { return server.Client() }

// The line for the speech server: one clip at a time, and one of a
// person's in the line at a time.
var clips = ai.NewLine()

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

// checkClip measures a clip of a kind and looks at what it starts with:
// its size for one that can be passed on, and what is wrong with it
// otherwise.
// It leaves the clip at its start.
func checkClip(clip io.ReadSeeker, kind string) (int64, error) {
	size, err := clip.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, fmt.Errorf("speech: measure the clip: %w", err)
	}
	if size > MaxClip {
		return 0, &ErrTooLarge{}
	}
	if _, err := clip.Seek(0, io.SeekStart); err != nil {
		return 0, fmt.Errorf("speech: go to the start of the clip: %w", err)
	}
	// What is passed on to the speech server's decoder is audio by more than its label.
	head := make([]byte, 16)
	n, err := io.ReadFull(clip, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return 0, fmt.Errorf("speech: read the start of the clip: %w", err)
	}
	if !startsLike(kind, head[:n]) {
		return 0, &ErrNotAudio{}
	}
	if _, err := clip.Seek(0, io.SeekStart); err != nil {
		return 0, fmt.Errorf("speech: go to the start of the clip: %w", err)
	}
	return size, nil
}

// startsLike is whether a clip starts the way audio of its kind does. It
// is no proof that the rest is sound, only that a file with another
// content isn't passed on under an audio's name.
func startsLike(kind string, head []byte) bool {
	has := func(at int, magic string) bool {
		return len(head) >= at+len(magic) && string(head[at:at+len(magic)]) == magic
	}
	// A frame of MPEG audio starts with eleven set bits.
	frame := len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0
	switch kind {
	case "audio/webm":
		return has(0, "\x1A\x45\xDF\xA3")
	case "audio/ogg":
		return has(0, "OggS")
	case "audio/mp4", "audio/x-m4a":
		return has(4, "ftyp")
	case "audio/wav", "audio/x-wav", "audio/wave":
		return has(0, "RIFF") && has(8, "WAVE")
	case "audio/flac":
		return has(0, "fLaC")
	case "audio/mpeg":
		return has(0, "ID3") || frame
	case "audio/aac":
		return has(0, "ADIF") || frame
	default:
		return false
	}
}

// Transcribe returns what is said in a clip, without the space around it;
// empty when nothing was heard. Clips go one at a time, and a person can
// have one under way: a second at once fails with ErrBusy. A clip of a
// kind that isn't taken, or that doesn't start as its kind does, fails
// with ErrNotAudio, one over MaxClip with
// ErrTooLarge, and one the speech server gave no answer for with
// ErrUnavailable. When who sent it goes away meanwhile (ctx is done), the
// error is ctx's own, and nothing is logged.
func Transcribe(ctx context.Context, user int64, clip io.ReadSeeker, contentType string) (string, error) {
	return TranscribeWith(ctx, user, clip, contentType, nil)
}

const (
	// maxPrompt is the most of names the speech model is given, in
	// characters: such a model reads only the end of a long prompt, so a
	// longer one would lose its beginning.
	maxPrompt = 400
	// maxPromptName is the most of one name, in characters.
	maxPromptName = 50
)

// MaxPromptNames is how many names a prompt can hold at the most: each
// takes three characters at the least, with its comma and space.
const MaxPromptNames = maxPrompt / 3

// Prompt is what the speech model is told beforehand so that it writes
// names as they are written: the names in one short sentence, each once,
// as many of the first as fit. Empty without names. It is a nudge, and no
// promise: what was heard is still to be matched against the real names.
func Prompt(names []string) string {
	var said []string
	length := utf8.RuneCountInString("Lists: .")
	for _, name := range names {
		// On one line, and no longer than a name needs to be.
		name = strings.Join(strings.Fields(name), " ")
		if utf8.RuneCountInString(name) > maxPromptName {
			name = strings.TrimSpace(string([]rune(name)[:maxPromptName]))
		}
		if name == "" || slices.ContainsFunc(said, func(other string) bool { return strings.EqualFold(other, name) }) {
			continue
		}
		// The name, and after the first the comma and space before it.
		more := utf8.RuneCountInString(name)
		if len(said) > 0 {
			more += 2
		}
		if length+more > maxPrompt {
			break
		}
		length += more
		said = append(said, name)
	}
	if len(said) == 0 {
		return ""
	}
	return "Lists: " + strings.Join(said, ", ") + "."
}

// TranscribeWith is Transcribe for a person whose names the speech model
// is told beforehand (see Prompt): names is asked for them once the clip
// is known to be one, and not while it waits its turn. Nil: none.
func TranscribeWith(ctx context.Context, user int64, clip io.ReadSeeker, contentType string, names func() []string) (string, error) {
	if !Enabled() {
		return "", &ErrNotConfigured{}
	}
	kind := Kind(contentType)
	if kind == "" {
		return "", &ErrNotAudio{}
	}
	base, model, language := BaseURL(), Model(), Language()
	sender := ctx
	// failed is what no answer comes to: who sent the clip has gone, which
	// is no error of the server's, or the speech server didn't do it.
	failed := func(why string) (string, error) {
		if err := sender.Err(); err != nil {
			return "", err
		}
		log.Errorf("[Cria speech] %s", why)
		return "", &ErrUnavailable{}
	}
	// A person has one microphone: a second clip of theirs at once is
	// refused, so that only one of a person's clips waits here.
	place, err := clips.Hold(user)
	if err != nil {
		return "", &ErrBusy{}
	}
	// What can be said of a clip without the speech server is said before
	// it waits: one that is refused holds up nobody, and is refused for
	// what it is however long the line.
	size, err := checkClip(clip, kind)
	if err != nil {
		place.Leave()
		return "", err
	}
	prompt := ""
	if names != nil {
		prompt = Prompt(names())
	}
	// The wait has its own time: a clip that waited behind another's still
	// has all of its own once its turn comes.
	waiting, waited := context.WithTimeout(sender, waitFor)
	leave, err := place.Enter(waiting)
	waited()
	if err != nil {
		return failed("The speech-to-text server was busy for too long")
	}
	defer leave()
	ctx, cancel := context.WithTimeout(sender, timeout)
	defer cancel()

	body, formType, length, err := form(clip, size, kind, model, language, prompt)
	if err != nil {
		return failed("The clip couldn't be made ready for the speech-to-text server: " + err.Error())
	}
	text, why := send(ctx, base, body, formType, length)
	if why != "" {
		return failed(why)
	}
	return text, nil
}

// form is the request the speech server takes for a clip of a size: its
// body, what kind of body it is, and how long. The clip is sent as it is
// read, between the form's start and its end, and so is not copied here.
// (Where the request that brought it has it is the web server's doing: a
// clip of more than a few kilobytes waits in a temporary file, which is
// removed when the request ends.)
func form(clip io.Reader, size int64, kind, model, language, prompt string) (body io.Reader, contentType string, length int64, err error) {
	fields := map[string]string{"model": model, "response_format": "json"}
	if language != "" {
		fields["language"] = language
	}
	if prompt != "" {
		fields["prompt"] = prompt
	}
	var around bytes.Buffer
	writer := multipart.NewWriter(&around)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return nil, "", 0, fmt.Errorf("speech: write the form's %s: %w", name, err)
		}
	}
	if _, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="file"; filename=%q`, names[kind])},
		"Content-Type":        {kind},
	}); err != nil {
		return nil, "", 0, fmt.Errorf("speech: start the form for the clip: %w", err)
	}
	start := around.Len()
	if err := writer.Close(); err != nil {
		return nil, "", 0, fmt.Errorf("speech: end the form for the clip: %w", err)
	}
	written := around.Bytes()
	body = io.MultiReader(bytes.NewReader(written[:start]), io.LimitReader(clip, size), bytes.NewReader(written[start:]))
	return body, writer.FormDataContentType(), int64(len(written)) + size, nil
}

// send has the speech server write down a clip, and returns what it heard,
// cut to what is kept. why says, for the server's log, what went wrong
// when nothing came of it: never anything of the clip or of what was heard.
func send(ctx context.Context, base string, body io.Reader, contentType string, length int64) (text, why string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/audio/transcriptions", body)
	if err != nil {
		return "", "The speech-to-text server's address is no address"
	}
	// Its length is known, so it is sent as one body and not in chunks.
	req.ContentLength = length
	req.Header.Set("Content-Type", contentType)
	resp, err := httpClient().Do(req)
	if err != nil {
		// The error of a request names its address, and nothing of its body.
		var of *url.Error
		if errors.As(err, &of) {
			err = of.Err
		}
		return "", fmt.Sprintf("Sending a clip to the speech-to-text server: no answer: %s", err)
	}
	defer resp.Body.Close()
	defer func() { _, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAnswer)) }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Sprintf("Sending a clip to the speech-to-text server: status %d", resp.StatusCode)
	}
	var answer struct {
		Text *string `json:"text"`
	}
	// Why it couldn't be read is not said: a JSON error can hold some of what was heard.
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer); err != nil || answer.Text == nil {
		return "", "The speech-to-text server's answer is not the JSON with a text that was asked for"
	}
	return short(strings.TrimSpace(*answer.Text)), ""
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
	return server.StandIn(base, model, c)
}
