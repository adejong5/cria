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
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/push"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/notifications"
	"code.vikunja.io/api/pkg/user"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
	"xorm.io/xorm/schemas"
)

func TestMain(m *testing.M) { criatest.Main(m) }

// User 1 owns project 1 and its task 1 (fixtures).
const (
	owner    = int64(1)
	stranger = int64(13)
)

// configure gives the server VAPID keys for the test.
func configure(t *testing.T) {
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
}

// A subscription as a browser makes it, for the endpoint.
func browser(t *testing.T, endpoint string) *push.NewSubscription {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	secret := make([]byte, 16)
	_, err = rand.Read(secret)
	require.NoError(t, err)
	in := &push.NewSubscription{Endpoint: endpoint}
	in.Keys.P256dh = base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	in.Keys.Auth = base64.RawURLEncoding.EncodeToString(secret)
	return in
}

// The login session each user has in the fixtures.
func sessionOf(userID int64) string {
	return fmt.Sprintf("test-session-%d", userID)
}

func subscribe(t *testing.T, userID int64, in *push.NewSubscription) *push.Subscription {
	t.Helper()
	sub, err := push.Subscribe(userID, sessionOf(userID), in)
	require.NoError(t, err)
	return sub
}

func subscriptions(t *testing.T, userID int64) []*push.Subscription {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	subs, err := push.List(s, userID)
	require.NoError(t, err)
	return subs
}

// pushService stands in for a browser vendor's push service.
type pushService struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
}

// It answers each path with the status the path names: /201/a is accepted,
// /410/b is gone.
func newPushService(t *testing.T) *pushService {
	t.Helper()
	service := &pushService{}
	service.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		service.requests = append(service.requests, r)
		service.mu.Unlock()
		var status int
		_, _ = fmt.Sscanf(r.URL.Path, "/%d/", &status)
		w.WriteHeader(status)
	}))
	t.Cleanup(service.Close)
	push.UseHTTPClient(t, service.Client())
	return service
}

func (p *pushService) received() []*http.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*http.Request(nil), p.requests...)
}

// notifyAbout stores a reminder notification for user 1 about a task in the
// project, and runs the listener on the event that stored it.
func notifyAbout(t *testing.T, projectID int64) {
	t.Helper()
	events.ClearDispatchedEvents()
	s := db.NewSession()
	defer s.Close()
	u, err := user.GetUserByID(s, owner)
	require.NoError(t, err)
	require.NoError(t, notifications.Notify(u, &models.ReminderDueNotification{
		User:    u,
		Task:    &models.Task{ID: 1, Title: "Water the plants", ProjectID: projectID},
		Project: &models.Project{ID: projectID, Title: "Home"},
	}, s))
	require.NoError(t, s.Commit())

	stored := events.GetDispatchedEvents((&notifications.NotificationCreatedEvent{}).Name())
	require.Len(t, stored, 1)
	events.TestListener(t, stored[0], &push.Listener{})
}

func TestSubscribe(t *testing.T) {
	db.LoadAndAssertFixtures(t)

	t.Run("refused while the server has no keys", func(t *testing.T) {
		_, err := push.Subscribe(owner, sessionOf(owner), browser(t, "https://push.example.com/a"))
		var notConfigured *push.ErrNotConfigured
		require.ErrorAs(t, err, &notConfigured)
		assert.False(t, push.Enabled())
		assert.Empty(t, push.PublicKey())
	})

	configure(t)
	assert.True(t, push.Enabled())
	assert.NotEmpty(t, push.PublicKey())

	in := browser(t, "https://push.example.com/a")
	in.Label = "Firefox on Linux"
	first := subscribe(t, owner, in)
	assert.Equal(t, push.KindWeb, first.Kind)

	t.Run("again with the same endpoint updates it", func(t *testing.T) {
		in.Label = "Renamed"
		again := subscribe(t, owner, in)
		assert.Equal(t, first.ID, again.ID)
		subs := subscriptions(t, owner)
		require.Len(t, subs, 1)
		assert.Equal(t, "Renamed", subs[0].Label)
	})

	t.Run("it needs a login session", func(t *testing.T) {
		_, err := push.Subscribe(owner, "", browser(t, "https://push.example.com/token"))
		var needsSession *push.ErrNeedsSession
		require.ErrorAs(t, err, &needsSession)
	})

	t.Run("an endpoint or keys the server can't push to", func(t *testing.T) {
		var invalid *push.ErrInvalidSubscription

		for _, endpoint := range []string{"http://push.example.com/a", "push.example.com", "https://user@push.example.com/a", ""} {
			_, err := push.Subscribe(owner, sessionOf(owner), browser(t, endpoint))
			require.ErrorAs(t, err, &invalid, endpoint)
		}

		badKey := browser(t, "https://push.example.com/b")
		badKey.Keys.P256dh = base64.RawURLEncoding.EncodeToString([]byte("not a key"))
		_, err := push.Subscribe(owner, sessionOf(owner), badKey)
		require.ErrorAs(t, err, &invalid)

		badSecret := browser(t, "https://push.example.com/b")
		badSecret.Keys.Auth = "AAAA"
		_, err = push.Subscribe(owner, sessionOf(owner), badSecret)
		require.ErrorAs(t, err, &invalid)
	})

	t.Run("someone else's endpoint moves only with its keys", func(t *testing.T) {
		_, err := push.Subscribe(stranger, sessionOf(stranger), browser(t, in.Endpoint))
		var taken *push.ErrEndpointTaken
		require.ErrorAs(t, err, &taken)
		require.Len(t, subscriptions(t, owner), 1)

		// The same browser, signed in as someone else.
		moved := subscribe(t, stranger, in)
		assert.Equal(t, first.ID, moved.ID)
		assert.Empty(t, subscriptions(t, owner))
		assert.Len(t, subscriptions(t, stranger), 1)
	})

	t.Run("unsubscribing is for one's own", func(t *testing.T) {
		s := db.NewSession()
		defer s.Close()
		var notFound *push.ErrSubscriptionNotFound
		require.ErrorAs(t, push.Unsubscribe(s, owner, first.ID), &notFound)
		require.NoError(t, push.Unsubscribe(s, stranger, first.ID))
		require.NoError(t, s.Commit())
		assert.Empty(t, subscriptions(t, stranger))
	})
}

