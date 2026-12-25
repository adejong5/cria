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

// Package push sends Cria's push notifications: every notification Vikunja
// stores for a user also goes to the browsers that user subscribed, unless
// they turned its type off. So does the daily overdue reminder, which
// Vikunja only mails (overdue.go).
//
// Delivery is Web Push (RFC 8030) with the server's own VAPID keys, so no
// third party is involved beyond the browser's push service, and the payload
// is encrypted for the browser.
package push

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/notifications"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// KindWeb is a browser subscription (Web Push). The Android app's is
// KindFCM, see fcm.go.
const KindWeb = "web"

// Subscription is one place a user gets pushes: a browser on a device, or
// the Android app on one.
type Subscription struct {
	ID     int64 `xorm:"bigint autoincr not null unique pk" json:"id" readOnly:"true" doc:"The unique, numeric id of this subscription."`
	UserID int64 `xorm:"bigint not null index" json:"-"`
	// The login session the browser subscribed in. The subscription ends
	// with it: signing out, or ending the session from somewhere else, stops
	// the pushes to that browser.
	SessionID string `xorm:"varchar(36) not null index" json:"-"`
	// Which of the server's VAPID keys the browser subscribed with, see
	// keyID. A push service only takes messages signed with that key, so a
	// subscription made with another key than the server's is dead. For the
	// Android app it names the Firebase project in the same way (fcmKeyID).
	VAPIDKey string `xorm:"varchar(64) not null 'vapid_key'" json:"-"`
	Kind     string `xorm:"varchar(20) not null default 'web'" json:"kind" readOnly:"true" enum:"web,fcm" doc:"How pushes are delivered. \"web\" is a browser (Web Push), \"fcm\" the Android app (Firebase Cloud Messaging)."`
	// The push service's URL for this browser, or the app's registration
	// token. Long, so the unique index is on its hash.
	Endpoint     string `xorm:"text not null" json:"endpoint" readOnly:"true" doc:"For a browser, its push service URL, as in its PushSubscription. For the Android app, the SHA-256 (hex) of its registration token: the token itself is never sent back. A browser or an app finds its own subscription in the list by this."`
	EndpointHash string `xorm:"varchar(64) not null unique" json:"-"`
	P256dh       string `xorm:"varchar(255) not null 'p256dh'" json:"-"`
	Auth         string `xorm:"varchar(255) not null 'auth'" json:"-"`
	Label        string `xorm:"varchar(250) not null default ''" json:"label" doc:"A name for the device, chosen by the client, like \"Firefox on Linux\"."`

	Created  time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"When this browser subscribed."`
	LastUsed time.Time `xorm:"datetime null" json:"last_used" readOnly:"true" doc:"About when a push last reached this subscription: kept to the day. Zero value before the first one."`
}

func (*Subscription) TableName() string { return "cria_push_subscriptions" }

// Setting is a notification type a user turned off. Without a row the type
// is on, so a type added later starts on.
type Setting struct {
	UserID  int64     `xorm:"bigint not null pk"`
	Name    string    `xorm:"varchar(250) not null pk"`
	Created time.Time `xorm:"created not null"`
}

func (*Setting) TableName() string { return "cria_push_settings" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261216180000",
		Description: "Create cria_push_subscriptions and cria_push_settings",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Subscription{}, &Setting{}) //nolint:forbidigo // brand-new tables
		},
	}})

	db.AddCriaTable(&Subscription{})
	db.AddCriaTable(&Setting{})

	events.RegisterListener((&notifications.NotificationCreatedEvent{}).Name(), &Listener{})

	// A deleted user's rows go with them. (Sweep is the backstop.)
	models.AddCriaUserDeleted(func(s *xorm.Session, userID int64) error {
		if _, err := s.Where("user_id = ?", userID).Delete(&Subscription{}); err != nil {
			return err
		}
		_, err := s.Where("user_id = ?", userID).Delete(&Setting{})
		return err
	})
}

// Config keys, see docs/cria/config.md.
const (
	keyVAPIDPublic  = config.Key("cria.push.vapid.publickey")
	keyVAPIDPrivate = config.Key("cria.push.vapid.privatekey")
	keyVAPIDSubject = config.Key("cria.push.vapid.subject")
)

// PublicKey is the VAPID public key browsers subscribe with, or empty when
// push to browsers is not set up.
func PublicKey() string {
	if !WebEnabled() {
		return ""
	}
	return strings.TrimSpace(keyVAPIDPublic.GetString())
}

// Enabled is true when the server can push at all: to browsers, to the
// Android app, or both.
func Enabled() bool {
	return WebEnabled() || fcm() != nil
}

// WebEnabled is true when the server can push to browsers: it has both
// VAPID keys and a subject to send with them.
func WebEnabled() bool {
	if strings.TrimSpace(keyVAPIDPublic.GetString()) == "" || strings.TrimSpace(keyVAPIDPrivate.GetString()) == "" {
		return false
	}
	if subject() == "" {
		warnNoSubject.Do(func() {
			log.Errorf("[Cria push] Push notifications stay off: the VAPID keys are set, but %s is not a mailto: or https: address and %s is not an https: URL to use in its place", keyVAPIDSubject, config.ServicePublicURL)
		})
		return false
	}
	return true
}

var warnNoSubject sync.Once

// keyID names the server's VAPID key pair in a subscription's row: the hash
// of the public key.
func keyID() string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(keyVAPIDPublic.GetString())))
	return hex.EncodeToString(sum[:])
}

// subject tells a push service who runs this server: a mailto: or https:
// address. Without one configured it is the server's public URL, if that is
// https. Empty when there is neither: push services refuse anything else,
// and without saying why.
func subject() string {
	configured := strings.TrimSpace(keyVAPIDSubject.GetString())
	switch {
	case strings.HasPrefix(configured, "mailto:") && len(configured) > len("mailto:"):
		return strings.TrimPrefix(configured, "mailto:") // the library adds it back
	case strings.HasPrefix(configured, "https://"):
		return configured
	case configured != "":
		return ""
	}
	if public := config.ServicePublicURL.GetString(); strings.HasPrefix(public, "https://") {
		return public
	}
	return ""
}

// NewSubscription is what a browser sends to subscribe: its
// PushSubscription as JSON, and a label.
type NewSubscription struct {
	Endpoint string `json:"endpoint" required:"true" minLength:"1" maxLength:"2000" format:"uri" doc:"The push service URL from the browser's PushSubscription. Must be https."`
	Keys     struct {
		P256dh string `json:"p256dh" required:"true" minLength:"1" maxLength:"255" doc:"The subscription's public key (base64url), from PushSubscription.getKey(\"p256dh\")."`
		Auth   string `json:"auth" required:"true" minLength:"1" maxLength:"255" doc:"The subscription's auth secret (base64url), from PushSubscription.getKey(\"auth\")."`
	} `json:"keys" required:"true" doc:"The subscription's keys, as in PushSubscription.toJSON()."`
	Label string `json:"label,omitempty" maxLength:"250" doc:"A name for the device, like \"Firefox on Linux\"."`
}

// MaxSubscriptions is how many subscriptions a user keeps. One more replaces
// the one unused the longest.
const MaxSubscriptions = 20

// sha256Hex is the SHA-256 of a text, in hex: how an endpoint is looked up,
// and how a code is kept.
func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// decodeKey reads a subscription key, which browsers write as base64url and
// some libraries as plain base64, with or without padding.
func decodeKey(key string) ([]byte, bool) {
	key = strings.TrimRight(key, "=")
	if raw, err := base64.RawURLEncoding.DecodeString(key); err == nil {
		return raw, true
	}
	raw, err := base64.RawStdEncoding.DecodeString(key)
	return raw, err == nil
}

func (in *NewSubscription) check() error {
	u, err := url.Parse(in.Endpoint)
	switch {
	case err != nil || u.Host == "":
		return &ErrInvalidSubscription{Reason: "the endpoint is not a URL"}
	case u.Scheme != "https":
		return &ErrInvalidSubscription{Reason: "the endpoint must be https"}
	case u.User != nil:
		return &ErrInvalidSubscription{Reason: "the endpoint must not carry a user name"}
	case len(in.Endpoint) > 2000:
		return &ErrInvalidSubscription{Reason: "the endpoint is too long"}
	}
	// An uncompressed P-256 point, and a 16 byte secret (RFC 8291).
	if raw, ok := decodeKey(in.Keys.P256dh); !ok || len(raw) != 65 || raw[0] != 4 {
		return &ErrInvalidSubscription{Reason: "keys.p256dh is not a P-256 public key"}
	}
	if raw, ok := decodeKey(in.Keys.Auth); !ok || len(raw) != 16 {
		return &ErrInvalidSubscription{Reason: "keys.auth is not a 16 byte secret"}
	}
	return nil
}

// Subscribe saves a browser's subscription for the user, tied to the login
// session it was made in. Subscribing again with the same endpoint updates
// the stored one. It runs in its own transaction.
func Subscribe(userID int64, sessionID string, in *NewSubscription) (*Subscription, error) {
	if !WebEnabled() {
		return nil, &ErrNotConfigured{}
	}
	if sessionID == "" {
		return nil, &ErrNeedsSession{}
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	want := func() *Subscription {
		return &Subscription{
			UserID:       userID,
			SessionID:    sessionID,
			VAPIDKey:     keyID(),
			Kind:         KindWeb,
			Endpoint:     in.Endpoint,
			EndpointHash: sha256Hex(in.Endpoint),
			P256dh:       in.Keys.P256dh,
			Auth:         in.Keys.Auth,
			Label:        in.Label,
		}
	}
	// Someone who only knows another user's endpoint can't take it over or
	// cut it off: moving it takes the keys it was subscribed with.
	sameKeys := func(_ *xorm.Session, stored *Subscription) (bool, error) {
		return stored.P256dh == in.Keys.P256dh && stored.Auth == in.Keys.Auth, nil
	}
	sub, err := save(want(), sameKeys)
	if db.IsUniqueConstraintError(err, "endpoint_hash") {
		// Two requests with one new endpoint: both saw none, and the second
		// to insert met the unique index. By now the first is stored, so
		// this try updates it.
		sub, err = save(want(), sameKeys)
	}
	return sub, err
}

// save stores a subscription, or updates the stored one with the same
// endpoint. One that is another user's moves to this user only if mayMove
// says so of the stored one.
func save(want *Subscription, mayMove func(s *xorm.Session, stored *Subscription) (bool, error)) (*Subscription, error) {
	// A write session: on SQLite it waits for its turn to write before it
	// reads, so two subscribes run one after the other.
	s, err := db.NewWriteSession()
	if err != nil {
		return nil, err
	}
	defer s.Close()

	sub := &Subscription{}
	exists, err := s.Where("endpoint_hash = ?", want.EndpointHash).Get(sub)
	if err != nil {
		return nil, err
	}
	if exists {
		if sub.UserID != want.UserID {
			may, err := mayMove(s, sub)
			if err != nil {
				return nil, err
			}
			if !may {
				return nil, &ErrEndpointTaken{}
			}
		}
		sub.UserID, sub.SessionID, sub.VAPIDKey = want.UserID, want.SessionID, want.VAPIDKey
		sub.P256dh, sub.Auth, sub.Label = want.P256dh, want.Auth, want.Label
		_, err = s.ID(sub.ID).Cols("user_id", "session_id", "vapid_key", "p256dh", "auth", "label").Update(sub)
	} else {
		sub = want
		_, err = s.Insert(sub)
	}
	if err == nil {
		err = dropOldest(s, want.UserID, sub.ID) // a moved one counts too
	}
	if err != nil {
		_ = s.Rollback()
		return nil, err
	}
	return sub, s.Commit()
}

// dropOldest keeps a user to MaxSubscriptions, dropping the ones unused the
// longest, but never the one just saved: that one may be old, having moved
// in from another user or subscribed again.
func dropOldest(s *xorm.Session, userID, saved int64) error {
	subs, err := List(s, userID)
	if err != nil {
		return err
	}
	var drop []int64
	for i := len(subs) - 1; i >= 0 && len(subs)-len(drop) > MaxSubscriptions; i-- {
		if subs[i].ID != saved {
			drop = append(drop, subs[i].ID)
		}
	}
	if len(drop) == 0 {
		return nil
	}
	_, err = s.In("id", drop).Delete(&Subscription{})
	return err
}

// usedAt is when a subscription last showed it is alive.
func (sub *Subscription) usedAt() time.Time {
	if sub.LastUsed.After(sub.Created) {
		return sub.LastUsed
	}
	return sub.Created
}

// inLiveSession limits a query to subscriptions whose login session still
// exists. A session ends when the user signs out or ends it from elsewhere,
// when all are ended (a password change), or when it runs out.
var inLiveSession = builder.In("session_id", builder.Select("id").From("sessions"))

// usable limits a query to the subscriptions a push goes to: made with the
// server's VAPID key or for its Firebase project, in a login session that
// still exists.
func usable() builder.Cond {
	return builder.And(builder.In("vapid_key", keyIDs()), inLiveSession)
}

// keyIDs are what the subscriptions the server can push to are marked with:
// its VAPID key, its Firebase project, both, or nothing.
func keyIDs() []string {
	ids := []string{}
	if WebEnabled() {
		ids = append(ids, keyID())
	}
	if sender := fcm(); sender != nil {
		ids = append(ids, fcmKeyID(sender.project))
	}
	return ids
}

// List returns the user's subscriptions, the most recently used first. One
// whose login session has ended, or that was made with another VAPID key or
// for another Firebase project than the server now has, is not among them:
// Sweep deletes those.
func List(s *xorm.Session, userID int64) ([]*Subscription, error) {
	subs := []*Subscription{}
	if err := s.Where("user_id = ?", userID).And(usable()).Find(&subs); err != nil {
		return nil, err
	}
	// Sorted here: "last used, or else created" is awkward to say the same
	// way on every database.
	sortByUse(subs)
	return subs, nil
}

// Unsubscribe removes one of the user's subscriptions.
func Unsubscribe(s *xorm.Session, userID, id int64) error {
	removed, err := s.Where("id = ? AND user_id = ?", id, userID).Delete(&Subscription{})
	if err != nil {
		return err
	}
	if removed == 0 {
		return &ErrSubscriptionNotFound{}
	}
	return nil
}

// Types are the notification types that can be pushed: every type Vikunja
// stores for a user, so one upstream adds later is included, and the
// overdue reminder, which it only mails. Sorted.
func Types() []string {
	names := append(notifications.RegisteredNames(), TypeOverdue)
	sort.Strings(names)
	return slices.Compact(names)
}

// Settings returns whether each type is pushed to the user. A type they
// never chose for is on.
func Settings(s *xorm.Session, userID int64) (map[string]bool, error) {
	var stored []*Setting
	if err := s.Where("user_id = ?", userID).Find(&stored); err != nil {
		return nil, err
	}
	types := Types()
	settings := make(map[string]bool, len(types))
	for _, name := range types {
		settings[name] = true
	}
	for _, setting := range stored {
		if _, known := settings[setting.Name]; known {
			settings[setting.Name] = false
		}
	}
	return settings, nil
}

// SaveSettings replaces the user's choices: a type left out is on, the
// default. Call it in a write session (db.NewWriteSession).
func SaveSettings(s *xorm.Session, userID int64, settings map[string]bool) error {
	types := Types()
	known := make(map[string]bool, len(types))
	for _, name := range types {
		known[name] = true
	}
	for name := range settings {
		if !known[name] {
			return &ErrUnknownType{Name: name}
		}
	}
	// One save for a user at a time: two that both delete and insert would
	// insert the same row.
	if err := cria.LockUser(s, userID); err != nil {
		return err
	}
	if _, err := s.Where("user_id = ?", userID).Delete(&Setting{}); err != nil {
		return err
	}
	for _, name := range types {
		if enabled, chosen := settings[name]; chosen && !enabled {
			if _, err := s.Insert(&Setting{UserID: userID, Name: name}); err != nil {
				return err
			}
		}
	}
	return nil
}

// wants is true when the user gets pushes of this type.
func wants(s *xorm.Session, userID int64, name string) (bool, error) {
	off, err := s.Where(builder.Eq{"user_id": userID, "name": name}).Exist(&Setting{})
	return !off, err
}
