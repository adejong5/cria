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

package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/notifications"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/utils"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/ThreeDotsLabs/watermill/message"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// Message is what a browser's service worker receives, as JSON.
type Message struct {
	// Type is the notification's name, like "task.reminder", or TypeTest.
	Type  string `json:"type"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	// URL is where a click leads: the task, or else the app. Left out when
	// the server has no public URL configured; the app then knows best.
	URL            string `json:"url,omitempty"`
	TaskID         int64  `json:"task_id,omitempty"`
	NotificationID int64  `json:"notification_id,omitempty"`
	// UserID is who the push is for. A browser holds one person's
	// subscription and may have another signed in by the time a button is
	// pressed: the app acts on a push only for the person it was sent to.
	UserID int64 `json:"user_id,omitempty"`
	// Actions are the buttons to show: "done" and "snooze" on a reminder.
	// The apps write their labels.
	Actions []string `json:"actions,omitempty"`
	// Code is what the Android app sends back to show that a registration
	// token is its own (TypeConfirm), and in no other message.
	Code string `json:"code,omitempty"`
}

// TypeTest is the type of a test push.
const TypeTest = "cria.test"

const (
	typeReminder = "task.reminder"
	// maxText is how many characters of a title or a body are sent: more
	// than a notification shows.
	maxText = 300
	// maxPayload is how long the message may be as JSON. A push carries at
	// most 4096 bytes, encryption included.
	maxPayload = 3000
	// A push waits this long for a device that is offline, then is dropped.
	timeToLive = 24 * time.Hour
	// sendTimeout is how long one push service gets to answer.
	sendTimeout = 10 * time.Second
)

var (
	clientMu sync.Mutex
	client   *http.Client
)

// httpClient is the client all pushes are sent with, made on first use and
// kept, so connections to the few push services are reused. An endpoint is a
// URL a user gave, so the client refuses private addresses, as upstream's
// webhooks do. Tests replace it.
func httpClient() *http.Client {
	clientMu.Lock()
	defer clientMu.Unlock()
	if client == nil {
		client = utils.NewSSRFSafeHTTPClient()
	}
	return client
}

// Listener pushes every notification stored for a user to their
// subscriptions. It runs on upstream's event queue, never in the request
// that caused the notification.
type Listener struct{}

// Name defines the name for the listener
func (*Listener) Name() string { return "cria.push.notification" }

// Handle is executed when a notification was stored. It never returns an
// error for a push that failed: the queue would run it again and push twice
// to the subscriptions that worked.
func (*Listener) Handle(msg *message.Message) error {
	// Also while push is off: what a deleted user left behind still goes.
	defer sweepIfDue()
	if !Enabled() {
		return nil
	}
	var event notifications.NotificationCreatedEvent
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return err
	}
	what := "Notification " + strconv.FormatInt(event.NotificationID, 10)
	subs, m, err := prepare(&event)
	if err != nil {
		log.Errorf("[Cria push] %s: %s", what, err)
		return nil
	}
	send(subs, m, what)
	return nil
}

// send pushes a prepared message to its subscriptions and stores what came
// of it. What fails is logged under label, never returned: the queue would
// run the listener again and push twice to the subscriptions that worked.
func send(subs []*Subscription, m *Message, label string) {
	if len(subs) == 0 || m == nil {
		return
	}
	outcomes, err := deliver(subs, m)
	if err != nil {
		log.Errorf("[Cria push] %s: %s", label, err)
		return
	}
	if _, err := record(outcomes); err != nil {
		log.Errorf("[Cria push] %s: store the outcome: %s", label, err)
	}
}

// recipient is the user a push goes to, or nil for one who gets none: deleted,
// disabled or locked. That is no error, and nothing to fix.
func recipient(s *xorm.Session, userID int64) (*user.User, error) {
	u, err := user.GetUserByID(s, userID)
	if user.IsErrUserDoesNotExist(err) || user.IsErrAccountDisabled(err) || user.IsErrAccountLocked(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the user: %w", err)
	}
	return u, nil
}

// taskActions are the buttons of a push about a task that is due: a new
// slice each time, a message's own to change.
func taskActions() []string { return []string{"done", "snooze"} }

// taskURL is the link to a task, or empty without a public URL: never a
// relative one.
func taskURL(taskID int64) string {
	base := config.ServicePublicURL.GetString()
	if base == "" {
		return ""
	}
	return base + "tasks/" + strconv.FormatInt(taskID, 10)
}

// prepare reads what to push for a stored notification and where to: nothing
// when the user doesn't get this one. Its database session ends before
// anything is sent, so no transaction waits on a push service.
func prepare(event *notifications.NotificationCreatedEvent) ([]*Subscription, *Message, error) {
	s := db.NewSession()
	defer s.Close()

	// The cheap question first: most notifications are for someone with no
	// subscription, and end here after one query.
	subs, err := List(s, event.UserID)
	if err != nil {
		return nil, nil, fmt.Errorf("read the subscriptions: %w", err)
	}
	if len(subs) == 0 {
		return nil, nil, nil
	}
	dbn, err := notifications.GetNotificationByID(s, event.NotificationID)
	if err != nil {
		return nil, nil, fmt.Errorf("read the notification: %w", err)
	}
	// The event names the user; the stored row decides.
	if dbn == nil || dbn.NotifiableID != event.UserID {
		return nil, nil, nil
	}
	wanted, err := wants(s, dbn.NotifiableID, dbn.Name)
	if err != nil {
		return nil, nil, fmt.Errorf("read the settings: %w", err)
	}
	if !wanted {
		return nil, nil, nil
	}
	u, err := recipient(s, dbn.NotifiableID)
	if err != nil {
		return nil, nil, err
	}
	if u == nil {
		return nil, nil, nil
	}
	// As the notification list does: no push about a project the user can no
	// longer read.
	canRead, err := models.CanReadNotification(s, u, dbn)
	if err != nil {
		return nil, nil, fmt.Errorf("check access to the notification: %w", err)
	}
	if !canRead {
		return nil, nil, nil
	}
	return subs, messageFor(dbn, u), nil
}

// messageFor writes the push for a stored notification, sent to u.
func messageFor(dbn *notifications.DatabaseNotification, u *user.User) *Message {
	m := &Message{
		Type:           dbn.Name,
		Title:          "Cria",
		URL:            config.ServicePublicURL.GetString(),
		NotificationID: dbn.ID,
		UserID:         u.ID,
	}
	raw, err := json.Marshal(dbn.Notification)
	if err != nil {
		return m
	}
	if title := titleOf(dbn.Name, raw, u); title != "" {
		m.Title = shorten(title)
	}

	// Most notifications are about a task; a comment has text to show.
	var about struct {
		Task *struct {
			ID int64 `json:"id"`
		} `json:"task"`
		Comment *struct {
			Comment string `json:"comment"`
		} `json:"comment"`
	}
	if err := json.Unmarshal(raw, &about); err != nil {
		return m
	}
	if about.Task != nil && about.Task.ID > 0 {
		m.TaskID = about.Task.ID
		m.URL = taskURL(about.Task.ID)
		if dbn.Name == typeReminder {
			m.Actions = taskActions()
		}
	}
	if about.Comment != nil {
		m.Body = shorten(cria.PlainText(about.Comment.Comment))
	}
	return m
}

// titleOf is the notification's one-line title in the user's language, as
// its mail's subject and the notification feed have it. Empty when the type
// has none.
func titleOf(name string, raw []byte, u *user.User) (title string) {
	typed, known := notifications.Lookup(name)
	if !known {
		return ""
	}
	titler, has := typed.(notifications.Titler)
	if !has || json.Unmarshal(raw, typed) != nil {
		return ""
	}
	// An assignment's title depends on who reads it, and the stored row
	// doesn't say: it was sent to u. The notification feed does the same.
	if assigned, is := typed.(*models.TaskAssignedNotification); is {
		assigned.Target = u
	}
	// A title is built from the stored payload's parts (its task, its
	// project). A row stored without one of them must not stop the push.
	defer func() {
		if failed := recover(); failed != nil {
			log.Errorf("[Cria push] The title of a %s notification could not be written: %v", name, failed)
			title = ""
		}
	}()
	return titler.ToTitle(u.Lang())
}

func shorten(text string) string {
	if utf8.RuneCountInString(text) <= maxText {
		return text
	}
	return string([]rune(text)[:maxText-1]) + "…"
}

// Result counts what became of a message sent to a user's subscriptions.
type Result struct {
	Sent    int `json:"sent" doc:"Subscriptions the push service accepted the message for."`
	Failed  int `json:"failed" doc:"Subscriptions the message could not be sent to this time."`
	Removed int `json:"removed" doc:"Subscriptions the push service says are gone, now deleted."`
}

// Test sends a test message to all of the user's subscriptions and reports
// how it went. Unlike a notification's push it runs in the request, which is
// its point. It opens its own database sessions, none of them while sending.
func Test(userID int64) (*Result, error) {
	if !Enabled() {
		return nil, &ErrNotConfigured{}
	}
	if !testAllowed(userID, time.Now()) {
		return nil, &ErrTestTooSoon{}
	}
	s := db.NewSession()
	subs, err := List(s, userID)
	s.Close()
	if err != nil {
		return nil, err
	}
	outcomes, err := deliver(subs, &Message{
		Type:   TypeTest,
		Title:  "Cria",
		Body:   "Push notifications are working.",
		URL:    config.ServicePublicURL.GetString(),
		UserID: userID,
	})
	if err != nil {
		return nil, err
	}
	// The pushes are out. If storing the outcome fails, the test still
	// worked, and the counts are still true.
	result, err := record(outcomes)
	if err != nil {
		log.Errorf("[Cria push] Test for user %d: store the outcome: %s", userID, err)
	}
	return result, nil
}

// encode writes the message as JSON that fits in a push. Text that would
// make it too long is dropped: first the body, then all but the start of the
// title. The count of characters alone doesn't bound it, since JSON writes
// some characters as six bytes.
func encode(m *Message) ([]byte, error) {
	fit := *m
	for {
		payload, err := json.Marshal(&fit)
		if err != nil || len(payload) <= maxPayload {
			return payload, err
		}
		switch {
		case fit.Body != "":
			fit.Body = ""
		case utf8.RuneCountInString(fit.Title) > 60:
			fit.Title = string([]rune(fit.Title)[:59]) + "…"
		default:
			return nil, fmt.Errorf("the message is %d bytes without its text, over the %d a push carries", len(payload), maxPayload)
		}
	}
}

// TestEvery is how often one user may send a test. Each test makes the
// server call every one of the user's endpoints.
const TestEvery = 10 * time.Second

var (
	testMu   sync.Mutex
	lastTest = map[int64]time.Time{}
)

func testAllowed(userID int64, now time.Time) bool {
	testMu.Lock()
	defer testMu.Unlock()
	if now.Sub(lastTest[userID]) < TestEvery {
		return false
	}
	// Forget who tested long ago, so the map stays small.
	for id, at := range lastTest {
		if now.Sub(at) >= TestEvery {
			delete(lastTest, id)
		}
	}
	lastTest[userID] = now
	return true
}

// outcome is what became of the message for one subscription.
type outcome struct {
	sub    *Subscription
	status int // the push service's answer; 0 with err
	err    error
}

// deliver pushes one message to each subscription, all at once, and waits
// for the push services' answers. It doesn't touch the database. It fails
// only when the message can't be written; then nothing was sent.
func deliver(subs []*Subscription, m *Message) ([]outcome, error) {
	if len(subs) == 0 {
		return nil, nil
	}
	payload, err := encode(m)
	if err != nil {
		return nil, fmt.Errorf("write the message: %w", err)
	}
	urgent := m.Type == typeReminder // wake a sleeping device
	options := &webpush.Options{
		HTTPClient:      httpClient(),
		Subscriber:      subject(),
		VAPIDPublicKey:  strings.TrimSpace(keyVAPIDPublic.GetString()),
		VAPIDPrivateKey: strings.TrimSpace(keyVAPIDPrivate.GetString()),
		TTL:             int(timeToLive.Seconds()),
		Urgency:         webpush.UrgencyNormal,
	}
	if urgent {
		options.Urgency = webpush.UrgencyHigh
	}

	// The project the app's subscriptions were listed under, for all of them.
	firebase := fcm()

	// A user has at most MaxSubscriptions, so this many requests at once.
	outcomes := make([]outcome, len(subs))
	var wg sync.WaitGroup
	for i, sub := range subs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var status int
			var err error
			if sub.Kind == KindFCM {
				status, err = sendFCM(context.Background(), firebase, payload, sub, urgent, timeToLive)
			} else {
				// Its own copy: the library pads the message in place.
				status, err = sendOne(bytes.Clone(payload), sub, options)
			}
			outcomes[i] = outcome{sub: sub, status: status, err: err}
		}()
	}
	wg.Wait()
	return outcomes, nil
}

// record counts the outcomes and stores what they mean: a subscription the
// push service reports gone (404, 410) is deleted, and one that was reached
// is marked used. The counts come back also when storing fails.
func record(outcomes []outcome) (*Result, error) {
	result := &Result{}
	var gone, used []int64
	now := time.Now()
	for _, o := range outcomes {
		switch {
		case o.err != nil:
			result.Failed++
			log.Warningf("[Cria push] Subscription %d: %s", o.sub.ID, o.err)
		case o.status == http.StatusNotFound || o.status == http.StatusGone:
			result.Removed++
			gone = append(gone, o.sub.ID)
		case o.status < 200 || o.status > 299:
			result.Failed++
			log.Warningf("[Cria push] Subscription %d: the push service answered %d", o.sub.ID, o.status)
		default:
			result.Sent++
			// Kept to the day: one write a day for each subscription, not
			// one for each push.
			if now.Sub(o.sub.LastUsed) > 24*time.Hour {
				used = append(used, o.sub.ID)
			}
		}
	}
	if len(gone) == 0 && len(used) == 0 {
		return result, nil
	}

	s := db.NewSession()
	defer s.Close()
	if len(gone) > 0 {
		if _, err := s.In("id", gone).Delete(&Subscription{}); err != nil {
			_ = s.Rollback()
			return result, err
		}
	}
	if len(used) > 0 {
		if _, err := s.In("id", used).Cols("last_used").Update(&Subscription{LastUsed: now}); err != nil {
			_ = s.Rollback()
			return result, err
		}
	}
	return result, s.Commit()
}

func sendOne(payload []byte, sub *Subscription, options *webpush.Options) (status int, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys:     webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, options)
	if err != nil {
		// Without the endpoint: its URL is the subscription's address.
		return 0, fmt.Errorf("could not reach the push service: %w", stripURL(err))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096)) // so the connection can be reused
	return resp.StatusCode, nil
}

// stripURL takes the URL out of an HTTP client's error, leaving what went
// wrong.
func stripURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

// sortByUse puts the most recently used first. Times are kept to the second,
// so ties are common: then one a push has reached comes before one that only
// subscribed, and a newer row before an older.
func sortByUse(subs []*Subscription) {
	sort.Slice(subs, func(i, j int) bool {
		a, b := subs[i], subs[j]
		if at, bt := a.usedAt(), b.usedAt(); !at.Equal(bt) {
			return at.After(bt)
		}
		if a.LastUsed.IsZero() != b.LastUsed.IsZero() {
			return !a.LastUsed.IsZero()
		}
		return a.ID > b.ID
	})
}

var (
	sweepMu   sync.Mutex
	sweeping  bool
	lastSwept time.Time
)

// sweepIfDue runs Sweep at most once a day, in its own transaction, after a
// notification was handled. A day counts from the last sweep that worked: a
// failed one is logged and tried again with the next notification.
func sweepIfDue() {
	sweepMu.Lock()
	due := !sweeping && time.Since(lastSwept) > 24*time.Hour
	sweeping = sweeping || due
	sweepMu.Unlock()
	if !due {
		return
	}

	s := db.NewSession()
	defer s.Close()
	err := Sweep(s)
	if err == nil {
		err = s.Commit()
	} else {
		_ = s.Rollback()
	}

	sweepMu.Lock()
	sweeping = false
	if err == nil {
		lastSwept = time.Now()
	}
	sweepMu.Unlock()
	if err != nil {
		log.Errorf("[Cria push] Could not remove ended subscriptions: %s", err)
	}
}

// Sweep deletes what nothing uses any more: subscriptions whose login
// session has ended or that were made with another VAPID key, or for
// another Firebase project, than the server now has, and the subscriptions and settings of users who no longer
// exist. Upstream has no event for a deleted user or a session that ran out,
// and Cria's tables are not in upstream's user deletion.
func Sweep(s *xorm.Session) error {
	if _, err := s.Where(builder.Not{inLiveSession}).Delete(&Subscription{}); err != nil {
		return err
	}
	// Not while the keys are unset: they may be back in a moment. The same
	// goes for the Firebase project and the Android app's.
	if WebEnabled() {
		if _, err := s.Where("kind = ? AND vapid_key <> ?", KindWeb, keyID()).Delete(&Subscription{}); err != nil {
			return err
		}
	}
	if sender := fcm(); sender != nil {
		if _, err := s.Where("kind = ? AND vapid_key <> ?", KindFCM, fcmKeyID(sender.project)).Delete(&Subscription{}); err != nil {
			return err
		}
	}
	gone := builder.NotIn("user_id", builder.Select("id").From("users"))
	if _, err := s.Where(gone).Delete(&Subscription{}); err != nil {
		return err
	}
	_, err := s.Where(gone).Delete(&Setting{})
	return err
}
