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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/push"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"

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
	// How a token is refused, by the token: see refuses.
	refused map[string]string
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

// cria is Cria's own message inside the one Firebase carries.
func (m firebaseMessage) cria(t *testing.T) push.Message {
	t.Helper()
	var inner push.Message
	require.NoError(t, json.Unmarshal([]byte(m.Message.Data["cria"]), &inner))
	return inner
}

func newFirebase(t *testing.T) *firebase {
	t.Helper()
	f := &firebase{refused: map[string]string{}}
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
	push.UseFirebaseAt(t, f.URL)
	return f
}

// refuses has the stand-in refuse a token from now on, in Firebase's words:
// "gone" (it no longer knows the token), "other project", "no token", "bad
// message" (the message's fault, not the token's), "busy", "no such
// project", or "something in between" (a 404 that is not Firebase's).
func (f *firebase) refuses(token, how string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refused[token] = how
}

// pushes are the messages sent, without the codes.
func (f *firebase) pushes(t *testing.T) []firebaseMessage {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var pushes []firebaseMessage
	for _, sent := range f.sent {
		if sent.cria(t).Type != push.TypeConfirm {
			pushes = append(pushes, sent)
		}
	}
	return pushes
}

// codes are the messages that carried a code to the token.
func (f *firebase) codes(t *testing.T, token string) []firebaseMessage {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var codes []firebaseMessage
	for _, sent := range f.sent {
		if sent.Message.Token == token && sent.cria(t).Type == push.TypeConfirm {
			codes = append(codes, sent)
		}
	}
	return codes
}

// useProject has the server send through the project, at the stand-in.
func useProject(t *testing.T, f *firebase, project string) {
	t.Helper()
	config.Key("cria.push.fcm.credentialsfile").Set(criatest.FirebaseCredentials(t, project, f.URL+"/token"))
	t.Cleanup(func() { config.Key("cria.push.fcm.credentialsfile").Set("") })
}

// device subscribes the app as it does: it says its token, gets a code
// through Firebase, and sends the code back.
func device(t *testing.T, f *firebase, userID int64, token string) *push.Subscription {
	t.Helper()
	push.AllowConfirm(userID)
	sub, _, err := push.SubscribeDevice(context.Background(), userID, sessionOf(userID), &push.NewDevice{Token: token, Label: "A phone"})
	require.NoError(t, err)
	require.Nil(t, sub, "a code first")
	codes := f.codes(t, token)
	require.NotEmpty(t, codes)
	sub, err = push.ConfirmDevice(userID, sessionOf(userID), &push.DeviceCode{Token: token, Code: codes[len(codes)-1].cria(t).Code})
	require.NoError(t, err)
	return sub
}