func TestSubscribeKeepsTheMostRecentlyUsed(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)

	var first *push.Subscription
	for i := range push.MaxSubscriptions {
		sub := subscribe(t, owner, browser(t, fmt.Sprintf("https://push.example.com/%d", i)))
		if i == 0 {
			first = sub
		}
	}
	// The first is the oldest, but the only one a push reached since.
	s := db.NewSession()
	_, err := s.Exec("UPDATE cria_push_subscriptions SET created = ? WHERE id <> ?", time.Now().Add(-time.Hour), first.ID)
	require.NoError(t, err)
	_, err = s.Exec("UPDATE cria_push_subscriptions SET created = ?, last_used = ? WHERE id = ?", time.Now().Add(-48*time.Hour), time.Now(), first.ID)
	require.NoError(t, err)
	_, err = s.Exec("UPDATE cria_push_subscriptions SET created = ? WHERE endpoint = ?", time.Now().Add(-24*time.Hour), "https://push.example.com/1")
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()

	subscribe(t, owner, browser(t, "https://push.example.com/one-more"))

	subs := subscriptions(t, owner)
	require.Len(t, subs, push.MaxSubscriptions)
	endpoints := make([]string, 0, len(subs))
	for _, sub := range subs {
		endpoints = append(endpoints, sub.Endpoint)
	}
	assert.Contains(t, endpoints, "https://push.example.com/0", "used the most recently")
	assert.Contains(t, endpoints, "https://push.example.com/one-more")
	assert.NotContains(t, endpoints, "https://push.example.com/1", "unused the longest")
}

func TestSettings(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	read := func(userID int64) map[string]bool {
		s := db.NewSession()
		defer s.Close()
		settings, err := push.Settings(s, userID)
		require.NoError(t, err)
		return settings
	}
	save := func(settings map[string]bool) error {
		s := db.NewSession()
		defer s.Close()
		if err := push.SaveSettings(s, owner, settings); err != nil {
			return err
		}
		return s.Commit()
	}

	settings := read(owner)
	assert.Len(t, settings, len(push.Types()))
	for _, name := range []string{"task.reminder", "task.comment", "task.assigned", "task.mentioned"} {
		assert.True(t, settings[name], "%s is on by default", name)
	}

	require.NoError(t, save(map[string]bool{"task.comment": false, "task.reminder": true}))
	settings = read(owner)
	assert.False(t, settings["task.comment"])
	assert.True(t, settings["task.reminder"])
	assert.True(t, read(stranger)["task.comment"], "one's own only")

	var unknown *push.ErrUnknownType
	require.ErrorAs(t, save(map[string]bool{"task.comment": true, "no.such.type": false}), &unknown)
	assert.False(t, read(owner)["task.comment"], "a refused save changes nothing")

	require.NoError(t, save(map[string]bool{"task.assigned": false}))
	settings = read(owner)
	assert.True(t, settings["task.comment"], "left out: back to on")
	assert.False(t, settings["task.assigned"])
}

