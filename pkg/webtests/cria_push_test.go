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

package webtests

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/push"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A browser's PushSubscription.toJSON(), with a label: a new P-256 public key
// and a new 16 byte secret each time.
func criaPushBrowser(t *testing.T, endpoint string) (body, secret string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	raw := make([]byte, 16)
	_, err = rand.Read(raw)
	require.NoError(t, err)
	secret = base64.RawURLEncoding.EncodeToString(raw)
	public := base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	return `{"endpoint":"` + endpoint + `","keys":{"p256dh":"` + public + `","auth":"` + secret + `"},"label":"Firefox on Linux"}`, secret
}

func criaPushConfigure(t *testing.T) (public string) {
	t.Helper()
	private, public, err := webpush.GenerateVAPIDKeys()
	require.NoError(t, err)
	config.Key("cria.push.vapid.publickey").Set(public)
	config.Key("cria.push.vapid.privatekey").Set(private)
	config.Key("cria.push.vapid.subject").Set("mailto:admin@example.com")
	t.Cleanup(func() {
		config.Key("cria.push.vapid.publickey").Set("")
		config.Key("cria.push.vapid.privatekey").Set("")
		config.Key("cria.push.vapid.subject").Set("")
	})
	return public
}

func TestCriaPushSubscriptions(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	other := humaTokenFor(t, &testuser2)

	t.Run("while the server has no keys", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/push/key", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"enabled":false,"public_key":""`)

		browser, _ := criaPushBrowser(t, "https://push.example.com/a")
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/subscriptions", browser, me, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/test", "", me, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	})

	public := criaPushConfigure(t)

	t.Run("the key", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/push/key", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"enabled":true,"public_key":"`+public+`"`)
		assert.NotContains(t, rec.Body.String(), config.Key("cria.push.vapid.privatekey").GetString())
	})

	var id int64
	t.Run("subscribe and list", func(t *testing.T) {
		browser, secret := criaPushBrowser(t, "https://push.example.com/a")
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/push/subscriptions", browser, me, "")
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var sub struct {
			ID       int64  `json:"id"`
			Kind     string `json:"kind"`
			Endpoint string `json:"endpoint"`
			Label    string `json:"label"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub))
		id = sub.ID
		assert.Equal(t, "web", sub.Kind)
		assert.Equal(t, "https://push.example.com/a", sub.Endpoint)
		assert.Equal(t, "Firefox on Linux", sub.Label)
		assert.NotContains(t, rec.Body.String(), secret, "the keys are never sent back")

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/push/subscriptions", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var subs []json.RawMessage
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &subs))
		assert.Len(t, subs, 1)
		assert.NotContains(t, rec.Body.String(), "p256dh")

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/push/subscriptions", "", other, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `[]`, rec.Body.String(), "one's own only")
	})

	t.Run("what can't be pushed to is refused", func(t *testing.T) {
		notHTTPS, _ := criaPushBrowser(t, "http://push.example.com/a")
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/push/subscriptions", notHTTPS, me, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/subscriptions", `{"endpoint":"https://push.example.com/b","keys":{"p256dh":"AAAA","auth":"AAAA"}}`, me, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/subscriptions", `{"endpoint":"https://push.example.com/b"}`, me, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	})

	t.Run("a test push with nowhere to go", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/push/test", "", other, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"sent":0,"failed":0,"removed":0`)
	})

	t.Run("unsubscribe", func(t *testing.T) {
		path := "/api/v2/push/subscriptions/" + strconv.FormatInt(id, 10)
		rec := humaRequest(t, e, http.MethodDelete, path, "", other, "")
		assert.Equal(t, http.StatusNotFound, rec.Code, "someone else's looks like none")
		rec = humaRequest(t, e, http.MethodDelete, path, "", me, "")
		assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodDelete, path, "", me, "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("needs authentication", func(t *testing.T) {
		for _, route := range [][2]string{
			{http.MethodGet, "/api/v2/push/key"},
			{http.MethodGet, "/api/v2/push/subscriptions"},
			{http.MethodPost, "/api/v2/push/subscriptions"},
			{http.MethodPost, "/api/v2/push/test"},
			{http.MethodGet, "/api/v2/push/settings"},
			{http.MethodPost, "/api/v2/tasks/1/snooze"},
		} {
			rec := humaRequest(t, e, route[0], route[1], "", "", "")
			assert.Equal(t, http.StatusUnauthorized, rec.Code, route[1])
		}
	})
}

