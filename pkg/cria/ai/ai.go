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
// Package ai is Cria's way to a language model: one client for an Ollama
// server on the local network, which every AI feature asks through.
//
// The server and the model are settings. Without an address the features
// are off. Nothing a person typed or said, and nothing the model answered,
// is written to the log.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"

	"golang.org/x/sync/singleflight"
)

// Config keys, see docs/cria/config.md.
const (
	keyURL         = config.Key("cria.ai.url")
	keyModel       = config.Key("cria.ai.model")
	keyContextSize = config.Key("cria.ai.contextsize")
	keyTimeout     = config.Key("cria.ai.timeout")
	keyQuiet       = config.Key("cria.ai.background.quiet")
)

const (
	// DefaultTimeout is how long one answer may take when no time is set:
	// a model that was not in memory has to be loaded first.
	DefaultTimeout = 2 * time.Minute
	// maxAnswer is the most of an answer that is read.
	maxAnswer = 1 << 20
	// statusFor is how long what the server said of itself is believed.
	statusFor = 30 * time.Second
)

// server is the model server, as the settings name it.
var server = &Server{URL: keyURL, Model: keyModel, Log: "[Cria AI]", What: "AI"}

// BaseURL is the Ollama server's address without a trailing slash, or empty
// when none is set or it is no http address.
func BaseURL() string { return server.BaseURL() }

// Enabled is true when the server has the address of a model server and
// the name of a model. There is no model that is asked by default: which
// one fits is the server's to say.
func Enabled() bool { return server.Enabled() }

// Model is the name of the model that is asked, or empty when none is set.
func Model() string { return server.ModelName() }

// DefaultContextSize is the context the model is asked for where none is
// set, in tokens: a size that the models Cria is for hold on a graphics
// card of a usual size. It is asked for, and not left to the model server:
// what a model server gives by itself can be half of it, and what doesn't
// fit a context is dropped from the start of what the model is told,
// without a word.
const DefaultContextSize = 8192

// MinContextSize is the smallest context that can be set, in tokens: the
// longest instructions and a sentence take a third of it, and what is
// left holds the names a person has and the model's answer.
const MinContextSize = 4096

// ContextSize is how many tokens of context the model is asked to keep:
// what is set, or DefaultContextSize.
func ContextSize() int {
	size := keyContextSize.GetInt()
	if size <= 0 {
		return DefaultContextSize
	}
	// What Cria tells the model doesn't fit a smaller one, and is not cut to it.
	if size < MinContextSize {
		server.warnOnce("context", "[Cria AI] %s is %d: a context under %d tokens is too small, and %d are asked for", keyContextSize, size, MinContextSize, MinContextSize)
		return MinContextSize
	}
	return size
}

// DefaultQuiet is how long no person must have asked the model before work
// nobody waits for is given to it, when no time is set.
const DefaultQuiet = 10 * time.Minute

// QuietTime is how long no person must have asked the model before work
// nobody waits for is given to it: someone who has just asked is likely to
// ask again.
func QuietTime() time.Duration {
	if minutes := keyQuiet.GetInt(); minutes > 0 {
		return time.Duration(minutes) * time.Minute
	}
	return DefaultQuiet
}

// Quiet says whether work nobody waits for could be given to the model
// now: no person has asked it for the quiet time.
func Quiet() bool { return modelLine.Quiet(QuietTime()) }

// Timeout is how long one answer may take.
func Timeout() time.Duration {
	if seconds := keyTimeout.GetInt(); seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return DefaultTimeout
}

func httpClient() *http.Client { return server.Client() }

// Message is one turn of a conversation with the model.
type Message struct {
	// "system", "user", "assistant" or "tool".
	Role    string `json:"role"`
	Content string `json:"content"`
	// The tools the model asked for, in an assistant's turn.
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	// The tool an answer is of, in a tool's turn.
	ToolName string `json:"tool_name,omitempty"`
}

// ToolCall is the model asking for a tool.
type ToolCall struct {
	Function ToolFunction `json:"function"`
}

// ToolFunction is the tool a call asks for, and the arguments it is given.
type ToolFunction struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Tool is something the model may ask for: a name, what it does, and the
// JSON schema of its arguments.
type Tool struct {
	Name        string
	Description string
	Parameters  any
}