func TestNotificationIsPushed(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	alive := subscribe(t, owner, browser(t, service.URL+"/201/alive"))
	subscribe(t, owner, browser(t, service.URL+"/410/gone"))
	subscribe(t, owner, browser(t, service.URL+"/500/broken"))
	subscribe(t, stranger, browser(t, service.URL+"/201/someone-else"))

	notifyAbout(t, 1)

	requests := service.received()
	paths := make([]string, 0, len(requests))
	for _, r := range requests {
		paths = append(paths, r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "aes128gcm", r.Header.Get("Content-Encoding"), "encrypted for the browser")
		assert.True(t, strings.HasPrefix(r.Header.Get("Authorization"), "vapid t="), "signed with the server's key")
		assert.Equal(t, "high", r.Header.Get("Urgency"), "a reminder")
		assert.Equal(t, "86400", r.Header.Get("TTL"))
	}
	assert.ElementsMatch(t, []string{"/201/alive", "/410/gone", "/500/broken"}, paths, "the user's own subscriptions, once each")

	subs := subscriptions(t, owner)
	endpoints := make([]string, 0, len(subs))
	for _, sub := range subs {
		endpoints = append(endpoints, strings.TrimPrefix(sub.Endpoint, service.URL))
	}
	assert.ElementsMatch(t, []string{"/201/alive", "/500/broken"}, endpoints, "the one the service calls gone is deleted; a failing one is kept")
	require.Equal(t, alive.ID, subs[0].ID, "the one a push reached is the most recently used")
	assert.WithinDuration(t, time.Now(), subs[0].LastUsed, time.Minute)
}

func TestNotificationIsNotPushed(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	subscribe(t, owner, browser(t, service.URL+"/201/alive"))

	t.Run("when its type is turned off", func(t *testing.T) {
		s := db.NewSession()
		require.NoError(t, push.SaveSettings(s, owner, map[string]bool{"task.reminder": false}))
		require.NoError(t, s.Commit())
		s.Close()

		notifyAbout(t, 1)
		assert.Empty(t, service.received())

		s = db.NewSession()
		require.NoError(t, push.SaveSettings(s, owner, nil))
		require.NoError(t, s.Commit())
		s.Close()
	})

	t.Run("about a project the user can't read", func(t *testing.T) {
		s := db.NewSession()
		defer s.Close()
		can, _, err := (&models.Project{ID: 2}).CanRead(s, &user.User{ID: owner})
		require.NoError(t, err)
		require.False(t, can, "fixtures: user 1 has no access to project 2")

		notifyAbout(t, 2)
		assert.Empty(t, service.received())
	})

	t.Run("while the server has no keys, but the sweep still runs", func(t *testing.T) {
		config.Key("cria.push.vapid.privatekey").Set("")
		s := db.NewSession()
		_, err := s.Insert(&push.Setting{UserID: 999_999, Name: "task.comment"})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()

		push.SweepIsDue()
		notifyAbout(t, 1)
		assert.Empty(t, service.received())

		s = db.NewSession()
		defer s.Close()
		left, err := s.Count(&push.Setting{})
		require.NoError(t, err)
		assert.Zero(t, left, "a deleted user's rows go while push is off too")
		kept, err := s.Count(&push.Subscription{})
		require.NoError(t, err)
		assert.EqualValues(t, 1, kept, "subscriptions are kept: the keys may be back in a moment")
	})
}

