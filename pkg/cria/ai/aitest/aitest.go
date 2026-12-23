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
// Package aitest is a stand-in model server for tests: it answers as an
// Ollama server does, with what the test tells it to.
package aitest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/utils"
)

// Model is the model the stand-in has, and the one the server asks for.
const Model = "stand-in:1b"

// Asked is one question the stand-in got, as it was sent.
type Asked struct {
	Model    string            `json:"model"`
	Messages []ai.Message      `json:"messages"`
	Format   json.RawMessage   `json:"format"`
	Tools    []json.RawMessage `json:"tools"`
	Think    *bool             `json:"think"`
	Stream   *bool             `json:"stream"`
	Options  map[string]any    `json:"options"`
}

// Fake is the stand-in. Change its fields through Set while it runs.
type Fake struct {
	Server *httptest.Server

	mu sync.Mutex
	// Answer makes the model's turn for a question. Without one the model
	// answers "{}". It can take its time: a test holds the model that way.
	Answer func(asked Asked) ai.Message
	// Models are the models the server says it has.
	Models []string
	// Status, when set, is what every request is answered with instead.
	Status int
	// Raw, when set, is the body every request is answered with instead,
	// as it is: for a server that answers something else than JSON.
	Raw string
	// Asked holds every question, in order.
	Asked []Asked
}

// Start runs a stand-in model server for the test and points the server at it.
func Start(t testing.TB) *Fake {
	t.Helper()
	f := &Fake{Models: []string{Model}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Server.Close)
	t.Cleanup(ai.StandIn(f.Server.URL, Model, f.Server.Client()))
	return f
}

// Set changes the stand-in while it runs.
func (f *Fake) Set(change func(f *Fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// Questions is how many questions the stand-in got.
func (f *Fake) Questions() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.Asked)
}

// Text is a model's turn that says this.
func Text(content string) ai.Message { return ai.Message{Role: "assistant", Content: content} }

// JSON is a model's turn that says this value, as JSON.
func JSON(t testing.TB, value any) ai.Message {
	t.Helper()
	content, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return Text(string(content))
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	status, raw, models, answers := f.Status, f.Raw, f.Models, f.Answer
	f.mu.Unlock()
	if status != 0 {
		http.Error(w, `{"error":"no"}`, status)
		return
	}
	if raw != "" {
		_, _ = w.Write([]byte(raw))
		return
	}
	switch r.URL.Path {
	case "/api/tags":
		has := make([]map[string]string, 0, len(models))
		for _, name := range models {
			has = append(has, map[string]string{"name": name})
		}
		writeJSON(w, map[string]any{"models": has})
	case "/api/chat":
		var asked Asked
		if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.Asked = append(f.Asked, asked)
		f.mu.Unlock()
		// The lock is not held while the answer is made: one that takes
		// its time (a test holds the model) leaves the stand-in to be asked about.
		answer := Text("{}")
		if answers != nil {
			answer = answers(asked)
		}
		writeJSON(w, map[string]any{"model": asked.Model, "message": answer, "done": true})
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// The variables a test against a real model server goes by.
const (
	LiveURL   = "CRIA_AI_LIVE_URL"
	LiveModel = "CRIA_AI_LIVE_MODEL"
	// Optional: the context to ask the model for, in tokens. On a model
	// server that others use too, name the size they ask for: another
	// size has the model loaded anew.
	LiveContext = "CRIA_AI_LIVE_CONTEXT"
)

// Live points the server at a real model server and model for the test,
// and skips the test when they aren't named. Such tests are the test set a
// model is chosen by: they run by hand, never in CI.
//
//	CRIA_AI_LIVE_URL=http://127.0.0.1:11434 CRIA_AI_LIVE_MODEL=<model> go test ./pkg/cria/... -run Live -v
//
// CRIA_AI_LIVE_CONTEXT=<tokens> also names the context to ask for.
// CRIA_AI_LIVE_BATCH=<requests> has the test wait half a minute after
// every so many requests: a model server that others use too is given
// room between them.
func Live(t testing.TB) {
	t.Helper()
	base, model := os.Getenv(LiveURL), os.Getenv(LiveModel)
	if base == "" || model == "" {
		t.Skipf("no real model: set %s and %s to run this", LiveURL, LiveModel)
	}
	var client *http.Client
	if batch, err := strconv.Atoi(os.Getenv(LiveBatch)); err == nil && batch > 0 {
		// The client the server would use, proxy and all: only the waiting is added.
		client = utils.NewUnguardedHTTPClient()
		client.Timeout = 0
		client.Transport = &paused{every: batch, next: client.Transport}
	}
	t.Cleanup(ai.StandIn(base, model, client))
	if size, err := strconv.Atoi(os.Getenv(LiveContext)); err == nil && size > 0 {
		ContextSize(t, size)
	}
}

// ContextSize has the model's context be of a size, in tokens, for the test.
func ContextSize(t testing.TB, tokens int) {
	t.Helper()
	t.Cleanup(ai.StandInContextSize(tokens))
}

// Timeout has an answer take at most so many seconds, for the test.
func Timeout(t testing.TB, seconds int) {
	t.Helper()
	t.Cleanup(ai.StandInTimeout(seconds))
}

// Score counts how much of a test set a model got right, and says it at
// the end of the test: the number a model is chosen by.
type Score struct {
	t     testing.TB
	right int
	all   int
}

// NewScore starts counting for the test.
func NewScore(t testing.TB) *Score {
	s := &Score{t: t}
	t.Cleanup(func() { t.Logf("SCORE %s with %s: %d of %d right", t.Name(), ai.Model(), s.right, s.all) })
	return s
}

// Check counts one thing the model was to get right, and says what it got
// when it didn't. A wrong answer doesn't fail the test: the score says it.
func (s *Score) Check(what string, want, got any) {
	s.t.Helper()
	s.all++
	if reflect.DeepEqual(want, got) {
		s.right++
		return
	}
	s.t.Logf("WRONG %s: wanted %v, got %v", what, want, got)
}

// LiveBatch names how many requests a live test sends before it waits.
const LiveBatch = "CRIA_AI_LIVE_BATCH"

// livePause is how long a live test waits between batches.
const livePause = 30 * time.Second

// paused is a transport that waits after every so many requests.
type paused struct {
	every int
	// next sends the request on.
	next http.RoundTripper
	mu   sync.Mutex
	sent int
}

func (p *paused) RoundTrip(req *http.Request) (*http.Response, error) {
	p.mu.Lock()
	p.sent++
	wait := p.sent > 1 && (p.sent-1)%p.every == 0
	p.mu.Unlock()
	if wait {
		select {
		case <-time.After(livePause):
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	next := p.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(req)
}

// LivePart names the part of a set a live test asks: "1-25" is its first
// twenty-five, counted from one.
const LivePart = "CRIA_AI_LIVE_PART"

// Part is the part of a test set that is asked: all of it, or what
// CRIA_AI_LIVE_PART names, for a set that is run a batch at a time.
func Part[T any](t testing.TB, all []T) []T {
	t.Helper()
	named := os.Getenv(LivePart)
	if named == "" {
		return all
	}
	var from, to int
	if _, err := fmt.Sscanf(named, "%d-%d", &from, &to); err != nil || from < 1 || to < from {
		t.Fatalf("%s is %q: wanted a part like 1-25", LivePart, named)
	}
	// A part with nothing in it would pass as a score of 0 of 0.
	if from > len(all) {
		t.Fatalf("%s is %q: the set has %d", LivePart, named, len(all))
	}
	return all[min(from-1, len(all)):min(to, len(all))]
}