// Request is one question to the model.
type Request struct {
	Messages []Message
	// Schema is the JSON schema the answer has to follow, or nil for text.
	Schema any
	// Tools are what the model may ask for, or none.
	Tools []Tool
	// User is the id of who asks, or 0 for the server itself. One person's
	// questions go one after another, so one person has one place in the
	// line for the model however much they ask at once.
	User int64
	// Limit is how long the model may take once it is asked, or 0 for
	// what is left of the time limit.
	Limit time.Duration
	// Most is the most tokens the model may write, or 0 for as many as it
	// likes. A small model at times writes on and on: without this, until
	// its time is up, with everyone else's questions waiting. An answer
	// that is cut off at it fails with ErrUnavailable (Cut).
	Most int
	// Finish has a question that the model was asked finished though who
	// asked has left: for an answer that is kept for others. One that is
	// still waiting its turn is dropped when who asked leaves, as any is.
	Finish bool
	// Background is for work nobody waits for. It is asked only when no
	// person has asked the model for the quiet time (QuietTime), without
	// waiting, and dropped as soon as a person asks: both fail with
	// ErrNotQuiet, which is no failure of the model's and isn't logged.
	// User and Finish count for nothing with it.
	Background bool
}

// The line for the model: it answers one question after another, and a
// second question at once only makes both slow.
var modelLine = NewLine()

// Chat asks the model and returns its answer: text (JSON, with a schema)
// or the tools it asks for. Questions wait their turn: first for the
// other questions of who asks (Request.User), then with everyone's. One
// that waits or takes longer than the time limit fails with
// ErrUnavailable. When who asked goes away meanwhile (ctx is done), the
// error is ctx's own, and nothing is logged.
func Chat(ctx context.Context, req Request) (*Message, error) {
	if !Enabled() {
		return nil, &ErrNotConfigured{}
	}
	base := BaseURL()
	asker := ctx
	deadline := time.Now().Add(Timeout())
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	// busy is what waiting in vain comes to: who asked has gone, which is
	// not the model's doing and no error of the server's, or the time is up.
	busy := func() (*Message, error) {
		if err := asker.Err(); err != nil {
			return nil, err
		}
		log.Errorf("[Cria AI] The model was busy for too long")
		return nil, &ErrUnavailable{}
	}
	var leave func()
	if req.Background {
		// A person who asks is the end of this context, and so of the
		// request to the model server: it stops writing when the
		// connection closes.
		var err error
		if ctx, leave, err = modelLine.EnterQuiet(ctx, QuietTime()); err != nil {
			return nil, err
		}
	} else {
		var err error
		if leave, err = modelLine.Enter(ctx, req.User); err != nil {
			return busy()
		}
	}
	defer leave()
	// The model is asked from here on.
	if req.Finish && !req.Background {
		asker = context.WithoutCancel(asker)
		ctx, cancel = context.WithDeadline(asker, deadline)
		defer cancel()
	}
	if req.Limit > 0 {
		ctx, cancel = context.WithTimeout(ctx, req.Limit)
		defer cancel()
	}

	options := map[string]any{"temperature": 0, "num_ctx": ContextSize()}
	if req.Most > 0 {
		options["num_predict"] = req.Most
	}
	body := map[string]any{
		"model":    Model(),
		"messages": req.Messages,
		"stream":   false,
		// Thinking makes an answer slow, and none of what is asked needs it.
		"think":   false,
		"options": options,
	}
	if req.Schema != nil {
		body["format"] = req.Schema
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
				"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters,
			}})
		}
		body["tools"] = tools
	}
	var answer struct {
		Message Message `json:"message"`
		// Why the model stopped: "length" when it had written all it may.
		DoneReason string `json:"done_reason"`
	}
	if err := call(ctx, http.MethodPost, base+"/api/chat", body, &answer); err != nil {
		if req.Background && errors.Is(context.Cause(ctx), ErrNotQuiet) {
			return nil, ErrNotQuiet
		}
		if gone := asker.Err(); gone != nil {
			return nil, gone
		}
		log.Errorf("[Cria AI] Asking the model: %s", err)
		var status *statusError
		return nil, &ErrUnavailable{
			Failed: errors.As(err, &status) && status.code == http.StatusInternalServerError,
			Slow:   errors.Is(ctx.Err(), context.DeadlineExceeded),
		}
	}
	// Only where a limit was set: a model that stops at one of its own has
	// answered, as it always did.
	if req.Most > 0 && answer.DoneReason == "length" {
		log.Errorf("[Cria AI] The model's answer was cut off at the %d tokens it may have", req.Most)
		return nil, &ErrUnavailable{Cut: true}
	}
	return &answer.Message, nil
}

