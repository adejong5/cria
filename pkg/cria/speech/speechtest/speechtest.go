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

// Package speechtest is the stand-in for a speech-to-text server in tests:
// it answers the one request the server makes, the way a faster-whisper
// server does, with what the test tells it to.
package speechtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"code.vikunja.io/api/pkg/cria/speech"
)

// Model is the speech model the server asks the stand-in for.
const Model = "stand-in-speech"

// Clip is one clip the stand-in got, as it was sent.
type Clip struct {
	Path     string
	Model    string
	Language string
	Format   string
	// Prompt is what the speech model was told beforehand: empty when the field wasn't sent.
	Prompt string
	// The file's name and kind, and what was in it.
	Name  string
	Kind  string
	Audio []byte
	// Whole is whether the request said how long it is, and wasn't sent in chunks.
	Whole bool
}

// Fake is the stand-in. Change its fields through Set while it runs.
type Fake struct {
	Server *httptest.Server

	mu sync.Mutex
	// Hears makes what was heard in a clip. Without one it is "Buy milk
	// tomorrow". It can take its time: a test holds the server that way.
	Hears func(clip Clip) string
	// Status, when set, is what every request is answered with instead.
	Status int
	// Raw, when set, is the body every request is answered with instead.
	Raw string
	// Clips holds every clip, in order.
	Clips []Clip
}

// Start runs a stand-in speech-to-text server for the test and points the
// server at it.
func Start(t testing.TB) *Fake {
	t.Helper()
	f := &Fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Server.Close)
	t.Cleanup(speech.StandIn(f.Server.URL, Model, f.Server.Client()))
	return f
}

// Set changes the stand-in while it runs.
func (f *Fake) Set(change func(f *Fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// Got is the clips the stand-in got so far.
func (f *Fake) Got() []Clip {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Clip(nil), f.Clips...)
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	status, raw, hears := f.Status, f.Raw, f.Hears
	f.mu.Unlock()
	clip := Clip{Path: r.URL.Path, Whole: r.ContentLength > 0, Model: r.FormValue("model"), Language: r.FormValue("language"), Format: r.FormValue("response_format"), Prompt: r.FormValue("prompt")}
	if file, header, err := r.FormFile("file"); err == nil {
		clip.Name, clip.Kind = header.Filename, header.Header.Get("Content-Type")
		clip.Audio, _ = io.ReadAll(file)
		_ = file.Close()
	}
	f.mu.Lock()
	f.Clips = append(f.Clips, clip)
	f.mu.Unlock()
	if status != 0 {
		http.Error(w, `{"error":"no"}`, status)
		return
	}
	if raw != "" {
		_, _ = w.Write([]byte(raw))
		return
	}
	// The lock is not held while the answer is made: a test holds the server that way.
	text := "Buy milk tomorrow"
	if hears != nil {
		text = hears(clip)
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"text": text}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
