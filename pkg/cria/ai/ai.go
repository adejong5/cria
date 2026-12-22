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
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/utils"

	"golang.org/x/sync/singleflight"
)

// Config keys, see docs/cria/config.md.
const (
	keyURL     = config.Key("cria.ai.url")
	keyModel   = config.Key("cria.ai.model")
	keyContext = config.Key("cria.ai.contextsize")
	keyTimeout = config.Key("cria.ai.timeout")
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

// BaseURL is the Ollama server's address without a trailing slash, or empty
// when none is set or it is no http address.
func BaseURL() string {
	raw := strings.TrimSuffix(strings.TrimSpace(keyURL.GetString()), "/")
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		warnOnce("url", "[Cria AI] AI stays off: %s is not an http address", keyURL)
		return ""
	}
	return raw
}

// Enabled is true when the server has the address of a model server and
// the name of a model. There is no model that is asked by default: which
// one fits is the server's to say.
func Enabled() bool {
	if BaseURL() == "" {
		return false
	}
	if Model() == "" {
		warnOnce("model", "[Cria AI] AI stays off: %s is set and %s is not", keyURL, keyModel)
		return false
	}
	return true
}

// Model is the name of the model that is asked, or empty when none is set.
func Model() string { return strings.TrimSpace(keyModel.GetString()) }

// ContextSize is how many tokens of context the model is asked to keep, or
// 0 for what the model server gives it.
func ContextSize() int { return max(keyContext.GetInt(), 0) }

// Timeout is how long one answer may take.
func Timeout() time.Duration {
	if seconds := keyTimeout.GetInt(); seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return DefaultTimeout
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
		// A model that has to be loaded first takes longer than a web request may.
		client.Timeout = 0
	}
	return client
}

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
	// Finish has a question that the model was asked finished though who
	// asked has left: for an answer that is kept for others. One that is
	// still waiting its turn is dropped when who asked leaves, as any is.
	Finish bool
}

// The one call at a time: a model answers one question after another, and
// a second question at once only makes both slow.
var turn = make(chan struct{}, 1)

// A person's own line: the questions of one person wait here for each
// other before one of them waits its turn with everyone else's.
type line struct {
	turn    chan struct{}
	waiting int
}

var (
	linesMu sync.Mutex
	lines   = map[int64]*line{}
)

// enter waits in a person's own line until their question before this one
// is through, and returns what lets the next one go.
func enter(ctx context.Context, user int64) (leave func(), err error) {
	linesMu.Lock()
	own, ok := lines[user]
	if !ok {
		own = &line{turn: make(chan struct{}, 1)}
		lines[user] = own
	}
	own.waiting++
	linesMu.Unlock()
	left := func() {
		linesMu.Lock()
		own.waiting--
		if own.waiting == 0 {
			delete(lines, user)
		}
		linesMu.Unlock()
	}
	select {
	case own.turn <- struct{}{}:
		return func() {
			<-own.turn
			left()
		}, nil
	case <-ctx.Done():
		left()
		return nil, ctx.Err()
	}
}

// waitingTurn is how many questions wait their turn with everyone's.
var waitingTurn atomic.Int64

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
	if req.User != 0 {
		leave, err := enter(ctx, req.User)
		if err != nil {
			return busy()
		}
		defer leave()
	}
	waitingTurn.Add(1)
	select {
	case turn <- struct{}{}:
		waitingTurn.Add(-1)
		defer func() { <-turn }()
	case <-ctx.Done():
		waitingTurn.Add(-1)
		return busy()
	}
	// The model is asked from here on.
	if req.Finish {
		asker = context.WithoutCancel(asker)
		ctx, cancel = context.WithDeadline(asker, deadline)
		defer cancel()
	}
	if req.Limit > 0 {
		ctx, cancel = context.WithTimeout(ctx, req.Limit)
		defer cancel()
	}

	options := map[string]any{"temperature": 0}
	if size := ContextSize(); size > 0 {
		options["num_ctx"] = size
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
	}
	if err := call(ctx, http.MethodPost, base+"/api/chat", body, &answer); err != nil {
		if gone := asker.Err(); gone != nil {
			return nil, gone
		}
		log.Errorf("[Cria AI] Asking the model: %s", err)
		return nil, &ErrUnavailable{}
	}
	return &answer.Message, nil
}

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
		return fmt.Errorf("status %d", resp.StatusCode)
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
	oldURL, oldModel := keyURL.GetString(), keyModel.GetString()
	keyURL.Set(base)
	keyModel.Set(model)
	clientMu.Lock()
	oldClient := client
	client = c
	clientMu.Unlock()
	forgetStatus()
	return func() {
		keyURL.Set(oldURL)
		keyModel.Set(oldModel)
		clientMu.Lock()
		client = oldClient
		clientMu.Unlock()
		forgetStatus()
	}
}

func forgetStatus() {
	statusMu.Lock()
	statusAt = time.Time{}
	statusMu.Unlock()
}