// statusError is the model server answering with a status that is no answer.
type statusError struct{ code int }

func (err *statusError) Error() string { return fmt.Sprintf("status %d", err.code) }

// call sends one request to the model server and reads its JSON answer. Its
// error says what failed and holds nothing of what was sent or answered.
func call(ctx context.Context, method, address string, body, into any) error {
	var reader io.Reader
	if body != nil {
		sent, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("write the request: %w", err)
		}
		reader = bytes.NewReader(sent)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return errors.New("the address is no address")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := httpClient().Do(req)
	if err != nil {
		// The error of a request names its address, and nothing of its body.
		var failed *url.Error
		if errors.As(err, &failed) {
			return fmt.Errorf("no answer: %w", failed.Err)
		}
		return errors.New("no answer")
	}
	defer resp.Body.Close()
	defer func() { _, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAnswer)) }()
	if resp.StatusCode != http.StatusOK {
		return &statusError{code: resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(into); err != nil {
		return fmt.Errorf("read the answer: %s", why(err))
	}
	return nil
}

// why says what was wrong with an answer that couldn't be read, without
// any of the answer: a JSON error names the character it stopped at.
func why(err error) string {
	var syntax *json.SyntaxError
	var mismatch *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		return fmt.Sprintf("it is no JSON from byte %d on", syntax.Offset)
	case errors.As(err, &mismatch):
		return fmt.Sprintf("its field %q is a %s", mismatch.Field, mismatch.Value)
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return fmt.Sprintf("it ends before it is whole, or is longer than %d bytes", maxAnswer)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "it took too long"
	default:
		return "it couldn't be read"
	}
}

// Status is how the AI stands on this server.
type Status struct {
	// Enabled: the server has the address of a model server and the name of a model.
	Enabled bool `json:"enabled" readOnly:"true" doc:"Whether this server has a language model set up. While false, the AI features are off."`
	// Ready: the model server answers and has the model.
	Ready bool `json:"ready" readOnly:"true" doc:"Whether the model server answers and has the model. Asked at most every 30 seconds."`
	// Model is the model that is asked.
	Model string `json:"model" readOnly:"true" doc:"The name of the model, empty while AI is off."`
}

var (
	// statusMu guards what was last heard, and is not held while asking.
	statusMu   sync.Mutex
	lastStatus Status
	lastBase   string
	statusAt   time.Time
	// lastMissing is why the model wasn't there when last asked, or empty.
	lastMissing string
	// asking makes one question of many that come at once.
	asking singleflight.Group
)

// CurrentStatus says whether AI is set up, and whether the model server
// answers and has the model. The server is asked at most every half
// minute, once for everyone who asks at the same time. What it says is
// kept for everyone, so it is asked apart from the request that came
// first: someone who hangs up doesn't make the model look gone.
func CurrentStatus(ctx context.Context) Status {
	if !Enabled() {
		return Status{}
	}
	base, model := BaseURL(), Model()
	statusMu.Lock()
	if time.Since(statusAt) < statusFor && lastStatus.Model == model && lastBase == base {
		defer statusMu.Unlock()
		return lastStatus
	}
	statusMu.Unlock()

	asked := asking.DoChan(base+" "+model, func() (any, error) {
		missing := whyNotReady(context.WithoutCancel(ctx), base, model)
		status := Status{Enabled: true, Model: model, Ready: missing == ""}
		statusMu.Lock()
		lastStatus, lastBase, statusAt = status, base, time.Now()
		changed := missing != lastMissing
		lastMissing = missing
		statusMu.Unlock()
		// Said when it changes, not every half minute for as long as it lasts.
		switch {
		case changed && missing != "":
			log.Errorf("[Cria AI] The AI features are off for now: %s", missing)
		case changed:
			log.Infof("[Cria AI] The model server answers and has the model %q", model)
		}
		return status, nil
	})
	select {
	case result := <-asked:
		status, _ := result.Val.(Status)
		return status
	case <-ctx.Done():
		// Nobody is there to hear it. The question goes on for the others.
		return Status{Enabled: true, Model: model}
	}
}