func TestMessage(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	config.ServicePublicURL.Set("https://cria.example.com/")
	t.Cleanup(func() { config.ServicePublicURL.Set("") })
	reader := &user.User{ID: 1, Username: "user1", Language: "en"}

	t.Run("a reminder", func(t *testing.T) {
		m := push.MessageFor(&notifications.DatabaseNotification{
			ID:   7,
			Name: "task.reminder",
			Notification: &models.ReminderDueNotification{
				Task:    &models.Task{ID: 12, Title: "Water the plants"},
				Project: &models.Project{ID: 1, Title: "Home"},
			},
		}, reader)
		assert.Equal(t, "task.reminder", m.Type)
		assert.Contains(t, m.Title, "Water the plants")
		assert.Equal(t, "https://cria.example.com/tasks/12", m.URL)
		assert.Equal(t, int64(12), m.TaskID)
		assert.Equal(t, int64(7), m.NotificationID)
		assert.Equal(t, reader.ID, m.UserID, "who it is for")
		assert.Equal(t, []string{"done", "snooze"}, m.Actions)
	})

	// The stored row doesn't say who it was sent to, and the title needs it.
	t.Run("an assignment, as stored", func(t *testing.T) {
		stored := func(assignee *user.User) map[string]any {
			raw, err := json.Marshal(&models.TaskAssignedNotification{
				Doer:     &user.User{ID: 2, Username: "user2"},
				Task:     &models.Task{ID: 12, Title: "Water the plants"},
				Assignee: assignee,
				Project:  &models.Project{ID: 1, Title: "Home"},
			})
			require.NoError(t, err)
			row := map[string]any{}
			require.NoError(t, json.Unmarshal(raw, &row))
			return row
		}
		toMe := push.MessageFor(&notifications.DatabaseNotification{Name: "task.assigned", Notification: stored(reader)}, reader)
		assert.Contains(t, toMe.Title, "Water the plants")
		assert.Equal(t, int64(12), toMe.TaskID)

		toOther := push.MessageFor(&notifications.DatabaseNotification{Name: "task.assigned", Notification: stored(&user.User{ID: 3, Username: "user3"})}, reader)
		assert.Contains(t, toOther.Title, "Water the plants")
		assert.Contains(t, toOther.Title, "user3")
		assert.NotEqual(t, toMe.Title, toOther.Title)
	})

	t.Run("a comment shows its text without markup", func(t *testing.T) {
		m := push.MessageFor(&notifications.DatabaseNotification{
			Name: "task.comment",
			Notification: &models.TaskCommentNotification{
				Doer:    &user.User{ID: 2, Username: "user2"},
				Task:    &models.Task{ID: 12, Title: "Water the plants"},
				Comment: &models.TaskComment{Comment: "<p>Done &amp; <strong>dusted</strong>,\n see <a href=\"https://example.com\">here</a></p>" + strings.Repeat("<p>more</p>", 200)},
				Project: &models.Project{ID: 1, Title: "Home"},
			},
		}, reader)
		assert.Contains(t, m.Title, "Water the plants")
		assert.True(t, strings.HasPrefix(m.Body, "Done & dusted, see here more"), m.Body)
		assert.LessOrEqual(t, len([]rune(m.Body)), 300)
		assert.True(t, strings.HasSuffix(m.Body, "…"))
		assert.Empty(t, m.Actions, "only a reminder has buttons")
	})

	t.Run("a stored row missing a part still gives a message", func(t *testing.T) {
		m := push.MessageFor(&notifications.DatabaseNotification{
			Name:         "task.reminder",
			Notification: map[string]any{"task": map[string]any{"id": 12}},
		}, reader)
		assert.Equal(t, "Cria", m.Title)
		assert.Equal(t, int64(12), m.TaskID)
	})

	t.Run("no link without a public URL", func(t *testing.T) {
		config.ServicePublicURL.Set("")
		defer config.ServicePublicURL.Set("https://cria.example.com/")
		m := push.MessageFor(&notifications.DatabaseNotification{
			Name:         "task.reminder",
			Notification: map[string]any{"task": map[string]any{"id": 12}},
		}, reader)
		assert.Empty(t, m.URL, "not a relative one")
		assert.Equal(t, int64(12), m.TaskID, "the app links by the task")
		payload, err := push.Encode(m)
		require.NoError(t, err)
		assert.NotContains(t, string(payload), `"url"`)
	})

	t.Run("a type without a title, about no task", func(t *testing.T) {
		m := push.MessageFor(&notifications.DatabaseNotification{Name: "some.future.type", Notification: map[string]any{"x": 1}}, reader)
		assert.Equal(t, "Cria", m.Title)
		assert.Equal(t, "https://cria.example.com/", m.URL)
		assert.Zero(t, m.TaskID)
	})
}

func TestTestPush(t *testing.T) {
	db.LoadAndAssertFixtures(t)

	_, err := push.Test(owner)
	var notConfigured *push.ErrNotConfigured
	require.ErrorAs(t, err, &notConfigured)

	configure(t)
	service := newPushService(t)
	subscribe(t, owner, browser(t, service.URL+"/201/alive"))
	subscribe(t, owner, browser(t, service.URL+"/404/gone"))
	subscribe(t, owner, browser(t, service.URL+"/429/busy"))

	push.AllowTest()
	result, err := push.Test(owner)
	require.NoError(t, err)
	assert.Equal(t, &push.Result{Sent: 1, Failed: 1, Removed: 1}, result)
	assert.Len(t, subscriptions(t, owner), 2)
	for _, r := range service.received() {
		assert.Equal(t, "normal", r.Header.Get("Urgency"))
	}

	// Each test calls every endpoint, so not one right after another.
	_, err = push.Test(owner)
	var tooSoon *push.ErrTestTooSoon
	require.ErrorAs(t, err, &tooSoon)
	assert.Len(t, service.received(), 3)
}

