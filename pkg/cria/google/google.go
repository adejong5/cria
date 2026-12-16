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

// Package google links a user's Google account, so that Cria can read their
// calendars and create events for their timed tasks.
//
// The server has its own OAuth client (see docs/cria/google.md). A user links
// with Google's consent screen; the server keeps the refresh token Google
// hands back, encrypted, and nothing else of the account but its email.
package google

import (
	"encoding/base64"
	"strings"
	"sync"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

// Account is a user's linked Google account. A user has at most one.
type Account struct {
	UserID int64 `xorm:"bigint not null pk"`
	// Google's own id for the account. An email can change; this doesn't.
	Subject string `xorm:"varchar(255) not null"`
	Email   string `xorm:"varchar(320) not null"`
	// The refresh token, sealed with the server's key (see seal). Never
	// leaves the server.
	RefreshToken string `xorm:"text not null"`
	// What the user allowed, space-separated, as Google reports it.
	Scopes string `xorm:"text not null"`
	// Set once Google refuses the refresh token: the user took the access
	// away, or it ran out. Only linking again helps.
	Expired bool      `xorm:"bool not null default false"`
	Created time.Time `xorm:"created not null"`
}

func (*Account) TableName() string { return "cria_google_accounts" }

// ShownCalendar is a calendar a user chose for their week view.
type ShownCalendar struct {
	UserID     int64     `xorm:"bigint not null pk"`
	CalendarID string    `xorm:"varchar(255) not null pk"`
	Created    time.Time `xorm:"created not null"`
}

func (*ShownCalendar) TableName() string { return "cria_google_calendars" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261217090000",
		Description: "Create cria_google_accounts and cria_google_calendars",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Account{}, &ShownCalendar{}) //nolint:forbidigo // brand-new tables
		},
	}})

	db.AddCriaTestTable((&Account{}).TableName())
	db.AddCriaTestTable((&ShownCalendar{}).TableName())

	models.AddCriaUserDeleted(userDeleted)
}

// Config keys, see docs/cria/config.md.
const (
	keyClientID      = config.Key("cria.google.clientid")
	keyClientSecret  = config.Key("cria.google.clientsecret")
	keyEncryptionKey = config.Key("cria.google.encryptionkey")
)

// The scopes Cria asks for. The two calendar ones are needed; without them
// an account is not linked.
const (
	ScopeEvents       = "https://www.googleapis.com/auth/calendar.events"
	ScopeCalendarList = "https://www.googleapis.com/auth/calendar.calendarlist.readonly"
)

var askedScopes = []string{"openid", "email", ScopeEvents, ScopeCalendarList}

// Enabled is true when the server has an OAuth client, a key to seal tokens
// with, and a public URL for Google to send the browser back to.
func Enabled() bool {
	if strings.TrimSpace(keyClientID.GetString()) == "" || strings.TrimSpace(keyClientSecret.GetString()) == "" {
		return false
	}
	if _, err := encryptionKey(); err != nil {
		warnOnce("key", "[Cria Google] Google accounts stay off: %s", err)
		return false
	}
	if PublicURL() == "" {
		warnOnce("url", "[Cria Google] Google accounts stay off: %s is not set, and Google needs an address to send the browser back to", config.ServicePublicURL)
		return false
	}
	return true
}

var warned sync.Map

func warnOnce(what, format string, args ...any) {
	if _, again := warned.LoadOrStore(what, true); !again {
		log.Errorf(format, args...)
	}
}

// PublicURL is the server's public address with a trailing slash, or empty.
func PublicURL() string {
	u := strings.TrimSpace(config.ServicePublicURL.GetString())
	if u == "" {
		return ""
	}
	return strings.TrimSuffix(u, "/") + "/"
}

// CallbackPath is where Google sends the browser back to, under the public
// URL. It is the redirect URI to register with the OAuth client.
const CallbackPath = "api/v2/google/callback"

// RedirectURI is the address to register with the OAuth client at Google.
func RedirectURI() string { return PublicURL() + CallbackPath }

// encryptionKey reads the 32 bytes configured as base64.
func encryptionKey() ([]byte, error) {
	configured := strings.TrimSpace(keyEncryptionKey.GetString())
	if configured == "" {
		return nil, errKey("is not set")
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if key, err := enc.DecodeString(configured); err == nil {
			if len(key) != 32 {
				return nil, errKey("must be 32 bytes, as base64")
			}
			return key, nil
		}
	}
	return nil, errKey("is not base64")
}

type errKey string

func (e errKey) Error() string { return string(keyEncryptionKey) + " " + string(e) }
