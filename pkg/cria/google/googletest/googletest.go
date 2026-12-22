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

// Package googletest stands in for Google in tests: the token, revoke and
// userinfo endpoints and the Calendar API's calendar list, on a local server.
package googletest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/google"
)

// PublicURL is the server's public address while a Fake runs.
const PublicURL = "https://cria.example.com/"

// Calendar is a calendar in the stand-in account.
type Calendar struct {
	ID              string `json:"id"`
	Summary         string `json:"summary"`
	SummaryOverride string `json:"summaryOverride,omitempty"`
	BackgroundColor string `json:"backgroundColor,omitempty"`
	Primary         bool   `json:"primary,omitempty"`
	AccessRole      string `json:"accessRole"`
}

// Fake is a stand-in Google with one account. Change its fields through
// Set, between calls.
type Fake struct {
	Server *httptest.Server

	mu sync.Mutex
	// The account that consents.
	Subject, Email string
	// What the account allows.
	Scopes string
	// The authorization code the next consent hands out.
	Code      string
	Calendars []Calendar
	// How many calendars one page of the list holds.
	PageSize int
	// The events of each calendar, by its id, as the Calendar API's JSON.
	Events map[string][]map[string]any
	// Calendars whose events are answered with this status instead.
	EventsStatus map[string]int
	// While set, answers to event reads wait until it is closed.
	Hold chan struct{}
	// How many event reads are waiting on Hold now.
	Held int
	// Answer every call with a 500.
	Down bool
	// The events written to the primary calendar, by id, as the Calendar
	// API's JSON, and the ids of those deleted since.
	Own  map[string]map[string]any
	Gone map[string]bool
	// Answer writes of events with this status instead.
	WriteStatus int
	// APIDisabled makes the calendar list answer as Google does when the
	// Calendar API is not enabled in the client's project.
	APIDisabled bool
	// Called with an event's id when its guests are read, before the
	// answer is sent: for a change at Google between a read and a write.
	// It runs with the fake locked, and changes Own directly.
	OnGuestRead func(f *Fake, id string)
	// How many writes were refused because the event changed since the
	// state they named (If-Match).
	Refused int
	// The writes asked for: "POST <id> <sendUpdates>" and the like.
	Writes []string
	// Hand out no refresh token.
	NoRefreshToken bool

	challenge string
	refresh   map[string]string // live refresh tokens, and whose they are
	access    map[string]string // live access tokens, and whose they are
	issued    int

	// What was asked of it.
	Revoked   []string
	Exchanges int
	Refreshes int
	Lists     int
	// How often events were asked for, and the query of the last time.
	EventReads     int
	LastEventQuery url.Values
}

// Start runs a stand-in Google for the test and configures the server to
// use it: an OAuth client, an encryption key and a public URL.
func Start(t testing.TB) *Fake {
	t.Helper()
	f := &Fake{
		Subject:  "1001",
		Email:    "someone@example.com",
		Scopes:   "openid https://www.googleapis.com/auth/userinfo.email " + google.ScopeEvents + " " + google.ScopeCalendarList,
		Code:     "code-1",
		PageSize: 250,
		Calendars: []Calendar{
			{ID: "family@group.calendar.example.com", Summary: "Family", BackgroundColor: "#16a765", AccessRole: "writer"},
			{ID: "someone@example.com", Summary: "someone@example.com", SummaryOverride: "Mine", BackgroundColor: "#9fe1e7", Primary: true, AccessRole: "owner"},
			{ID: "holidays@group.calendar.example.com", Summary: "Holidays", AccessRole: "reader"},
		},
		Events:       map[string][]map[string]any{},
		EventsStatus: map[string]int{},
		Own:          map[string]map[string]any{},
		Gone:         map[string]bool{},
		refresh:      map[string]string{},
		access:       map[string]string{},
	}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Server.Close)

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	set := map[config.Key]string{
		"cria.google.clientid":      "client-id",
		"cria.google.clientsecret":  "client-secret",
		"cria.google.encryptionkey": base64.StdEncoding.EncodeToString(key),
		config.ServicePublicURL:     PublicURL,
	}
	for k, v := range set {
		old := k.GetString()
		k.Set(v)
		t.Cleanup(func() { k.Set(old) })
	}
	t.Cleanup(google.StandIn(f.Server.URL, f.Server.Client()))
	return f
}

