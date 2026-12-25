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

// Package pushtest stands in for Firebase Cloud Messaging in tests: where
// the server signs in with its service account, and where it sends the
// Android app's messages, on a local server.
package pushtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/push"
)

// Fake stands in for Firebase: where the server signs in, and where it
// sends messages.
type Fake struct {
	*httptest.Server
	mu      sync.Mutex
	signIns int
	sent    []Message
	// How a token is refused, by the token: see refuses.
	refused map[string]string
}

// Message is a message as the server sent it.
type Message struct {
	Path    string
	Auth    string
	Message struct {
		Token   string            `json:"token"`
		Data    map[string]string `json:"data"`
		Android struct {
			Priority string `json:"priority"`
			TTL      string `json:"ttl"`
		} `json:"android"`
		Notification json.RawMessage `json:"notification"`
	} `json:"message"`
}

// Cria is Cria's own message inside the one Firebase carries.
func (m Message) Cria(t *testing.T) push.Message {
	t.Helper()
	var inner push.Message
	if err := json.Unmarshal([]byte(m.Message.Data["cria"]), &inner); err != nil {
		t.Fatal(err)
	}
	return inner
}

// New starts a stand-in Firebase and has the server send its messages
// there, for the rest of the test.
func New(t *testing.T) *Fake {
	t.Helper()
	f := &Fake{refused: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path == "/token" {
			f.signIns++
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"test-access","token_type":"Bearer","expires_in":3600}`)
			return
		}
		sent := Message{Path: r.URL.Path, Auth: r.Header.Get("Authorization")}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.sent = append(f.sent, sent)
		refuse := func(status int, name, detail string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"error":{"code":`+strconv.Itoa(status)+`,"message":"refused","status":"`+name+`","details":[`+detail+`]}}`)
		}
		fcmError := func(code string) string {
			return `{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"` + code + `"}`
		}
		badField := func(field string) string {
			return `{"@type":"type.googleapis.com/google.rpc.BadRequest","fieldViolations":[{"field":"` + field + `","description":"invalid"}]}`
		}
		switch f.refused[sent.Message.Token] {
		case "gone":
			refuse(http.StatusNotFound, "NOT_FOUND", fcmError("UNREGISTERED"))
		case "other project":
			refuse(http.StatusForbidden, "PERMISSION_DENIED", fcmError("SENDER_ID_MISMATCH"))
		case "no token":
			refuse(http.StatusBadRequest, "INVALID_ARGUMENT", fcmError("INVALID_ARGUMENT")+","+badField("message.token"))
		case "bad message":
			refuse(http.StatusBadRequest, "INVALID_ARGUMENT", fcmError("INVALID_ARGUMENT")+","+badField("message.data"))
		case "busy":
			refuse(http.StatusTooManyRequests, "RESOURCE_EXHAUSTED", fcmError("QUOTA_EXCEEDED"))
		case "no such project":
			// Not about the token: the project in the address is not there.
			refuse(http.StatusNotFound, "NOT_FOUND", "")
		case "something in between":
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "<html>Not Found</html>")
		default:
			_, _ = io.WriteString(w, `{"name":"projects/x/messages/1"}`)
		}
	}))
	t.Cleanup(f.Close)
	t.Cleanup(push.StandIn(f.URL))
	return f
}

// Refuses has the stand-in refuse a token from now on, in Firebase's words:
// "gone" (it no longer knows the token), "other project", "no token", "bad
// message" (the message's fault, not the token's), "busy", "no such
// project", or "something in between" (a 404 that is not Firebase's).
func (f *Fake) Refuses(token, how string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refused[token] = how
}

// Pushes are the messages sent, without the codes.
func (f *Fake) Pushes(t *testing.T) []Message {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var pushes []Message
	for _, sent := range f.sent {
		if sent.Cria(t).Type != push.TypeConfirm {
			pushes = append(pushes, sent)
		}
	}
	return pushes
}

// Codes are the messages that carried a code to the token.
func (f *Fake) Codes(t *testing.T, token string) []Message {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var codes []Message
	for _, sent := range f.sent {
		if sent.Message.Token == token && sent.Cria(t).Type == push.TypeConfirm {
			codes = append(codes, sent)
		}
	}
	return codes
}

// SignIns is how many times the server signed in.
func (f *Fake) SignIns() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.signIns
}

// UseProject has the server send through the project, at the stand-in.
func (f *Fake) UseProject(t *testing.T, project string) {
	t.Helper()
	config.Key("cria.push.fcm.credentialsfile").Set(criatest.FirebaseCredentials(t, project, f.URL+"/token"))
	t.Cleanup(func() { config.Key("cria.push.fcm.credentialsfile").Set("") })
}
