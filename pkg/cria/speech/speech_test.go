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

package speech_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/speech"
	"code.vikunja.io/api/pkg/cria/speech/speechtest"
	"code.vikunja.io/api/pkg/log"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	log.InitLogger()
	config.InitDefaultConfig()
	os.Exit(m.Run())
}

// unread is a clip that must not be looked at: one of a person who has one under way.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Error("a clip that is refused was read")
	return 0, io.EOF
}

func (u unread) Seek(int64, int) (int64, error) {
	u.t.Error("a clip that is refused was measured")
	return 0, io.EOF
}

// webm is how a webm file starts, and all the stand-in needs of one.
const webm = "\x1A\x45\xDF\xA3"

func clip() *bytes.Reader { return bytes.NewReader([]byte(webm + " and so on")) }

// audio is a clip of a kind, starting as that kind does.
func audio(start, rest string) *bytes.Reader { return bytes.NewReader([]byte(start + rest)) }

func TestTranscribe(t *testing.T) {
	t.Run("sends the clip as the transcription API takes it", func(t *testing.T) {
		f := speechtest.Start(t)
		f.Set(func(f *speechtest.Fake) {
			f.Hears = func(speechtest.Clip) string { return "  Take the bins out every Tuesday.\n" }
		})
		text, err := speech.Transcribe(context.Background(), 1, clip(), "audio/webm;codecs=opus")
		require.NoError(t, err)
		assert.Equal(t, "Take the bins out every Tuesday.", text)
		assert.Equal(t, []speechtest.Clip{{
			Path: "/v1/audio/transcriptions", Model: speechtest.Model, Format: "json",
			Name: "clip.webm", Kind: "audio/webm", Audio: []byte(webm + " and so on"), Whole: true,
		}}, f.Got())
	})

	t.Run("tells the speech model the person's names beforehand, where there are any", func(t *testing.T) {
		f := speechtest.Start(t)
		_, err := speech.TranscribeWith(context.Background(), 1, clip(), "audio/webm", func() []string { return []string{"Groceries", " Corner  shop\n", "groceries", ""} })
		require.NoError(t, err)
		_, err = speech.TranscribeWith(context.Background(), 1, clip(), "audio/webm", func() []string { return nil })
		require.NoError(t, err)
		// Not asked for the names of what is no clip.
		_, err = speech.TranscribeWith(context.Background(), 1, bytes.NewReader([]byte("<html>")), "audio/webm", func() []string {
			t.Error("names were asked for a clip that is refused")
			return nil
		})
		require.Error(t, err)
		got := f.Got()
		require.Len(t, got, 2)
		assert.Equal(t, "Lists: Groceries, Corner shop.", got[0].Prompt, "each once, on one line")
		assert.Empty(t, got[1].Prompt, "the field is left out without names")
	})

	t.Run("a prompt is short, whatever the names", func(t *testing.T) {
		assert.Empty(t, speech.Prompt(nil))
		assert.Empty(t, speech.Prompt([]string{" ", ""}))
		var many []string
		for i := range 200 {
			many = append(many, fmt.Sprintf("List %03d of things", i))
		}
		prompt := speech.Prompt(many)
		assert.LessOrEqual(t, utf8.RuneCountInString(prompt), 400)
		// Seven names of fifty and one of twenty-eight, with their commas: four hundred to the character.
		full := speech.Prompt([]string{strings.Repeat("a", 50), strings.Repeat("b", 50), strings.Repeat("c", 50), strings.Repeat("d", 50), strings.Repeat("e", 50), strings.Repeat("f", 50), strings.Repeat("g", 50), strings.Repeat("h", 28)})
		assert.Equal(t, 400, utf8.RuneCountInString(full), "all four hundred are used")
		assert.True(t, strings.HasPrefix(prompt, "Lists: List 000 of things, List 001 of things, "), "the first of them")
		assert.True(t, strings.HasSuffix(prompt, " of things."), "whole names only")
		long := speech.Prompt([]string{strings.Repeat("ä", 300), "Short"})
		assert.Equal(t, "Lists: "+strings.Repeat("ä", 50)+", Short.", long, "a long name is cut")
	})

	t.Run("names the language when one is set, and the file by its kind", func(t *testing.T) {
		f := speechtest.Start(t)
		t.Cleanup(speech.SetLanguage("en"))
		_, err := speech.Transcribe(context.Background(), 1, audio("\x00\x00\x00\x20ftypM4A ", "..."), "audio/mp4")
		require.NoError(t, err)
		got := f.Got()
		require.Len(t, got, 1)
		assert.Equal(t, "en", got[0].Language)
		assert.Equal(t, "clip.m4a", got[0].Name)
	})

	t.Run("is off without an address or a model", func(t *testing.T) {
		speechtest.Start(t)
		restore := speech.SetModel("")
		assert.False(t, speech.Enabled())
		_, err := speech.Transcribe(context.Background(), 1, clip(), "audio/webm")
		require.ErrorAs(t, err, new(*speech.ErrNotConfigured))
		restore()
		assert.True(t, speech.Enabled())

		t.Cleanup(speech.SetURL("ftp://example.com"))
		assert.False(t, speech.Enabled())
		speech.SetURL("")
		assert.False(t, speech.Enabled())
	})

	t.Run("takes only audio a recorder makes, with something in it, and not too much", func(t *testing.T) {
		f := speechtest.Start(t)
		for _, kind := range []string{"", "text/plain", "video/webm", "audio/*", "audio/webm; codecs"} {
			_, err := speech.Transcribe(context.Background(), 1, clip(), kind)
			require.ErrorAs(t, err, new(*speech.ErrNotAudio), kind)
		}
		_, err := speech.Transcribe(context.Background(), 1, bytes.NewReader(nil), "audio/webm")
		require.ErrorAs(t, err, new(*speech.ErrNotAudio))
		_, err = speech.Transcribe(context.Background(), 1, bytes.NewReader(append([]byte(webm), make([]byte, speech.MaxClip)...)), "audio/webm")
		require.ErrorAs(t, err, new(*speech.ErrTooLarge))
		// A file with another content under an audio's name is not passed on.
		for kind, body := range map[string]string{
			"audio/webm": "<html><script>", "audio/ogg": webm + "...", "audio/mp4": "ftyp at the wrong place", "audio/wav": "RIFF....AVI ",
			"audio/flac": "flac", "audio/mpeg": "MZ\x90\x00", "audio/aac": "\xFF\x00", "audio/x-m4a": "",
		} {
			_, err := speech.Transcribe(context.Background(), 1, bytes.NewReader([]byte(body)), kind)
			require.ErrorAs(t, err, new(*speech.ErrNotAudio), kind)
		}
		assert.Empty(t, f.Got())
		for kind, start := range map[string]string{
			"audio/wav": "RIFF\x24\x00\x00\x00WAVE", "audio/flac": "fLaC", "audio/mpeg": "ID3\x04", "audio/aac": "\xFF\xF1", "audio/x-wav": "RIFF....WAVE",
		} {
			_, err := speech.Transcribe(context.Background(), 1, audio(start, "..."), kind)
			require.NoError(t, err, kind)
		}
		f.Set(func(f *speechtest.Fake) { f.Clips = nil })
		_, err = speech.Transcribe(context.Background(), 1, bytes.NewReader(append([]byte(webm), make([]byte, speech.MaxClip-len(webm))...)), "audio/webm")
		require.NoError(t, err)
	})

	t.Run("gives back nothing when nothing was heard, and no more than the task reader takes", func(t *testing.T) {
		f := speechtest.Start(t)
		f.Set(func(f *speechtest.Fake) { f.Hears = func(speechtest.Clip) string { return " \n" } })
		text, err := speech.Transcribe(context.Background(), 1, audio("OggS", "..."), "audio/ogg")
		require.NoError(t, err)
		assert.Empty(t, text)

		f.Set(func(f *speechtest.Fake) {
			f.Hears = func(speechtest.Clip) string { return strings.Repeat("ö", speech.MaxText+50) }
		})
		text, err = speech.Transcribe(context.Background(), 1, audio("OggS", "..."), "audio/ogg")
		require.NoError(t, err)
		assert.Equal(t, strings.Repeat("ö", speech.MaxText), text)
	})

	t.Run("fails as unavailable when the speech server doesn't do it", func(t *testing.T) {
		f := speechtest.Start(t)
		f.Set(func(f *speechtest.Fake) { f.Status = http.StatusInternalServerError })
		_, err := speech.Transcribe(context.Background(), 1, clip(), "audio/webm")
		require.ErrorAs(t, err, new(*speech.ErrUnavailable))

		for _, raw := range []string{"<html>no</html>", `{"words": []}`, `{"text": 5}`} {
			f.Set(func(f *speechtest.Fake) { f.Status, f.Raw = 0, raw })
			_, err = speech.Transcribe(context.Background(), 1, clip(), "audio/webm")
			require.ErrorAs(t, err, new(*speech.ErrUnavailable), raw)
		}

		f.Server.Close()
		_, err = speech.Transcribe(context.Background(), 1, clip(), "audio/webm")
		require.ErrorAs(t, err, new(*speech.ErrUnavailable))
	})

	t.Run("takes one clip at a time, and drops one whose sender left", func(t *testing.T) {
		f := speechtest.Start(t)
		letGo := make(chan struct{})
		var once sync.Once
		release := func() { once.Do(func() { close(letGo) }) }
		t.Cleanup(release)
		f.Set(func(f *speechtest.Fake) {
			f.Hears = func(clip speechtest.Clip) string {
				<-letGo
				return string(clip.Audio)
			}
		})
		first := make(chan string, 1)
		go func() {
			text, _ := speech.Transcribe(context.Background(), 1, audio(webm, "first"), "audio/webm")
			first <- text
		}()
		require.Eventually(t, func() bool { return len(f.Got()) == 1 }, time.Second, time.Millisecond)

		// The same person's second clip at once is refused, before any of it is read.
		_, err := speech.Transcribe(context.Background(), 1, unread{t}, "audio/webm")
		require.ErrorAs(t, err, new(*speech.ErrBusy))

		// Another person's that is no audio, or too large, is told so at once: it doesn't wait to be.
		_, err = speech.Transcribe(context.Background(), 2, bytes.NewReader([]byte("<html>")), "audio/webm")
		require.ErrorAs(t, err, new(*speech.ErrNotAudio))
		_, err = speech.Transcribe(context.Background(), 2, bytes.NewReader(append([]byte(webm), make([]byte, speech.MaxClip)...)), "audio/webm")
		require.ErrorAs(t, err, new(*speech.ErrTooLarge))

		// Another person's clip waits, and its sender hangs up: that is the sender's own error.
		ctx, cancel := context.WithCancel(context.Background())
		second := make(chan error, 1)
		go func() {
			_, err := speech.Transcribe(ctx, 2, clip(), "audio/webm")
			second <- err
		}()
		cancel()
		require.ErrorIs(t, <-second, context.Canceled)
		// It never got to the speech server.
		assert.Len(t, f.Got(), 1)

		release()
		assert.Equal(t, webm+"first", <-first)
		// Once it is through, the person's next clip is taken.
		text, err := speech.Transcribe(context.Background(), 1, audio(webm, "third"), "audio/webm")
		require.NoError(t, err)
		assert.Equal(t, webm+"third", text)
	})
}