// Link takes the user through a whole linking with the stand-in's account.
func (f *Fake) Link(t testing.TB, userID int64) google.Outcome {
	t.Helper()
	begun, err := google.Begin(userID)
	if err != nil {
		t.Fatal(err)
	}
	state := f.Consent(t, begun.URL)
	var code string
	f.Set(func(f *Fake) { code = f.Code })
	return google.Complete(context.Background(), state, begun.BrowserKey, code, "")
}

// Set changes the stand-in under its lock.
func (f *Fake) Set(change func(f *Fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// Consent plays the user at the consent screen the auth URL leads to: it
// checks the request and returns the state Google would send back with the
// code.
func (f *Fake) Consent(t testing.TB, authURL string) (state string) {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	for name, want := range map[string]string{
		"client_id":             "client-id",
		"redirect_uri":          PublicURL + google.CallbackPath,
		"response_type":         "code",
		"access_type":           "offline",
		"prompt":                "consent",
		"code_challenge_method": "S256",
	} {
		if q.Get(name) != want {
			t.Fatalf("auth URL has %s=%q, want %q", name, q.Get(name), want)
		}
	}
	for _, scope := range []string{"openid", "email", google.ScopeEvents, google.ScopeCalendarList} {
		if !strings.Contains(" "+q.Get("scope")+" ", " "+scope+" ") {
			t.Fatalf("auth URL doesn't ask for %s", scope)
		}
	}
	f.Set(func(f *Fake) { f.challenge = q.Get("code_challenge") })
	return q.Get("state")
}

// EndAccessTokens makes Google refuse every access token handed out so far.
func (f *Fake) EndAccessTokens() {
	f.Set(func(f *Fake) { f.access = map[string]string{} })
}

// EndRefreshTokens makes Google refuse every refresh token handed out so
// far, as when the user removes the app's access.
func (f *Fake) EndRefreshTokens() {
	f.Set(func(f *Fake) { f.refresh = map[string]string{} })
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Down {
		http.Error(w, "down", http.StatusInternalServerError)
		return
	}
	switch r.URL.Path {
	case "/token":
		f.token(w, r)
	case "/revoke":
		token := r.PostFormValue("token")
		f.Revoked = append(f.Revoked, token)
		subject := f.refresh[token] + f.access[token]
		if subject == "" {
			http.Error(w, `{"error":"invalid_token"}`, http.StatusBadRequest)
			return
		}
		// Revoking one token ends all of the account's access.
		for _, tokens := range []map[string]string{f.refresh, f.access} {
			for t, whose := range tokens {
				if whose == subject {
					delete(tokens, t)
				}
			}
		}
	case "/userinfo":
		if !f.authorized(w, r) {
			return
		}
		writeJSON(w, map[string]any{"sub": f.Subject, "email": f.Email, "email_verified": true})
	case "/calendar/users/me/calendarList":
		if !f.authorized(w, r) {
			return
		}
		if f.APIDisabled {
			http.Error(w, `{"error":{"code":403,"message":"Google Calendar API has not been used in project 123 before or it is disabled.","errors":[{"domain":"usageLimits","reason":"accessNotConfigured"}],"status":"PERMISSION_DENIED"}}`, http.StatusForbidden)
			return
		}
		f.Lists++
		from, _ := strconv.Atoi(r.URL.Query().Get("pageToken"))
		to := min(from+f.PageSize, len(f.Calendars))
		page := map[string]any{"items": f.Calendars[min(from, to):to]}
		if to < len(f.Calendars) {
			page["nextPageToken"] = strconv.Itoa(to)
		}
		writeJSON(w, page)
	default:
		if rest, own := strings.CutPrefix(r.URL.Path, "/calendar/calendars/primary/events"); own && (rest != "" || r.Method != http.MethodGet) {
			if f.authorized(w, r) {
				f.write(w, r, strings.TrimPrefix(rest, "/"))
			}
			return
		}
		id, isEvents := strings.CutPrefix(r.URL.Path, "/calendar/calendars/")
		id, isEvents2 := strings.CutSuffix(id, "/events")
		if !isEvents || !isEvents2 {
			http.NotFound(w, r)
			return
		}
		if !f.authorized(w, r) {
			return
		}
		f.EventReads++
		f.LastEventQuery = r.URL.Query()
		if hold := f.Hold; hold != nil {
			f.Held++
			f.mu.Unlock()
			<-hold
			f.mu.Lock()
			f.Held--
		}
		if status := f.EventsStatus[id]; status != 0 {
			http.Error(w, `{"error":{"code":`+strconv.Itoa(status)+`}}`, status)
			return
		}
		events := f.Events[id]
		from, _ := strconv.Atoi(r.URL.Query().Get("pageToken"))
		to := min(from+f.PageSize, len(events))
		page := map[string]any{"items": events[min(from, to):to]}
		if to < len(events) {
			page["nextPageToken"] = strconv.Itoa(to)
		}
		writeJSON(w, page)
	}
}

// write serves a change of one of the primary calendar's events.
func (f *Fake) write(w http.ResponseWriter, r *http.Request, id string) {
	sent := map[string]any{}
	if r.Method == http.MethodPost || r.Method == http.MethodPatch {
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if r.Method == http.MethodPost {
		id, _ = sent["id"].(string)
	}
	if r.Method != http.MethodGet {
		f.Writes = append(f.Writes, r.Method+" "+id+" "+r.URL.Query().Get("sendUpdates"))
	}
	if f.WriteStatus != 0 {
		http.Error(w, `{"error":{"code":`+strconv.Itoa(f.WriteStatus)+`}}`, f.WriteStatus)
		return
	}
	event, has := f.Own[id]
	switch {
	case r.Method == http.MethodPost && (has || f.Gone[id] || id == ""):
		http.Error(w, `{"error":{"code":409}}`, http.StatusConflict)
		return
	case r.Method == http.MethodPost:
		event = map[string]any{}
		f.Own[id] = event
	case !has:
		http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
		return
	case r.Method == http.MethodDelete:
		delete(f.Own, id)
		f.Gone[id] = true
		w.WriteHeader(http.StatusNoContent)
		return
	case r.Method == http.MethodGet:
		// The answer is the event as it was read; a change at Google
		// right after it gives the event a new etag.
		read := map[string]any{}
		for k, v := range event {
			read[k] = v
		}
		if f.OnGuestRead != nil {
			f.OnGuestRead(f, id)
		}
		writeJSON(w, read)
		return
	case r.Header.Get("If-Match") != "" && r.Header.Get("If-Match") != event["etag"]:
		f.Refused++
		http.Error(w, `{"error":{"code":412}}`, http.StatusPreconditionFailed)
		return
	}
	for k, v := range sent {
		event[k] = v
	}
	event["etag"] = `"` + strconv.Itoa(len(f.Writes)) + `"`
	event["htmlLink"] = "https://calendar.example.com/event?eid=" + id
	writeJSON(w, event)
}

func (f *Fake) token(w http.ResponseWriter, r *http.Request) {
	refuse := func(code string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"` + code + `"}`))
	}
	if r.PostFormValue("client_id") != "client-id" || r.PostFormValue("client_secret") != "client-secret" {
		refuse("invalid_client")
		return
	}
	answer := map[string]any{"token_type": "Bearer", "expires_in": 3600, "scope": f.Scopes}
	subject := f.Subject
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		f.Exchanges++
		challenge := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if r.PostFormValue("code") != f.Code ||
			r.PostFormValue("redirect_uri") != PublicURL+google.CallbackPath ||
			base64.RawURLEncoding.EncodeToString(challenge[:]) != f.challenge {
			refuse("invalid_grant")
			return
		}
		f.Code = "" // a code works once
		if !f.NoRefreshToken {
			f.issued++
			token := "refresh-" + strconv.Itoa(f.issued)
			f.refresh[token] = f.Subject
			answer["refresh_token"] = token
		}
	case "refresh_token":
		f.Refreshes++
		subject = f.refresh[r.PostFormValue("refresh_token")]
		if subject == "" {
			refuse("invalid_grant")
			return
		}
	default:
		refuse("unsupported_grant_type")
		return
	}
	f.issued++
	access := "access-" + strconv.Itoa(f.issued)
	f.access[access] = subject
	answer["access_token"] = access
	writeJSON(w, answer)
}

func (f *Fake) authorized(w http.ResponseWriter, r *http.Request) bool {
	if f.access[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] != "" {
		return true
	}
	http.Error(w, `{"error":"invalid_token"}`, http.StatusUnauthorized)
	return false
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