func TestCriaPushSettings(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	other := humaTokenFor(t, &testuser2)
	const path = "/api/v2/push/settings"
	read := func(token string) map[string]bool {
		rec := humaRequest(t, e, http.MethodGet, path, "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var settings struct {
			Types map[string]bool `json:"types"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &settings))
		return settings.Types
	}

	types := read(me)
	require.Contains(t, types, "task.reminder")
	require.Contains(t, types, "task.undone.overdue", "the overdue reminder, which is not a stored notification")
	for name, on := range types {
		assert.True(t, on, "%s is on by default", name)
	}

	rec := humaRequest(t, e, http.MethodPatch, path, `{"types":{"task.comment":false}}`, me, "application/merge-patch+json")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = humaRequest(t, e, http.MethodPatch, path, `{"types":{"task.assigned":false}}`, me, "application/merge-patch+json")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	types = read(me)
	assert.False(t, types["task.comment"], "PATCH changes one type and keeps the rest")
	assert.False(t, types["task.assigned"])
	assert.True(t, types["task.reminder"])
	assert.True(t, read(other)["task.comment"], "one's own only")

	rec = humaRequest(t, e, http.MethodPut, path, `{"types":{"task.reminder":false}}`, me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	types = read(me)
	assert.False(t, types["task.reminder"])
	assert.True(t, types["task.comment"], "PUT replaces: left out is on")

	rec = humaRequest(t, e, http.MethodPut, path, `{"types":{"no.such.type":false}}`, me, "")
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.False(t, read(me)["task.reminder"], "a refused save changes nothing")
}

// Task 1 belongs to user1; user2 can't see it.
func TestCriaTaskSnooze(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	stranger := humaTokenFor(t, &testuser2)
	const path = "/api/v2/tasks/1/snooze"
	reminders := func() int64 {
		s := db.NewSession()
		defer s.Close()
		n, err := s.Where("task_id = 1").Count(&models.TaskReminder{})
		require.NoError(t, err)
		return n
	}
	before := reminders()

	rec := humaRequest(t, e, http.MethodPost, path, `{"minutes":30}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var out struct {
		Reminder time.Time `json:"reminder"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.WithinDuration(t, time.Now().Add(30*time.Minute), out.Reminder, 10*time.Second)
	assert.Equal(t, before+1, reminders())

	rec = humaRequest(t, e, http.MethodGet, "/api/v2/tasks/1", "", owner, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), out.Reminder.UTC().Format("2006-01-02T15:04:05"), "the task shows the reminder")

	for _, body := range []string{`{"minutes":0}`, `{"minutes":-5}`, `{"minutes":525601}`, `{}`} {
		rec = humaRequest(t, e, http.MethodPost, path, body, owner, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, body)
	}
	rec = humaRequest(t, e, http.MethodPost, path, `{"minutes":30}`, stranger, "")
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	rec = humaRequest(t, e, http.MethodPost, "/api/v2/tasks/999999/snooze", `{"minutes":30}`, owner, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, before+1, reminders())
}

// criaPushFirebase has the server send through a Firebase project, with a
// stand-in for Firebase that takes every message. It returns the code the
// server last sent to a token.
func criaPushFirebase(t *testing.T, project string) (codeFor func(token string) string) {
	t.Helper()
	var mu sync.Mutex
	codes := map[string]string{}
	firebase := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			_, _ = io.WriteString(w, `{"access_token":"test-access","token_type":"Bearer","expires_in":3600}`)
			return
		}
		var sent struct {
			Message struct {
				Token string `json:"token"`
				Data  struct {
					Cria string `json:"cria"`
				} `json:"data"`
			} `json:"message"`
		}
		var inner struct {
			Type string `json:"type"`
			Code string `json:"code"`
		}
		if json.NewDecoder(r.Body).Decode(&sent) == nil && json.Unmarshal([]byte(sent.Message.Data.Cria), &inner) == nil && inner.Type == "cria.confirm" {
			mu.Lock()
			codes[sent.Message.Token] = inner.Code
			mu.Unlock()
		}
		_, _ = io.WriteString(w, `{"name":"projects/x/messages/1"}`)
	}))
	t.Cleanup(firebase.Close)
	push.UseFirebaseAt(t, firebase.URL)
	config.Key("cria.push.fcm.credentialsfile").Set(criatest.FirebaseCredentials(t, project, firebase.URL+"/token"))
	t.Cleanup(func() { config.Key("cria.push.fcm.credentialsfile").Set("") })
	return func(token string) string {
		mu.Lock()
		defer mu.Unlock()
		return codes[token]
	}
}

func TestCriaPushDevices(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	other := humaTokenFor(t, &testuser2)

	t.Run("while the server has no Firebase project", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/push/key", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"fcm_project":""`)
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/devices", `{"token":"token-1"}`, me, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/devices/confirm", `{"token":"token-1","code":"c"}`, me, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	})

	codeFor := criaPushFirebase(t, "cria-test")

	t.Run("the project is told, the file is not", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/push/key", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		// Browsers still can't subscribe: that takes the VAPID keys.
		assert.Contains(t, rec.Body.String(), `"enabled":false,"public_key":"","fcm_project":"cria-test"`)
		assert.NotContains(t, rec.Body.String(), "PRIVATE KEY")
		assert.NotContains(t, rec.Body.String(), "gserviceaccount")
	})

	var id int64
	t.Run("subscribe with the code, and list", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/push/devices", `{"token":"token-1","label":"A phone"}`, me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `{"subscribed":false}`, criaWithoutSchema(t, rec.Body.Bytes()))
		code := codeFor("token-1")
		require.NotEmpty(t, code)
		assert.NotContains(t, rec.Body.String(), code, "the code goes to the phone, not to whoever asked")

		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/devices", `{"token":"token-1"}`, me, "")
		assert.Equal(t, http.StatusTooManyRequests, rec.Code, "one code at a time: "+rec.Body.String())

		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/devices/confirm", `{"token":"token-1","code":"wrong"}`, me, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/devices/confirm", `{"token":"token-1","code":"`+code+`"}`, other, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "someone else with the code: "+rec.Body.String())

		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/devices/confirm", `{"token":"token-1","code":"`+code+`"}`, me, "")
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var sub struct {
			ID    int64  `json:"id"`
			Kind  string `json:"kind"`
			Label string `json:"label"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub))
		id = sub.ID
		assert.Equal(t, "fcm", sub.Kind)
		assert.Equal(t, "A phone", sub.Label)
		assert.NotContains(t, rec.Body.String(), `"token-1"`, "the token is never sent back")

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/push/subscriptions", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"kind":"fcm"`)
		assert.NotContains(t, rec.Body.String(), `"token-1"`, "the token is never sent back")
		rec = humaRequest(t, e, http.MethodGet, "/api/v2/push/subscriptions", "", other, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `[]`, rec.Body.String(), "one's own only")

		// The app sends its token again when it starts: no code then.
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/devices", `{"token":"token-1","label":"A phone"}`, me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"subscribed":true`)
		assert.Contains(t, rec.Body.String(), `"id":`+strconv.FormatInt(id, 10))
	})

	t.Run("what is not a token is refused", func(t *testing.T) {
		for _, body := range []string{`{}`, `{"token":""}`, `{"token":"two words"}`} {
			rec := humaRequest(t, e, http.MethodPost, "/api/v2/push/devices", body, me, "")
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, body)
		}
	})

	t.Run("unsubscribe, as a browser's", func(t *testing.T) {
		path := "/api/v2/push/subscriptions/" + strconv.FormatInt(id, 10)
		rec := humaRequest(t, e, http.MethodDelete, path, "", other, "")
		assert.Equal(t, http.StatusNotFound, rec.Code, "someone else's looks like none")
		rec = humaRequest(t, e, http.MethodDelete, path, "", me, "")
		assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	})

	t.Run("needs authentication", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/push/devices", `{"token":"token-1"}`, "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/push/devices/confirm", `{"token":"token-1","code":"c"}`, "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

// criaWithoutSchema is a JSON object without the "$schema" the API adds.
func criaWithoutSchema(t *testing.T, body []byte) string {
	t.Helper()
	var object map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body, &object))
	delete(object, "$schema")
	out, err := json.Marshal(object)
	require.NoError(t, err)
	return string(out)
}
