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
// they turned its type off.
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
	"strings"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/notifications"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// KindWeb is a browser subscription (Web Push). Other kinds come with the
// mobile app.
const KindWeb = "web"

// Subscription is one place a user gets pushes: a browser on a device.
type Subscription struct {
	ID     int64  `xorm:"bigint autoincr not null unique pk" json:"id" readOnly:"true" doc:"The unique, numeric id of this subscription."`
	UserID int64  `xorm:"bigint not null index" json:"-"`
	Kind   string `xorm:"varchar(20) not null default 'web'" json:"kind" readOnly:"true" enum:"web" doc:"How pushes are delivered. \"web\" is a browser (Web Push)."`
	// The push service's URL for this browser. Long, so the unique index is
	// on its hash.
	Endpoint     string `xorm:"text not null" json:"endpoint" readOnly:"true" doc:"The push service URL of the browser, as in its PushSubscription. A browser finds its own subscription in the list by this."`
	EndpointHash string `xorm:"varchar(64) not null unique" json:"-"`
	P256dh       string `xorm:"varchar(255) not null 'p256dh'" json:"-"`
	Auth         string `xorm:"varchar(255) not null 'auth'" json:"-"`
	Label        string `xorm:"varchar(250) not null default ''" json:"label" doc:"A name for the device, chosen by the client, like \"Firefox on Linux\"."`

	Created  time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"When this browser subscribed."`
	LastUsed time.Time `xorm:"datetime null" json:"last_used" readOnly:"true" doc:"About when a push last reached this subscription: kept to the day. Zero value before the first one."`
}

func (*Subscription) TableName() string { return "cria_push_subscriptions" }

// Setting is a user's choice for one notification type. Without a row the
// type is on.
type Setting struct {
	UserID  int64     `xorm:"bigint not null pk"`
	Name    string    `xorm:"varchar(250) not null pk"`
	Enabled bool      `xorm:"bool not null"`
	Updated time.Time `xorm:"updated not null"`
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

	db.AddCriaTestTable((&Subscription{}).TableName())
	db.AddCriaTestTable((&Setting{}).TableName())

	events.RegisterListener((&notifications.NotificationCreatedEvent{}).Name(), &Listener{})
}

// Config keys, see docs/cria/config.md.
const (
	keyVAPIDPublic  = config.Key("cria.push.vapid.publickey")
	keyVAPIDPrivate = config.Key("cria.push.vapid.privatekey")
	keyVAPIDSubject = config.Key("cria.push.vapid.subject")
)

// PublicKey is the VAPID public key browsers subscribe with, or empty when
// push is not set up.
func PublicKey() string {
	if !Enabled() {
		return ""
	}
	return strings.TrimSpace(keyVAPIDPublic.GetString())
}

// Enabled is true when the server has both VAPID keys.
func Enabled() bool {
	return strings.TrimSpace(keyVAPIDPublic.GetString()) != "" && strings.TrimSpace(keyVAPIDPrivate.GetString()) != ""
}

// subject tells a push service who runs this server: a mailto: or https:
// address. It falls back to the server's public URL.
func subject() string {
	if s := strings.TrimSpace(keyVAPIDSubject.GetString()); s != "" {
		return strings.TrimPrefix(s, "mailto:") // the library adds it back
	}
	return config.ServicePublicURL.GetString()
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

func endpointHash(endpoint string) string {
	sum := sha256.Sum256([]byte(endpoint))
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

// Subscribe saves a browser's subscription for the user. Subscribing again
// with the same endpoint updates the stored one.
func Subscribe(s *xorm.Session, userID int64, in *NewSubscription) (*Subscription, error) {
	if !Enabled() {
		return nil, &ErrNotConfigured{}
	}
	if err := in.check(); err != nil {
		return nil, err
	}

	sub := &Subscription{}
	exists, err := s.Where("endpoint_hash = ?", endpointHash(in.Endpoint)).Get(sub)
	if err != nil {
		return nil, err
	}
	if exists {
		// Someone who only knows another user's endpoint can't take it over
		// or cut it off: moving it takes the keys it was subscribed with.
		if sub.UserID != userID && (sub.P256dh != in.Keys.P256dh || sub.Auth != in.Keys.Auth) {
			return nil, &ErrEndpointTaken{}
		}
		sub.UserID, sub.P256dh, sub.Auth, sub.Label = userID, in.Keys.P256dh, in.Keys.Auth, in.Label
		if _, err := s.ID(sub.ID).Cols("user_id", "p256dh", "auth", "label").Update(sub); err != nil {
			return nil, err
		}
		return sub, nil
	}

	sub = &Subscription{
		UserID:       userID,
		Kind:         KindWeb,
		Endpoint:     in.Endpoint,
		EndpointHash: endpointHash(in.Endpoint),
		P256dh:       in.Keys.P256dh,
		Auth:         in.Keys.Auth,
		Label:        in.Label,
	}
	if _, err := s.Insert(sub); err != nil {
		return nil, err
	}
	return sub, dropOldest(s, userID)
}

// dropOldest keeps a user to MaxSubscriptions, dropping the ones unused the
// longest.
func dropOldest(s *xorm.Session, userID int64) error {
	subs, err := List(s, userID)
	if err != nil || len(subs) <= MaxSubscriptions {
		return err
	}
	ids := make([]int64, 0, len(subs)-MaxSubscriptions)
	for _, sub := range subs[MaxSubscriptions:] {
		ids = append(ids, sub.ID)
	}
	_, err = s.In("id", ids).Delete(&Subscription{})
	return err
}

// usedAt is when a subscription last showed it is alive.
func (sub *Subscription) usedAt() time.Time {
	if sub.LastUsed.After(sub.Created) {
		return sub.LastUsed
	}
	return sub.Created
}

// List returns the user's subscriptions, the most recently used first.
func List(s *xorm.Session, userID int64) ([]*Subscription, error) {
	subs := []*Subscription{}
	if err := s.Where("user_id = ?", userID).Find(&subs); err != nil {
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
// stores for a user, so one upstream adds later is included.
func Types() []string {
	return notifications.RegisteredNames()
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
			settings[setting.Name] = setting.Enabled
		}
	}
	return settings, nil
}

// SaveSettings replaces the user's choices: a type left out is on, the
// default.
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
	// Only "off" needs a row.
	if _, err := s.Where("user_id = ?", userID).Delete(&Setting{}); err != nil {
		return err
	}
	for _, name := range types {
		if enabled, chosen := settings[name]; chosen && !enabled {
			if _, err := s.Insert(&Setting{UserID: userID, Name: name, Enabled: false}); err != nil {
				return err
			}
		}
	}
	return nil
}

// wants is true when the user gets pushes of this type.
func wants(s *xorm.Session, userID int64, name string) (bool, error) {
	off, err := s.Where(builder.Eq{"user_id": userID, "name": name, "enabled": false}).Exist(&Setting{})
	return !off, err
}