func TestSubscribeDevice(t *testing.T) {
	db.LoadAndAssertFixtures(t)

	_, _, err := push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: "token-1"})
	var notConfigured *push.ErrNotConfigured
	require.ErrorAs(t, err, &notConfigured)
	_, err = push.ConfirmDevice(owner, sessionOf(owner), &push.DeviceCode{Token: "token-1", Code: "code"})
	require.ErrorAs(t, err, &notConfigured)
	assert.Empty(t, push.FCMProject())

	f := newFirebase(t)
	useProject(t, f, "cria-test")
	assert.Equal(t, "cria-test", push.FCMProject())
	assert.True(t, push.Enabled())
	var invalid *push.ErrInvalidSubscription

	t.Run("sends a code to the token, and subscribes nothing yet", func(t *testing.T) {
		const token = "token-1:APA91b_x-y.z"
		sub, _, err := push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: token, Label: "A phone"})
		require.NoError(t, err)
		assert.Nil(t, sub)
		assert.Empty(t, subscriptions(t, owner))

		codes := f.codes(t, token)
		require.Len(t, codes, 1)
		m := codes[0].cria(t)
		assert.Len(t, m.Code, 64)
		assert.Equal(t, owner, m.UserID)
		assert.Empty(t, m.Title)
		// The app is open and waits for it, for ten minutes at most: it
		// need not wake the phone.
		assert.Equal(t, "NORMAL", codes[0].Message.Android.Priority)
		assert.Equal(t, "600s", codes[0].Message.Android.TTL)

		t.Run("another code is not to be had at once", func(t *testing.T) {
			_, _, err := push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: token})
			var tooSoon *push.ErrConfirmTooSoon
			require.ErrorAs(t, err, &tooSoon)
			assert.Len(t, f.codes(t, token), 1)
		})

		t.Run("anything but the code subscribes nothing", func(t *testing.T) {
			for name, try := range map[string]func() (*push.Subscription, error){
				"a wrong code": func() (*push.Subscription, error) {
					return push.ConfirmDevice(owner, sessionOf(owner), &push.DeviceCode{Token: token, Code: "0000"})
				},
				"another token": func() (*push.Subscription, error) {
					return push.ConfirmDevice(owner, sessionOf(owner), &push.DeviceCode{Token: "token-other", Code: m.Code})
				},
				"another login session": func() (*push.Subscription, error) {
					return push.ConfirmDevice(owner, "test-session-other", &push.DeviceCode{Token: token, Code: m.Code})
				},
				"someone else": func() (*push.Subscription, error) {
					return push.ConfirmDevice(stranger, sessionOf(stranger), &push.DeviceCode{Token: token, Code: m.Code})
				},
			} {
				_, err := try()
				require.ErrorAs(t, err, &invalid, name)
			}
			assert.Empty(t, subscriptions(t, owner))
			assert.Empty(t, subscriptions(t, stranger))
		})

		t.Run("the code subscribes the app, once", func(t *testing.T) {
			sub, err := push.ConfirmDevice(owner, sessionOf(owner), &push.DeviceCode{Token: token, Code: m.Code})
			require.NoError(t, err)
			assert.Equal(t, push.KindFCM, sub.Kind)
			assert.Equal(t, "A phone", sub.Label)
			listed := subscriptions(t, owner)
			require.Len(t, listed, 1)
			assert.Equal(t, sub.ID, listed[0].ID)

			_, err = push.ConfirmDevice(owner, sessionOf(owner), &push.DeviceCode{Token: token, Code: m.Code})
			require.ErrorAs(t, err, &invalid)
		})

		t.Run("again with the same token needs no code", func(t *testing.T) {
			again, _, err := push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: token, Label: "The same phone"})
			require.NoError(t, err)
			require.NotNil(t, again)
			assert.Equal(t, subscriptions(t, owner)[0].ID, again.ID)
			assert.Equal(t, "The same phone", again.Label)
			assert.Len(t, f.codes(t, token), 1)
		})
	})

	t.Run("two phones of one person each get a code of their own", func(t *testing.T) {
		const second = "test-session-second-phone"
		s := db.NewSession()
		_, err := s.Insert(&models.Session{ID: second, UserID: owner, TokenHash: "hash-of-the-second-phone", LastActive: time.Now()})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		push.AllowConfirm(owner)
		_, _, err = push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: "token-first-phone"})
		require.NoError(t, err)
		push.AllowConfirm(owner) // ten seconds later
		_, _, err = push.SubscribeDevice(context.Background(), owner, second, &push.NewDevice{Token: "token-second-phone"})
		require.NoError(t, err)

		first := f.codes(t, "token-first-phone")[0].cria(t).Code
		other := f.codes(t, "token-second-phone")[0].cria(t).Code
		// Each phone's code is for its own login session and its own token.
		_, err = push.ConfirmDevice(owner, second, &push.DeviceCode{Token: "token-first-phone", Code: first})
		require.ErrorAs(t, err, &invalid)
		_, err = push.ConfirmDevice(owner, sessionOf(owner), &push.DeviceCode{Token: "token-first-phone", Code: first})
		require.NoError(t, err)
		_, err = push.ConfirmDevice(owner, second, &push.DeviceCode{Token: "token-second-phone", Code: other})
		require.NoError(t, err)
	})

	t.Run("asked for many times at once, one code is sent", func(t *testing.T) {
		push.AllowConfirm(owner)
		var wg sync.WaitGroup
		errs := make([]error, 8)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _, errs[i] = push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: "token-2"})
			}()
		}
		wg.Wait()
		sent := 0
		for _, err := range errs {
			if err == nil {
				sent++
				continue
			}
			var tooSoon *push.ErrConfirmTooSoon
			require.ErrorAs(t, err, &tooSoon)
		}
		assert.Equal(t, 1, sent)
		assert.Len(t, f.codes(t, "token-2"), 1)
	})

	t.Run("is not to be had by someone who knows the token", func(t *testing.T) {
		first := device(t, f, owner, "token-3")
		// The code goes to the phone, not to whoever asked.
		push.AllowConfirm(stranger)
		sub, _, err := push.SubscribeDevice(context.Background(), stranger, sessionOf(stranger), &push.NewDevice{Token: "token-3"})
		require.NoError(t, err)
		assert.Nil(t, sub)
		_, err = push.ConfirmDevice(stranger, sessionOf(stranger), &push.DeviceCode{Token: "token-3", Code: "a guess"})
		require.ErrorAs(t, err, &invalid)
		assert.Empty(t, subscriptions(t, stranger))
		kept := false
		for _, sub := range subscriptions(t, owner) {
			kept = kept || sub.ID == first.ID
		}
		assert.True(t, kept, "it stays with whoever is signed in on the phone")
	})

	t.Run("is not kept from its phone by someone who said it first", func(t *testing.T) {
		push.AllowConfirm(stranger)
		_, _, err := push.SubscribeDevice(context.Background(), stranger, sessionOf(stranger), &push.NewDevice{Token: "token-4"})
		require.NoError(t, err)
		sub := device(t, f, owner, "token-4")
		assert.Equal(t, owner, sub.UserID)
	})

	t.Run("moves with the phone to whoever signs in on it next", func(t *testing.T) {
		first := device(t, f, owner, "token-5")
		moved := device(t, f, stranger, "token-5")
		assert.Equal(t, first.ID, moved.ID)
		assert.Equal(t, stranger, moved.UserID)
		for _, sub := range subscriptions(t, owner) {
			assert.NotEqual(t, first.ID, sub.ID)
		}
	})

	t.Run("is shown as its hash, never as itself", func(t *testing.T) {
		sub := device(t, f, stranger, "token-6")
		shown := sub.Shown()
		sum := sha256.Sum256([]byte("token-6"))
		assert.Equal(t, hex.EncodeToString(sum[:]), shown.Endpoint)
		assert.Equal(t, "token-6", sub.Endpoint, "the stored one is as it was")
		web := (&push.Subscription{Kind: push.KindWeb, Endpoint: "https://push.example.com/a"}).Shown()
		assert.Equal(t, "https://push.example.com/a", web.Endpoint)
	})

	t.Run("needs a login session", func(t *testing.T) {
		_, _, err := push.SubscribeDevice(context.Background(), owner, "", &push.NewDevice{Token: "token-7"})
		var needsSession *push.ErrNeedsSession
		require.ErrorAs(t, err, &needsSession)
		_, err = push.ConfirmDevice(owner, "", &push.DeviceCode{Token: "token-7", Code: "0000"})
		require.ErrorAs(t, err, &needsSession)
	})

	t.Run("takes nothing that is not a token", func(t *testing.T) {
		for _, token := range []string{"", "two words", "https://example.com/a", "line\nbreak", string(make([]byte, 4097))} {
			_, _, err := push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: token})
			require.ErrorAs(t, err, &invalid, token)
		}
	})

	t.Run("a token Firebase does not know is refused", func(t *testing.T) {
		for _, how := range []string{"gone", "other project", "no token"} {
			f.refuses("token-8", how)
			push.AllowConfirm(owner)
			_, _, err := push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: "token-8"})
			require.ErrorAs(t, err, &invalid, how)
		}
	})

	t.Run("a code that could not be sent says so, and can be asked for again", func(t *testing.T) {
		var away *push.ErrFirebaseAway
		for _, how := range []string{"busy", "no such project", "something in between", "bad message"} {
			f.refuses("token-9", how)
			push.AllowConfirm(owner)
			_, _, err := push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: "token-9"})
			require.ErrorAs(t, err, &away, how)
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
	device(t, f, owner, "token-of-the-phone")

	notifyAbout(t, 1)
	notifyAbout(t, 1)

	sent := f.pushes(t)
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
	m := first.cria(t)
	assert.Equal(t, "task.reminder", m.Type)
	assert.EqualValues(t, 1, m.TaskID)
	assert.Equal(t, owner, m.UserID)
	assert.Equal(t, []string{"done", "snooze"}, m.Actions)
	assert.Contains(t, m.Title, "Water the plants")
	assert.Empty(t, m.Code)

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
	// Each was the app's when it subscribed, and is refused from now on.
	refusals := map[string]string{
		"token-alive":   "",
		"token-gone":    "gone",
		"token-other":   "other project",
		"token-junk":    "no token",
		"token-message": "bad message",
		"token-busy":    "busy",
		"token-project": "no such project",
		"token-between": "something in between",
	}
	for token, how := range refusals {
		device(t, f, owner, token)
		f.refuses(token, how)
	}

	push.AllowTest()
	result, err := push.Test(owner)
	require.NoError(t, err)
	assert.Equal(t, &push.Result{Sent: 2, Failed: 4, Removed: 3}, result)
	assert.Len(t, service.received(), 1)
	sent := f.pushes(t)
	require.Len(t, sent, 8)
	for _, message := range sent {
		assert.Equal(t, "NORMAL", message.Message.Android.Priority)
	}

	// A token that will never work with this server is forgotten: one
	// Firebase no longer knows, one of another project, one that is none.
	// No other refusal ends a subscription: not one about the message, and
	// not a 404 that is not about the token, which a wrong project or
	// something in between would answer for every token there is.
	var left []string
	for _, sub := range subscriptions(t, owner) {
		if sub.Kind == push.KindFCM {
			left = append(left, sub.Endpoint)
		}
	}
	assert.ElementsMatch(t, []string{"token-alive", "token-message", "token-busy", "token-project", "token-between"}, left)
}

func TestDeviceEndsWithTheServersProject(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	f := newFirebase(t)
	useProject(t, f, "cria-old")
	subscribe(t, owner, browser(t, service.URL+"/201/browser"))
	device(t, f, owner, "token-old-project")

	useProject(t, f, "cria-new")
	listed := subscriptions(t, owner)
	require.Len(t, listed, 1)
	assert.Equal(t, push.KindWeb, listed[0].Kind)
	device(t, f, owner, "token-new-project")

	push.SweepIsDue()
	notifyAbout(t, 1)
	sent := f.pushes(t)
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
		_, _, err := push.SubscribeDevice(context.Background(), owner, sessionOf(owner), &push.NewDevice{Token: "token"})
		var notConfigured *push.ErrNotConfigured
		require.ErrorAs(t, err, &notConfigured, name)
	}
}
