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

package push_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/push"
	"code.vikunja.io/api/pkg/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// firebase stands in for Firebase: where the server signs in, and where it
// sends messages.
type firebase struct {
	*httptest.Server
	mu      sync.Mutex
	signIns int
	sent    []firebaseMessage
}

// A message as the server sent it.
type firebaseMessage struct {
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

// It takes every message, but answers a token that starts with "gone" as
// one it no longer knows, and one that starts with "busy" with 429.
func newFirebase(t *testing.T) *firebase {
	t.Helper()
	f := &firebase{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path == "/token" {
			f.signIns++
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"test-access","token_type":"Bearer","expires_in":3600}`)
			return
		}
		sent := firebaseMessage{Path: r.URL.Path, Auth: r.Header.Get("Authorization")}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.sent = append(f.sent, sent)
		switch {
		case strings.HasPrefix(sent.Message.Token, "gone"):
			w.WriteHeader(http.StatusNotFound)
		case strings.HasPrefix(sent.Message.Token, "busy"):
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			_, _ = io.WriteString(w, `{"name":"projects/x/messages/1"}`)
		}
	}))
	t.Cleanup(f.Close)
	push.UseFirebaseAt(t, f.URL)
	return f
}

func (f *firebase) messages() []firebaseMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]firebaseMessage(nil), f.sent...)
}

// credentials writes a service-account file as the Firebase console does,
// for the project, with a key made for the test, and returns its path.
func credentials(t *testing.T, project, tokenURI string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	file, err := json.Marshal(map[string]string{
		"type":         "service_account",
		"project_id":   project,
		"client_email": "push@" + project + ".iam.gserviceaccount.com",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"token_uri":    tokenURI,
	})
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "service-account.json")
	require.NoError(t, os.WriteFile(path, file, 0o600))
	return path
}

// useProject has the server send through the project, at the stand-in.
func useProject(t *testing.T, f *firebase, project string) {
	t.Helper()
	config.Key("cria.push.fcm.credentialsfile").Set(credentials(t, project, f.URL+"/token"))
	t.Cleanup(func() { config.Key("cria.push.fcm.credentialsfile").Set("") })
}

func device(t *testing.T, userID int64, token string) *push.Subscription {
	t.Helper()
	sub, err := push.SubscribeDevice(userID, sessionOf(userID), &push.NewDevice{Token: token, Label: "A phone"})
	require.NoError(t, err)
	return sub
}

func TestSubscribeDevice(t *testing.T) {
	db.LoadAndAssertFixtures(t)

	_, err := push.SubscribeDevice(owner, sessionOf(owner), &push.NewDevice{Token: "token-1"})
	var notConfigured *push.ErrNotConfigured
	require.ErrorAs(t, err, &notConfigured)
	assert.Empty(t, push.FCMProject())

	useProject(t, newFirebase(t), "cria-test")
	assert.Equal(t, "cria-test", push.FCMProject())
	assert.True(t, push.Enabled())

	t.Run("is stored as the app's", func(t *testing.T) {
		sub := device(t, owner, "token-1:APA91b_x-y.z")
		assert.Equal(t, push.KindFCM, sub.Kind)
		assert.Equal(t, "A phone", sub.Label)
		listed := subscriptions(t, owner)
		require.Len(t, listed, 1)
		assert.Equal(t, sub.ID, listed[0].ID)
	})

	t.Run("again with the same token is the same one", func(t *testing.T) {
		first := device(t, owner, "token-2")
		again := device(t, owner, "token-2")
		assert.Equal(t, first.ID, again.ID)
	})

	t.Run("moves with the phone to whoever signs in on it", func(t *testing.T) {
		first := device(t, owner, "token-3")
		moved := device(t, stranger, "token-3")
		assert.Equal(t, first.ID, moved.ID)
		for _, sub := range subscriptions(t, owner) {
			assert.NotEqual(t, first.ID, sub.ID)
		}
		require.Len(t, subscriptions(t, stranger), 1)
	})

	t.Run("needs a login session", func(t *testing.T) {
		_, err := push.SubscribeDevice(owner, "", &push.NewDevice{Token: "token-4"})
		var needsSession *push.ErrNeedsSession
		require.ErrorAs(t, err, &needsSession)
	})

	t.Run("takes nothing that is not a token", func(t *testing.T) {
		for _, token := range []string{"", "two words", "https://example.com/a", "line\nbreak", strings.Repeat("a", 4097)} {
			_, err := push.SubscribeDevice(owner, sessionOf(owner), &push.NewDevice{Token: token})
			var invalid *push.ErrInvalidSubscription
			require.ErrorAs(t, err, &invalid, token)
		}
	})

	t.Run("is not a browser's: that takes the VAPID keys", func(t *testing.T) {
		assert.False(t, push.WebEnabled())
		assert.Empty(t, push.PublicKey())
		_, err := push.Subscribe(owner, sessionOf(owner), browser(t, "https://push.example.com/a"))
		require.ErrorAs(t, err, &notConfigured)
	})
}

func TestNotificationIsPushedToTheApp(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := newFirebase(t)
	useProject(t, f, "cria-test")
	device(t, owner, "token-of-the-phone")

	notifyAbout(t, 1)
	notifyAbout(t, 1)

	sent := f.messages()
	require.Len(t, sent, 2)
	first := sent[0]
	assert.Equal(t, "/v1/projects/cria-test/messages:send", first.Path)
	assert.Equal(t, "Bearer test-access", first.Auth)
	assert.Equal(t, "token-of-the-phone", first.Message.Token)
	// A reminder wakes the phone, and waits a day for one that is off.
	assert.Equal(t, "HIGH", first.Message.Android.Priority)
	assert.Equal(t, "86400s", first.Message.Android.TTL)
	// Data alone: the app draws the notification, with its buttons.
	assert.Empty(t, first.Message.Notification)
	require.Len(t, first.Message.Data, 1)
	var m push.Message
	require.NoError(t, json.Unmarshal([]byte(first.Message.Data["cria"]), &m))
	assert.Equal(t, "task.reminder", m.Type)
	assert.EqualValues(t, 1, m.TaskID)
	assert.Equal(t, owner, m.UserID)
	assert.Equal(t, []string{"done", "snooze"}, m.Actions)
	assert.Contains(t, m.Title, "Water the plants")

	// The server signed in once, and kept the sign-in.
	f.mu.Lock()
	defer f.mu.Unlock()
	assert.Equal(t, 1, f.signIns)
}

func TestBrowsersAndTheAppBothGetAPush(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	f := newFirebase(t)
	useProject(t, f, "cria-test")
	subscribe(t, owner, browser(t, service.URL+"/201/alive"))
	device(t, owner, "token-of-the-phone")
	device(t, owner, "gone-token")
	device(t, owner, "busy-token")

	push.AllowTest()
	result, err := push.Test(owner)
	require.NoError(t, err)
	assert.Equal(t, &push.Result{Sent: 2, Failed: 1, Removed: 1}, result)
	assert.Len(t, service.received(), 1)
	sent := f.messages()
	require.Len(t, sent, 3)
	for _, message := range sent {
		assert.Equal(t, "NORMAL", message.Message.Android.Priority)
	}

	// The token Firebase no longer knows is forgotten.
	left := subscriptions(t, owner)
	require.Len(t, left, 3)
	for _, sub := range left {
		assert.NotEqual(t, "gone-token", sub.Endpoint)
	}
}

func TestDeviceEndsWithTheServersProject(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	f := newFirebase(t)
	useProject(t, f, "cria-old")
	subscribe(t, owner, browser(t, service.URL+"/201/browser"))
	device(t, owner, "token-old-project")

	useProject(t, f, "cria-new")
	listed := subscriptions(t, owner)
	require.Len(t, listed, 1)
	assert.Equal(t, push.KindWeb, listed[0].Kind)
	device(t, owner, "token-new-project")

	push.SweepIsDue()
	notifyAbout(t, 1)
	sent := f.messages()
	require.Len(t, sent, 1)
	assert.Equal(t, "token-new-project", sent[0].Message.Token)
	assert.Equal(t, "/v1/projects/cria-new/messages:send", sent[0].Path)

	// The sweep took the old project's, and left the browser's alone.
	s := db.NewSession()
	defer s.Close()
	left, err := s.Count(&push.Subscription{})
	require.NoError(t, err)
	assert.EqualValues(t, 2, left)
}

func TestCredentialsFileThatIsWrong(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	write := func(content string) string {
		path := filepath.Join(t.TempDir(), "file.json")
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return path
	}
	wrong := map[string]string{
		"no such file":          filepath.Join(t.TempDir(), "missing.json"),
		"not JSON":              write("this is not JSON"),
		"not a service account": write(`{"type":"authorized_user","project_id":"p","client_email":"a@example.com","private_key":"x"}`),
		"no project":            write(`{"type":"service_account","client_email":"a@example.com","private_key":"x"}`),
		"no key in the key":     write(`{"type":"service_account","project_id":"p","client_email":"a@example.com","private_key":"not a key"}`),
	}
	t.Cleanup(func() { config.Key("cria.push.fcm.credentialsfile").Set("") })
	for name, path := range wrong {
		config.Key("cria.push.fcm.credentialsfile").Set(path)
		assert.Empty(t, push.FCMProject(), name)
		assert.False(t, push.Enabled(), name)
		_, err := push.SubscribeDevice(owner, sessionOf(owner), &push.NewDevice{Token: "token"})
		var notConfigured *push.ErrNotConfigured
		require.ErrorAs(t, err, &notConfigured, name)
	}
}