// statusTime is how long the model server may take to say which models it has.
const statusTime = 5 * time.Second

// whyNotReady asks the model server which models it has, and says why the
// model can't be asked: empty when it can.
func whyNotReady(ctx context.Context, base, model string) string {
	ctx, cancel := context.WithTimeout(ctx, statusTime)
	defer cancel()
	var answer struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := call(ctx, http.MethodGet, base+"/api/tags", nil, &answer); err != nil {
		return fmt.Sprintf("asking the model server for its models: %s", err)
	}
	for _, each := range answer.Models {
		// A name without a tag is its "latest".
		if each.Name == model || each.Name == model+":latest" {
			return ""
		}
	}
	return fmt.Sprintf("the model server does not have the model %q", model)
}

// StandIn points the package at a model server and a model, and returns
// the way back. For tests only, see package aitest: it changes the
// server's settings and the client every call uses.
func StandIn(base, model string, c *http.Client) (restore func()) {
	back := server.StandIn(base, model, c)
	forgetStatus()
	return func() {
		back()
		forgetStatus()
	}
}

func forgetStatus() {
	statusMu.Lock()
	statusAt = time.Time{}
	statusMu.Unlock()
}

// StandInContextSize sets the model's context, in tokens, for a test, and
// returns the way back. See package aitest.
func StandInContextSize(tokens int) (restore func()) {
	old := keyContextSize.GetInt()
	keyContextSize.Set(tokens)
	return func() { keyContextSize.Set(old) }
}

// StandInTimeout sets how long an answer may take, in seconds, for a test,
// and returns the way back. See package aitest.
func StandInTimeout(seconds int) (restore func()) {
	old := keyTimeout.GetInt()
	keyTimeout.Set(seconds)
	return func() { keyTimeout.Set(old) }
}

// StandInQuiet has it be as if no person ever asked the model, for a test
// of work nobody waits for, and returns the way back: to when one last
// did, by then. See package aitest.
func StandInQuiet() (restore func()) {
	modelLine.mu.Lock()
	modelLine.last = time.Time{}
	modelLine.mu.Unlock()
	return func() {
		modelLine.mu.Lock()
		modelLine.last = time.Now()
		modelLine.mu.Unlock()
	}
}

// Names are the names of things, each once and none empty, as the model is
// told them or may say them.
func Names[T any](all []T, of func(T) string) []string {
	out := make([]string, 0, len(all))
	for _, each := range all {
		if name := of(each); name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// keptFree is how much of the context, in tokens, is left for the model's
// own turns and its answer.
const keptFree = 1000

// Holds is how many characters the model's context has for what it is
// told and given. JSON comes to a token every two and a half characters,
// or fewer tokens than that.
func Holds() int { return (ContextSize() - keptFree) * 5 / 2 }

// Fitting are the first of all that are no larger than most characters
// together, each as large as size says. Someone with very many things of
// long names has the model told the first of them: what it is told has to
// leave the context room for the rest, and for its instructions, which a
// context that is too full drops without a word.
func Fitting[T any](all []T, most int, size func(T) int) []T {
	for i, each := range all {
		if most -= size(each); most < 0 {
			return all[:i]
		}
	}
	return all
}

// NameSize is how large a name is as JSON writes it in a list: the name
// with what JSON writes in place of some signs, its quotes and its comma.
func NameSize(name string) int {
	written, err := json.Marshal(name)
	if err != nil {
		// No string fails to be written: counted as its longest, then.
		return 6*len(name) + 3
	}
	return len(written) + 1
}

// Told is a name as the model is told it: without spaces around it, and
// no longer than limit characters. What the model answers is trimmed
// before it is looked up, so no name is told with a space at its end.
func Told(name string, limit int) string {
	return strings.TrimSpace(Cut(strings.TrimSpace(name), limit))
}

// Cut is a text of at most limit characters.
func Cut(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit])
}
