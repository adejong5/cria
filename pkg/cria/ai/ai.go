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
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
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
}

// The one call at a time: a model answers one question after another, and
// a second question at once only makes both slow.
var turn = make(chan struct{}, 1)

// onTurn is told when a question's turn begins and ends: for tests.
var onTurn func(begins bool)

// Chat asks the model and returns its answer: text (JSON, with a schema)
// or the tools it asks for. Questions wait their turn; one that waits or
// takes longer than the time limit fails with ErrUnavailable. When who
// asked goes away meanwhile (ctx is done), the error is ctx's own, and
// nothing is logged.
func Chat(ctx context.Context, req Request) (*Message, error) {
	if !Enabled() {
		return nil, &ErrNotConfigured{}
	}
	base := BaseURL()
	asker := ctx
	ctx, cancel := context.WithTimeout(ctx, Timeout())
	defer cancel()
	select {
	case turn <- struct{}{}:
		defer func() { <-turn }()
		if onTurn != nil {
			onTurn(true)
			defer onTurn(false)
		}
	case <-ctx.Done():
		// Who asked has gone: that is not the model's doing, and no error of the server's.
		if err := asker.Err(); err != nil {
			return nil, err
		}
		log.Errorf("[Cria AI] The model was busy for too long")
		return nil, &ErrUnavailable{}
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
		return errors.New("the answer is no JSON")
	}
	return nil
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
		status := Status{Enabled: true, Model: model, Ready: hasModel(context.WithoutCancel(ctx), base, model)}
		statusMu.Lock()
		lastStatus, lastBase, statusAt = status, base, time.Now()
		statusMu.Unlock()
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

func hasModel(ctx context.Context, base, model string) bool {
	ctx, cancel := context.WithTimeout(ctx, statusTime)
	defer cancel()
	var answer struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := call(ctx, http.MethodGet, base+"/api/tags", nil, &answer); err != nil {
		log.Errorf("[Cria AI] Asking the model server for its models: %s", err)
		return false
	}
	for _, each := range answer.Models {
		// A name without a tag is its "latest".
		if each.Name == model || each.Name == model+":latest" {
			return true
		}
	}
	log.Errorf("[Cria AI] The model server does not have the model %q", model)
	return false
}

// StandIn points the package at a model server and a model, and returns
// the way back. For tests only, see package aitest: it changes the
// server's settings and the client every call uses.
func StandIn(base, model string, c *http.Client) (restore func()) {
	oldURL := keyURL.GetString()
	keyURL.Set(base)
	backToModel := SetModel(model)
	clientMu.Lock()
	oldClient := client
	client = c
	clientMu.Unlock()
	forgetStatus()
	return func() {
		keyURL.Set(oldURL)
		backToModel()
		clientMu.Lock()
		client = oldClient
		clientMu.Unlock()
		forgetStatus()
	}
}

// SetModel names another model, and returns the way back. For tests only:
// it changes the server's settings.
func SetModel(model string) (restore func()) {
	old := keyModel.GetString()
	keyModel.Set(model)
	forgetStatus()
	return func() {
		keyModel.Set(old)
		forgetStatus()
	}
}

func forgetStatus() {
	statusMu.Lock()
	statusAt = time.Time{}
	statusMu.Unlock()
}