// JSON writes some characters as six bytes, so a short text can be a long
// message. It is sent without the text that doesn't fit.
func TestMessageFitsInAPush(t *testing.T) {
	m := &push.Message{Type: "task.comment", Title: strings.Repeat("<", 300), Body: strings.Repeat("\x01", 300), URL: "https://cria.example.com/tasks/1", TaskID: 1}
	payload, err := push.Encode(m)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(payload), push.MaxPayload)
	assert.NotContains(t, string(payload), `"body"`)
	assert.Contains(t, string(payload), `"task_id":1`)
	assert.Len(t, m.Title, 300, "the message itself is left as it was")

	short := &push.Message{Type: "task.comment", Title: "Title", Body: "Body"}
	payload, err = push.Encode(short)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"task.comment","title":"Title","body":"Body"}`, string(payload))
}

func TestSnooze(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	events.ClearDispatchedEvents()
	s := db.NewSession()
	defer s.Close()
	doer := &user.User{ID: owner}
	before := &models.Task{ID: 1}
	require.NoError(t, before.ReadOne(s, doer))

	at, err := push.Snooze(s, doer, 1, 15*time.Minute)
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	events.DispatchPending(t.Context(), s)
	assert.WithinDuration(t, time.Now().Add(15*time.Minute), at, 5*time.Second)

	after := &models.Task{ID: 1}
	require.NoError(t, after.ReadOne(s, doer))
	require.Len(t, after.Reminders, len(before.Reminders)+1, "the task's other reminders stay")
	found := false
	for _, reminder := range after.Reminders {
		found = found || reminder.Reminder.Equal(at)
	}
	assert.True(t, found, "the new reminder is at the time returned")
	assert.Equal(t, before.Title, after.Title)
	assert.Equal(t, before.Done, after.Done)
	assert.Equal(t, before.DueDate.Unix(), after.DueDate.Unix())
	assert.Equal(t, before.BucketID, after.BucketID)
	// As any task update: webhooks and the rest hear of it.
	events.AssertDispatched(t, &models.TaskUpdatedEvent{})
}

// A deleted user's subscriptions and settings go with them.
func TestUserDeleted(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	subscribe(t, owner, browser(t, "https://push.example.com/owner"))
	subscribe(t, stranger, browser(t, "https://push.example.com/stranger"))
	s := db.NewSession()
	_, err := s.Insert(&push.Setting{UserID: stranger, Name: "task.comment"}, &push.Setting{UserID: owner, Name: "task.comment"})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()

	s = db.NewSession()
	require.NoError(t, models.DeleteUser(s, &user.User{ID: stranger}))
	require.NoError(t, s.Commit())
	s.Close()

	s = db.NewSession()
	defer s.Close()
	for _, table := range []any{&push.Subscription{}, &push.Setting{}} {
		theirs, err := s.Where("user_id = ?", stranger).Count(table)
		require.NoError(t, err)
		assert.Zero(t, theirs, "%T", table)
		kept, err := s.Where("user_id = ?", owner).Count(table)
		require.NoError(t, err)
		assert.EqualValues(t, 1, kept, "%T of someone else", table)
	}
}

func TestSweep(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	subscribe(t, owner, browser(t, service.URL+"/201/alive"))
	const deleted = int64(999_999)
	subscribe(t, deleted, browser(t, "https://push.example.com/deleted-user"))
	s := db.NewSession()
	_, err := s.Insert(&push.Setting{UserID: deleted, Name: "task.comment"}, &push.Setting{UserID: owner, Name: "task.comment"})
	require.NoError(t, err)
	// A session of the deleted user, which upstream's own cleanup would get to.
	_, err = s.Insert(&models.Session{ID: sessionOf(deleted), UserID: deleted, TokenHash: "deleted-user", LastActive: time.Now()})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()

	// The listener sweeps along the way, once a day.
	push.SweepIsDue()
	notifyAbout(t, 1)

	assert.Empty(t, subscriptions(t, deleted))
	assert.Len(t, subscriptions(t, owner), 1)
	s = db.NewSession()
	defer s.Close()
	left, err := s.Count(&push.Setting{})
	require.NoError(t, err)
	assert.EqualValues(t, 1, left)
	left, err = s.Count(&push.Subscription{})
	require.NoError(t, err)
	assert.EqualValues(t, 1, left)
	assert.WithinDuration(t, time.Now(), push.LastSwept(), time.Minute)
}

// A subscription lasts as long as the login session it was made in.
func TestSubscriptionEndsWithItsSession(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	subscribe(t, owner, browser(t, service.URL+"/201/signed-out"))

	// A second session of the same user, on another device.
	s := db.NewSession()
	other, err := models.CreateSession(s, owner, "another device", "", false, nil)
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()
	_, err = push.Subscribe(owner, other.ID, browser(t, service.URL+"/201/still-in"))
	require.NoError(t, err)
	require.Len(t, subscriptions(t, owner), 2)

	// Signing out of the first.
	s = db.NewSession()
	_, err = models.DeleteSessionByID(s, sessionOf(owner))
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()

	subs := subscriptions(t, owner)
	require.Len(t, subs, 1, "no longer listed")
	assert.Equal(t, service.URL+"/201/still-in", subs[0].Endpoint)

	push.SweepIsDue()
	notifyAbout(t, 1)
	requests := service.received()
	require.Len(t, requests, 1, "and no longer pushed to")
	assert.Equal(t, "/201/still-in", requests[0].URL.Path)

	s = db.NewSession()
	defer s.Close()
	left, err := s.Count(&push.Subscription{})
	require.NoError(t, err)
	assert.EqualValues(t, 1, left, "the sweep deletes it")
}

// The limit holds for a subscription that moves in from another user too.
func TestMovedSubscriptionCountsToTheLimit(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	for i := range push.MaxSubscriptions {
		subscribe(t, owner, browser(t, fmt.Sprintf("https://push.example.com/%d", i)))
	}
	theirs := browser(t, "https://push.example.com/shared-browser")
	subscribe(t, stranger, theirs)

	// Older than all of the owner's, so "unused the longest" among them.
	s := db.NewSession()
	_, err := s.Exec("UPDATE cria_push_subscriptions SET created = ? WHERE user_id = ?", time.Now().Add(-time.Hour), stranger)
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()

	moved := subscribe(t, owner, theirs)

	subs := subscriptions(t, owner)
	assert.Len(t, subs, push.MaxSubscriptions)
	ids := make([]int64, 0, len(subs))
	for _, sub := range subs {
		ids = append(ids, sub.ID)
	}
	assert.Contains(t, ids, moved.ID, "the one just saved is never the one dropped")
	assert.Empty(t, subscriptions(t, stranger))
}

// Two requests with the same new endpoint both end with the one subscription.
func TestSubscribeTwiceAtOnce(t *testing.T) {
	if db.Type() == schemas.SQLITE {
		// The tests' in-memory SQLite database refuses a second connection
		// while one writes, where a real one waits. The Postgres run covers this.
		t.Skip("needs a database that takes two writers")
	}
	db.LoadAndAssertFixtures(t)
	configure(t)
	in := browser(t, "https://push.example.com/twice")

	ids := make([]int64, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var sub *push.Subscription
			if sub, errs[i] = push.Subscribe(owner, sessionOf(owner), in); errs[i] == nil {
				ids[i] = sub.ID
			}
		}()
	}
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Equal(t, ids[0], ids[1])
	assert.Len(t, subscriptions(t, owner), 1)
}

// A push service only takes messages signed with the key a browser
// subscribed with. After the server's keys change, the old subscriptions are
// not pushed to, not listed, and swept.
func TestSubscriptionEndsWithTheServersKeys(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	subscribe(t, owner, browser(t, service.URL+"/201/old-keys"))

	configure(t) // a new pair
	assert.Empty(t, subscriptions(t, owner))
	subscribe(t, owner, browser(t, service.URL+"/201/new-keys"))

	push.SweepIsDue()
	notifyAbout(t, 1)
	requests := service.received()
	require.Len(t, requests, 1)
	assert.Equal(t, "/201/new-keys", requests[0].URL.Path)

	s := db.NewSession()
	defer s.Close()
	left, err := s.Count(&push.Subscription{})
	require.NoError(t, err)
	assert.EqualValues(t, 1, left)
}

// The same browser subscribing again after the keys changed is current again.
func TestSubscribingAgainAfterTheKeysChanged(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	in := browser(t, "https://push.example.com/same-endpoint")
	first := subscribe(t, owner, in)

	configure(t)
	again := subscribe(t, owner, in)
	assert.Equal(t, first.ID, again.ID)
	assert.Len(t, subscriptions(t, owner), 1)
}

// Two saves of one user's settings at once both work, and one of them stands.
func TestSaveSettingsTwiceAtOnce(t *testing.T) {
	if db.Type() == schemas.SQLITE {
		t.Skip("needs a database that takes two writers, see TestSubscribeTwiceAtOnce")
	}
	db.LoadAndAssertFixtures(t)

	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := db.NewWriteSession()
			if err != nil {
				errs[i] = err
				return
			}
			defer s.Close()
			if errs[i] = push.SaveSettings(s, owner, map[string]bool{"task.comment": false, "task.assigned": false}); errs[i] == nil {
				errs[i] = s.Commit()
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	s := db.NewSession()
	defer s.Close()
	settings, err := push.Settings(s, owner)
	require.NoError(t, err)
	assert.False(t, settings["task.comment"])
	assert.False(t, settings["task.assigned"])
	assert.True(t, settings["task.reminder"])
}

// Two snoozes of one task at once both keep their reminder.
func TestSnoozeTwiceAtOnce(t *testing.T) {
	if db.Type() == schemas.SQLITE {
		t.Skip("needs a database that takes two writers, see TestSubscribeTwiceAtOnce")
	}
	db.LoadAndAssertFixtures(t)
	doer := &user.User{ID: owner}
	count := func() int {
		s := db.NewSession()
		defer s.Close()
		task := &models.Task{ID: 1}
		require.NoError(t, task.ReadOne(s, doer))
		return len(task.Reminders)
	}
	before := count()

	errs := make([]error, 3)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := db.NewWriteSession()
			if err != nil {
				errs[i] = err
				return
			}
			defer s.Close()
			defer events.CleanupPending(s)
			if _, errs[i] = push.Snooze(s, doer, 1, time.Duration(i+1)*time.Hour); errs[i] == nil {
				errs[i] = s.Commit()
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, before+len(errs), count())
}

// Push services refuse a sender that doesn't say who it is with a mailto: or
// https: address, so without one push stays off.
func TestEnabledNeedsASubject(t *testing.T) {
	configure(t)
	subject := config.Key("cria.push.vapid.subject")
	t.Cleanup(func() { config.ServicePublicURL.Set("") })

	for _, c := range []struct {
		subject, publicURL string
		enabled            bool
	}{
		{"mailto:admin@example.com", "", true},
		{"https://cria.example.com/contact", "", true},
		{"", "https://cria.example.com/", true},
		{"", "http://cria.example.com/", false},
		{"", "", false},
		{"admin@example.com", "https://cria.example.com/", false},
		{"mailto:", "https://cria.example.com/", false},
	} {
		subject.Set(c.subject)
		config.ServicePublicURL.Set(c.publicURL)
		assert.Equal(t, c.enabled, push.Enabled(), "subject %q, public URL %q", c.subject, c.publicURL)
	}
}

// In the fixtures, user 1 is due their overdue reminder at 9:00 UTC, and on
// 1 December 2018 tasks 6 and 5 (in that order) are overdue for them.
var overdueTime = time.Date(2018, time.December, 1, 9, 0, 0, 0, time.UTC)

// overdueEvents runs the job at the time and returns what it dispatched.
func overdueEvents(t *testing.T, now time.Time) []*push.OverdueEvent {
	t.Helper()
	events.ClearDispatchedEvents()
	count, err := push.OverdueAt(now)
	require.NoError(t, err)
	dispatched := events.GetDispatchedEvents((&push.OverdueEvent{}).Name())
	require.Len(t, dispatched, count)
	out := make([]*push.OverdueEvent, 0, count)
	for _, event := range dispatched {
		overdue, is := event.(*push.OverdueEvent)
		require.True(t, is)
		out = append(out, overdue)
	}
	return out
}

func overdueMessage(t *testing.T, event *push.OverdueEvent) *push.Message {
	t.Helper()
	m, err := push.OverdueMessage(event)
	require.NoError(t, err)
	return m
}

func change(t *testing.T, do func(s *xorm.Session) error) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	require.NoError(t, do(s))
	require.NoError(t, s.Commit())
}

func TestOverdueTasksArePushed(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	configure(t)
	service := newPushService(t)
	subscribe(t, owner, browser(t, service.URL+"/201/alive"))
	subscribe(t, owner, browser(t, service.URL+"/410/gone"))
	config.ServicePublicURL.Set("https://cria.example.com/")
	t.Cleanup(func() { config.ServicePublicURL.Set("") })

	dispatched := overdueEvents(t, overdueTime)
	require.Len(t, dispatched, 1, "with no mailer set up")
	event := dispatched[0]
	assert.Equal(t, owner, event.UserID)
	assert.Equal(t, []int64{6, 5}, event.TaskIDs, "the one overdue longest first")
	assert.Equal(t, 2, event.Total)

	t.Run("the summary", func(t *testing.T) {
		m := overdueMessage(t, event)
		require.NotNil(t, m)
		assert.Equal(t, push.TypeOverdue, m.Type)
		assert.Equal(t, "Your overdue tasks", m.Title)
		assert.Equal(t, "task #6 lower due date, task #5 higher due date", m.Body)
		assert.Equal(t, "https://cria.example.com/", m.URL)
		assert.Zero(t, m.TaskID)
		assert.Equal(t, owner, m.UserID, "who it is for")
		assert.Empty(t, m.Actions)

		// More than it lists: the rest are counted.
		m = overdueMessage(t, &push.OverdueEvent{UserID: owner, TaskIDs: []int64{6, 5}, Total: 40})
		assert.Equal(t, "task #6 lower due date, task #5 higher due date +38", m.Body)
	})

	t.Run("it is sent to the user's browsers", func(t *testing.T) {
		events.TestListener(t, event, &push.OverdueListener{})
		requests := service.received()
		require.Len(t, requests, 2)
		for _, r := range requests {
			assert.Equal(t, "normal", r.Header.Get("Urgency"), "no reminder")
		}
		assert.Len(t, subscriptions(t, owner), 1, "the one the service calls gone is deleted")
	})

	t.Run("one task", func(t *testing.T) {
		// Done since the job looked.
		change(t, func(s *xorm.Session) error {
			_, err := s.ID(6).Cols("done").Update(&models.Task{Done: true})
			return err
		})
		m := overdueMessage(t, event)
		require.NotNil(t, m)
		assert.Equal(t, `Task "task #5 higher due date" (Test1) is overdue`, m.Title)
		assert.Empty(t, m.Body)
		assert.Equal(t, int64(5), m.TaskID)
		assert.Equal(t, "https://cria.example.com/tasks/5", m.URL)
		assert.Equal(t, owner, m.UserID, "its buttons are for them only")
		assert.Equal(t, []string{"done", "snooze"}, m.Actions)

		dispatched := overdueEvents(t, overdueTime)
		require.Len(t, dispatched, 1)
		assert.Equal(t, []int64{5}, dispatched[0].TaskIDs)
	})

	t.Run("the named ones are done, others are not", func(t *testing.T) {
		m := overdueMessage(t, &push.OverdueEvent{UserID: owner, TaskIDs: []int64{6}, Total: 60})
		require.NotNil(t, m)
		assert.Equal(t, "Your overdue tasks", m.Title)
		assert.Empty(t, m.Body)
	})

	t.Run("none left", func(t *testing.T) {
		change(t, func(s *xorm.Session) error {
			_, err := s.ID(5).Cols("done").Update(&models.Task{Done: true})
			return err
		})
		assert.Nil(t, overdueMessage(t, event))
		assert.Empty(t, overdueEvents(t, overdueTime))
	})
}

func TestOverdueTasksAreNotPushed(t *testing.T) {
	setup := func(t *testing.T) *pushService {
		db.LoadAndAssertFixtures(t)
		configure(t)
		service := newPushService(t)
		subscribe(t, owner, browser(t, service.URL+"/201/alive"))
		return service
	}
	event := &push.OverdueEvent{UserID: owner, TaskIDs: []int64{6, 5}, Total: 2}

	t.Run("at another time of day", func(t *testing.T) {
		setup(t)
		assert.Empty(t, overdueEvents(t, overdueTime.Add(-time.Minute)))
		assert.Empty(t, overdueEvents(t, overdueTime.Add(time.Minute)))
		assert.Len(t, overdueEvents(t, overdueTime.Add(30*time.Second)), 1, "any moment of the minute")
	})

	t.Run("to someone without a subscription", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		configure(t)
		assert.Empty(t, overdueEvents(t, overdueTime))
		service := newPushService(t)
		subscribe(t, stranger, browser(t, service.URL+"/201/someone-else"))
		assert.Empty(t, overdueEvents(t, overdueTime))
	})

	t.Run("to someone whose subscriptions are no longer used", func(t *testing.T) {
		setup(t)
		// Made with keys the server no longer has.
		configure(t)
		assert.Empty(t, overdueEvents(t, overdueTime))

		// Or in a login session that has ended.
		setup(t)
		require.Len(t, overdueEvents(t, overdueTime), 1)
		change(t, func(s *xorm.Session) error {
			_, err := s.Where("id = ?", sessionOf(owner)).Delete(&models.Session{})
			return err
		})
		assert.Empty(t, overdueEvents(t, overdueTime))
	})

	t.Run("while push is not set up", func(t *testing.T) {
		service := setup(t)
		config.Key("cria.push.vapid.privatekey").Set("")
		assert.Empty(t, overdueEvents(t, overdueTime))
		events.TestListener(t, event, &push.OverdueListener{})
		assert.Empty(t, service.received())
	})

	t.Run("when the type is turned off", func(t *testing.T) {
		service := setup(t)
		change(t, func(s *xorm.Session) error {
			return push.SaveSettings(s, owner, map[string]bool{push.TypeOverdue: false})
		})
		assert.Empty(t, overdueEvents(t, overdueTime), "the job doesn't ask about them")
		// Also when it was turned off after the job looked.
		events.TestListener(t, event, &push.OverdueListener{})
		assert.Empty(t, service.received())

		// Other types don't turn it off, and it comes back.
		change(t, func(s *xorm.Session) error {
			return push.SaveSettings(s, owner, map[string]bool{"task.reminder": false})
		})
		assert.Len(t, overdueEvents(t, overdueTime), 1)
		events.TestListener(t, event, &push.OverdueListener{})
		assert.Len(t, service.received(), 1)
	})

	t.Run("when the user turned overdue reminders off", func(t *testing.T) {
		service := setup(t)
		change(t, func(s *xorm.Session) error {
			_, err := s.ID(owner).Cols("overdue_tasks_reminders_enabled").Update(&user.User{OverdueTasksRemindersEnabled: false})
			return err
		})
		assert.Empty(t, overdueEvents(t, overdueTime))
		// Also when it was turned off after the job looked.
		events.TestListener(t, event, &push.OverdueListener{})
		assert.Empty(t, service.received())
	})

	t.Run("about a task the user can no longer read", func(t *testing.T) {
		setup(t)
		// Task 34 is in project 20, which user 1 has nothing to do with.
		assert.Nil(t, overdueMessage(t, &push.OverdueEvent{UserID: owner, TaskIDs: []int64{34}, Total: 1}))
		m := overdueMessage(t, &push.OverdueEvent{UserID: owner, TaskIDs: []int64{34, 5}, Total: 2})
		require.NotNil(t, m)
		assert.Equal(t, int64(5), m.TaskID, "only the one they can read")
	})

	t.Run("to a user who is gone", func(t *testing.T) {
		setup(t)
		assert.Nil(t, overdueMessage(t, &push.OverdueEvent{UserID: 999999, TaskIDs: []int64{5}, Total: 1}))
	})
}

func TestOverdueIsATypeToTurnOff(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	assert.Contains(t, push.Types(), push.TypeOverdue)
	assert.IsIncreasing(t, push.Types())
	s := db.NewSession()
	defer s.Close()
	settings, err := push.Settings(s, owner)
	require.NoError(t, err)
	assert.True(t, settings[push.TypeOverdue], "on by default")
}
