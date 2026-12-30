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

package google

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/utils"

	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"
	"xorm.io/xorm"
)

// Google's addresses. Variables only so that tests can stand in for Google.
var endpoints = struct { //nolint:gosec // G101: addresses, not credentials.
	auth, token, revoke, userinfo, calendar string
}{
	auth:     "https://accounts.google.com/o/oauth2/v2/auth",
	token:    "https://oauth2.googleapis.com/token",
	revoke:   "https://oauth2.googleapis.com/revoke",
	userinfo: "https://openidconnect.googleapis.com/v1/userinfo",
	calendar: "https://www.googleapis.com/calendar/v3",
}

// LinkingTime is how long a user has to get through Google's consent
// screen. The signed state and the browser's cookie both end with it.
const LinkingTime = 10 * time.Minute

// How long one call to Google may take.
const callTime = 15 * time.Second

var (
	clientMu sync.Mutex
	client   *http.Client
)

// httpClient is shared by all calls, so that connections are reused. Made on
// first use: it reads the proxy settings. Google's addresses are fixed, so
// it needs no guard against private addresses.
func httpClient() *http.Client {
	clientMu.Lock()
	defer clientMu.Unlock()
	if client == nil {
		client = utils.NewUnguardedHTTPClient()
		client.Timeout = callTime
	}
	return client
}

func oauthConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     strings.TrimSpace(keyClientID.GetString()),
		ClientSecret: strings.TrimSpace(keyClientSecret.GetString()),
		Endpoint:     oauth2.Endpoint{AuthURL: endpoints.auth, TokenURL: endpoints.token, AuthStyle: oauth2.AuthStyleInParams},
		RedirectURL:  RedirectURI(),
		Scopes:       askedScopes,
	}
}

func withClient(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, httpClient())
}

// linkState is what travels through Google and back in the state parameter,
// signed. Nothing of a linking in progress is kept on the server.
type linkState struct {
	UserID int64 `json:"u"`
	// Makes each state its own, and the PKCE verifier with it.
	Nonce   string `json:"n"`
	Expires int64  `json:"e"`
	// The hash of the key the starting browser got as a cookie. Only that
	// browser can finish: a link someone else is sent doesn't work.
	Browser string `json:"b"`
	// Started by the Android app, which holds the key itself: it has no
	// cookies, and Google's consent screen opens outside it.
	App bool `json:"a,omitempty"`
}

// Begun is a linking that started.
type Begun struct {
	// URL is Google's consent screen for this linking.
	URL string
	// BrowserKey goes to the browser as a cookie, and comes back to
	// Complete. The Android app is handed it, and gives it to
	// CompleteInApp.
	BrowserKey string
}

// AppLink is where the browser is sent with what Google answered to a
// linking the Android app started. It opens the app
// (web-next/android/app/src/main/AndroidManifest.xml), which finishes the
// linking with CompleteInApp.
const AppLink = "vikunja-cria://google-linked"

// Begin starts linking a Google account to the user, in a browser.
func Begin(userID int64) (*Begun, error) { return begin(userID, false) }

// BeginInApp starts linking a Google account to the user, from the Android
// app.
func BeginInApp(userID int64) (*Begun, error) { return begin(userID, true) }

func begin(userID int64, app bool) (*Begun, error) {
	if !Enabled() {
		return nil, &ErrNotConfigured{}
	}
	nonce, err := random()
	if err != nil {
		return nil, err
	}
	browserKey, err := random()
	if err != nil {
		return nil, err
	}
	state, err := signState(&linkState{
		UserID:  userID,
		Nonce:   nonce,
		Expires: time.Now().Add(LinkingTime).Unix(),
		Browser: hashOf(browserKey),
		App:     app,
	})
	if err != nil {
		return nil, err
	}
	verifier, err := verifierFor(nonce)
	if err != nil {
		return nil, err
	}
	return &Begun{
		// offline: a refresh token. consent: also when the user linked
		// before, when Google would otherwise hand out none.
		URL: oauthConfig().AuthCodeURL(state,
			oauth2.AccessTypeOffline,
			oauth2.SetAuthURLParam("prompt", "consent"),
			oauth2.S256ChallengeOption(verifier)),
		BrowserKey: browserKey,
	}, nil
}

func random() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashOf(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func signState(st *linkState) (string, error) {
	payload, err := json.Marshal(st)
	if err != nil {
		return "", err
	}
	mac, err := stateMAC(payload)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

func stateMAC(payload []byte) ([]byte, error) {
	key, err := derive("cria google oauth state")
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(payload)
	return mac.Sum(nil), nil
}

// openState checks a state's signature and age. Whose it is, the caller
// checks with heldBy.
func openState(state string) (*linkState, bool) {
	st, ok := signedState(state)
	if !ok || time.Now().Unix() > st.Expires {
		return nil, false
	}
	return st, true
}

// signedState checks a state's signature only: it may be too old.
func signedState(state string) (*linkState, bool) {
	payloadPart, macPart, ok := strings.Cut(state, ".")
	if !ok {
		return nil, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		return nil, false
	}
	got, err := base64.RawURLEncoding.DecodeString(macPart)
	if err != nil {
		return nil, false
	}
	want, err := stateMAC(payload)
	if err != nil || !hmac.Equal(got, want) {
		return nil, false
	}
	st := &linkState{}
	if err := json.Unmarshal(payload, st); err != nil {
		return nil, false
	}
	return st, true
}

// heldBy says whether key is the one the linking was started with.
func (st *linkState) heldBy(key string) bool {
	return key != "" && hmac.Equal([]byte(hashOf(key)), []byte(st.Browser))
}

// ForApp says whether state is of a linking the Android app started. Such
// a one is not finished where Google sends the browser: what Google
// answered goes to the app, at AppLink. Also when it comes too late: the
// app is where the person hears of that, from CompleteInApp.
func ForApp(state string) bool {
	st, ok := signedState(state)
	return ok && st.App
}

// verifierFor is the PKCE code verifier of a linking: made from its nonce
// and the server's key, so that it needs no storing.
func verifierFor(nonce string) (string, error) {
	key, err := derive("cria google oauth pkce")
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(nonce))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// Outcome is how a linking ended. The browser is sent back to the app with
// it, see docs/cria/backend.md.
type Outcome string

const (
	// OutcomeLinked: the account is linked.
	OutcomeLinked Outcome = "linked"
	// OutcomeDenied: the user said no at Google.
	OutcomeDenied Outcome = "denied"
	// OutcomeExpired: the linking took too long, or came back in another
	// browser than it started in, or to another app or person.
	OutcomeExpired Outcome = "expired"
	// OutcomeScopes: the user left out a permission Cria needs.
	OutcomeScopes Outcome = "scopes"
	// OutcomeFailed: anything else. The reason is in the server's log.
	OutcomeFailed Outcome = "failed"
)

// Complete finishes a linking started in a browser, with what Google sent
// that browser back with.
func Complete(ctx context.Context, state, browserKey, code, googleError string) Outcome {
	if !Enabled() {
		return OutcomeFailed
	}
	st, ok := openState(state)
	if !ok || st.App || !st.heldBy(browserKey) {
		return OutcomeExpired
	}
	return finish(ctx, st, code, googleError)
}

// CompleteInApp finishes a linking the Android app started, for the user
// the app is signed in as. key is the one BeginInApp handed the app: what
// Google answered passes through a browser and a link any app on the phone
// can claim, and is of no use without it.
func CompleteInApp(ctx context.Context, userID int64, state, key, code, googleError string) Outcome {
	if !Enabled() {
		return OutcomeFailed
	}
	st, ok := openState(state)
	if !ok || !st.App || st.UserID != userID || !st.heldBy(key) {
		return OutcomeExpired
	}
	return finish(ctx, st, code, googleError)
}

func finish(ctx context.Context, st *linkState, code, googleError string) Outcome {
	if googleError != "" || code == "" {
		if googleError != "access_denied" {
			log.Errorf("[Cria Google] Linking for user %d: Google answered %q", st.UserID, clip(googleError))
			return OutcomeFailed
		}
		return OutcomeDenied
	}
	verifier, err := verifierFor(st.Nonce)
	if err != nil {
		return OutcomeFailed
	}
	ctx, cancel := context.WithTimeout(withClient(ctx), 2*callTime)
	defer cancel()
	token, err := oauthConfig().Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		log.Errorf("[Cria Google] Linking for user %d: exchange the code: %s", st.UserID, describe(err))
		return OutcomeFailed
	}
	if token.RefreshToken == "" {
		log.Errorf("[Cria Google] Linking for user %d: Google sent no refresh token", st.UserID)
		discard(ctx, st.UserID, token.AccessToken, "")
		return OutcomeFailed
	}
	// Whose token it is comes first: giving it back depends on it.
	who, err := whoIs(ctx, token.AccessToken)
	if err != nil {
		log.Errorf("[Cria Google] Linking for user %d: read the account: %s", st.UserID, err)
		discard(ctx, st.UserID, token.RefreshToken, "")
		return OutcomeFailed
	}
	scopes, _ := token.Extra("scope").(string)
	if !hasScopes(scopes, ScopeEvents, ScopeCalendarList) {
		discard(ctx, st.UserID, token.RefreshToken, who.Subject)
		return OutcomeScopes
	}
	replaced, err := store(st.UserID, who, token.RefreshToken, scopes)
	if err != nil {
		log.Errorf("[Cria Google] Linking for user %d: store the account: %s", st.UserID, err)
		discard(ctx, st.UserID, token.RefreshToken, who.Subject)
		return OutcomeFailed
	}
	remember(st.UserID, token)
	forgetEvents(st.UserID)
	if replaced != "" {
		// Another Google account was linked before. (For the same account
		// the old token must stay: revoking it would end the new one too.)
		revokeQuietly(ctx, replaced)
	}
	if err := showPrimary(ctx, st.UserID); err != nil {
		log.Errorf("[Cria Google] Linking for user %d: choose the primary calendar: %s", st.UserID, err)
	}
	if err := events.DispatchWithContext(ctx, &LinkedEvent{UserID: st.UserID}); err != nil {
		log.Errorf("[Cria Google] Linking for user %d: tell of the link: %s", st.UserID, err)
	}
	return OutcomeLinked
}

// discard gives up a token from a linking that failed. It is revoked at
// Google, unless that could end a link the user has: Google revokes all of
// an account's access at once, so a token of the linked account, or of an
// account that isn't known, is only dropped. Nothing holds it then.
func discard(ctx context.Context, userID int64, token, subject string) {
	s := db.NewReadSession()
	linked := &Account{}
	has, err := s.Where("user_id = ?", userID).Get(linked)
	s.Close()
	if err != nil {
		log.Errorf("[Cria Google] Linking for user %d: read the link: %s", userID, err)
		return
	}
	if has && !linked.Expired && (subject == "" || subject == linked.Subject) {
		return
	}
	revokeQuietly(ctx, token)
}

func hasScopes(granted string, needed ...string) bool {
	have := map[string]bool{}
	for _, scope := range strings.Fields(granted) {
		have[scope] = true
	}
	for _, scope := range needed {
		if !have[scope] {
			return false
		}
	}
	return true
}

type identity struct {
	Subject string `json:"sub"`
	Email   string `json:"email"`
}

// whoIs asks Google whose access token this is.
func whoIs(ctx context.Context, accessToken string) (*identity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoints.userinfo, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	who := &identity{}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(who); err != nil {
		return nil, err
	}
	if who.Subject == "" || who.Email == "" || len(who.Subject) > 255 || len(who.Email) > 320 {
		return nil, errors.New("no usable id and email in the answer")
	}
	return who, nil
}

// store saves the linked account in place of the user's earlier one. When
// that was another Google account, its calendar choices go and its refresh
// token is returned, to be revoked.
func store(userID int64, who *identity, refreshToken, scopes string) (replaced string, err error) {
	sealed, err := seal(userID, refreshToken)
	if err != nil {
		return "", err
	}
	s, err := db.NewWriteSession()
	if err != nil {
		return "", err
	}
	defer s.Close()
	// One linking for a user at a time.
	if err := cria.LockUser(s, userID); err != nil {
		return "", err
	}
	old := &Account{}
	had, err := s.Where("user_id = ?", userID).Get(old)
	if err != nil {
		return "", err
	}
	if had {
		if old.Subject != who.Subject {
			// Best effort: a token that no longer opens can't be revoked.
			replaced, _ = open(userID, old.RefreshToken)
			if _, err := s.Where("user_id = ?", userID).Delete(&ShownCalendar{}); err != nil {
				return "", err
			}
		}
		if _, err := s.Where("user_id = ?", userID).Delete(&Account{}); err != nil {
			return "", err
		}
	}
	if _, err := s.Insert(&Account{UserID: userID, Subject: who.Subject, Email: who.Email, RefreshToken: sealed, Scopes: scopes}); err != nil {
		return "", err
	}
	return replaced, s.Commit()
}

// Status is what a user sees of their link.
type Status struct {
	Configured  bool      `json:"configured" doc:"Whether this server has a Google OAuth client set up. Without one nobody can link."`
	Linked      bool      `json:"linked" doc:"Whether you have a Google account linked."`
	Email       string    `json:"email" doc:"The email address of the linked Google account. Empty when none is linked."`
	Scopes      []string  `json:"scopes" doc:"What you allowed Cria to do at Google, as Google's scope names."`
	NeedsRelink bool      `json:"needs_relink" doc:"True once Google stopped accepting the link, for example because you removed Cria's access in your Google account. Link again to fix it."`
	LinkedAt    time.Time `json:"linked_at" doc:"When the account was linked. Zero value when none is."`
}

// StatusOf reads the user's link.
func StatusOf(s *xorm.Session, userID int64) (*Status, error) {
	status := &Status{Configured: Enabled(), Scopes: []string{}}
	account := &Account{}
	has, err := s.Where("user_id = ?", userID).Get(account)
	if err != nil || !has {
		return status, err
	}
	status.Linked = true
	status.Email = account.Email
	status.Scopes = strings.Fields(account.Scopes)
	status.NeedsRelink = account.Expired
	status.LinkedAt = account.Created
	return status, nil
}

// Unlink removes the user's link and revokes Cria's access at Google. It
// fails, and removes nothing, when Google can't be reached to revoke; a
// link Google has already dropped is just removed. Without a link it does
// nothing.
func Unlink(ctx context.Context, userID int64) error {
	s := db.NewReadSession()
	account := &Account{}
	has, err := s.Where("user_id = ?", userID).Get(account)
	s.Close()
	if err != nil || !has {
		return err
	}
	// Without the key, or with another one than the token was sealed with,
	// there is nothing to revoke with. The row still goes.
	if token, err := open(userID, account.RefreshToken); err != nil {
		log.Errorf("[Cria Google] Unlinking for user %d: the stored token can't be read, so it is not revoked at Google: %s", userID, err)
	} else if err := revoke(ctx, token); err != nil && !account.Expired {
		log.Errorf("[Cria Google] Unlinking for user %d: revoke: %s", userID, err)
		return &ErrUnreachable{}
	}
	return forget(userID, account.RefreshToken)
}

// forget deletes what is stored of the user's link, if it still is the one
// with this sealed token. A link made in the meantime stays: its token was
// not revoked.
func forget(userID int64, sealed string) error {
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()
	// Not during a linking of the same user.
	if err := cria.LockUser(s, userID); err != nil {
		return err
	}
	account := &Account{}
	has, err := s.Where("user_id = ? AND refresh_token = ?", userID, sealed).Get(account)
	if err != nil || !has {
		return err
	}
	if _, err := s.Where("user_id = ? AND refresh_token = ?", userID, sealed).Delete(&Account{}); err != nil {
		return err
	}
	if err := isUnlinking(s, userID, account.Email); err != nil {
		return err
	}
	if _, err := s.Where("user_id = ?", userID).Delete(&ShownCalendar{}); err != nil {
		return err
	}
	if err := s.Commit(); err != nil {
		return err
	}
	tokens.Delete(userID)
	forgetEvents(userID)
	return nil
}

// userDeleted runs in the transaction that deletes a user: their link goes
// with them. Google is told once the deletion is committed, by the caller's
// events.DispatchPending. If that fails or the caller never dispatches,
// the access is still listed in the Google account, but the token that
// could use it is gone.
func userDeleted(s *xorm.Session, userID int64) error {
	account := &Account{}
	has, err := s.Where("user_id = ?", userID).Get(account)
	if err != nil {
		return err
	}
	if _, err := s.Where("user_id = ?", userID).Delete(&ShownCalendar{}); err != nil {
		return err
	}
	if !has {
		return nil
	}
	if _, err := s.Where("user_id = ?", userID).Delete(&Account{}); err != nil {
		return err
	}
	if err := isUnlinking(s, userID, account.Email); err != nil {
		return err
	}
	token, unreadable := open(userID, account.RefreshToken)
	events.OnCommit(s, func() error {
		tokens.Delete(userID)
		forgetEvents(userID)
		switch {
		case unreadable != nil:
			log.Errorf("[Cria Google] Deleting user %d: the stored token can't be read, so it is not revoked at Google: %s", userID, unreadable)
		case !account.Expired:
			// Waited for, so that a command that exits after the deletion
			// still revokes. One call, with its own time limit.
			revokeQuietly(context.Background(), token)
		}
		return nil
	})
	return nil
}

// revoke ends a token at Google, and with it the access the user gave. A
// token Google doesn't know any more counts as revoked.
func revoke(ctx context.Context, token string) error {
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoints.revoke, strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := httpClient().Do(req)
	if err != nil {
		return describeErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusBadRequest {
		return nil
	}
	return fmt.Errorf("status %d", resp.StatusCode)
}

func revokeQuietly(ctx context.Context, token string) {
	if token == "" {
		return
	}
	if err := revoke(context.WithoutCancel(ctx), token); err != nil {
		log.Errorf("[Cria Google] Could not revoke a token that is not kept: %s", err)
	}
}

// tokens holds each user's current access token, in memory only.
var (
	tokens    sync.Map // user id → *oauth2.Token
	refreshes singleflight.Group
)

func remember(userID int64, token *oauth2.Token) {
	tokens.Store(userID, &oauth2.Token{AccessToken: token.AccessToken, Expiry: token.Expiry})
}

// accessToken is a token to call Google with for the user: the one in
// memory while it lasts, else a new one from the stored refresh token.
func accessToken(ctx context.Context, userID int64) (string, error) {
	if cached, ok := tokens.Load(userID); ok {
		if token := cached.(*oauth2.Token); time.Until(token.Expiry) > time.Minute {
			return token.AccessToken, nil
		}
	}
	// One refresh for a user at a time; the others wait for its answer.
	token, err, _ := refreshes.Do(fmt.Sprint(userID), func() (any, error) {
		return refresh(context.WithoutCancel(ctx), userID, true)
	})
	if err != nil {
		return "", err
	}
	return token.(string), nil
}

// refresh gets a new access token with the stored refresh token. again
// allows one more try, with a link made while Google refused the old one.
func refresh(ctx context.Context, userID int64, again bool) (string, error) {
	if !Enabled() {
		return "", &ErrNotConfigured{}
	}
	s := db.NewReadSession()
	account := &Account{}
	has, err := s.Where("user_id = ?", userID).Get(account)
	s.Close()
	if err != nil {
		return "", err
	}
	if !has {
		return "", &ErrNotLinked{}
	}
	if account.Expired {
		return "", &ErrNeedsRelink{}
	}
	stored, err := open(userID, account.RefreshToken)
	if err != nil {
		// Sealed with another key than the server now has.
		log.Errorf("[Cria Google] The stored token of user %d can't be read: %s", userID, err)
		return "", &ErrNeedsRelink{}
	}
	callCtx, cancel := context.WithTimeout(withClient(ctx), callTime)
	defer cancel()
	token, err := oauthConfig().TokenSource(callCtx, &oauth2.Token{RefreshToken: stored}).Token()
	if err != nil {
		var refused *oauth2.RetrieveError
		if errors.As(err, &refused) && refused.ErrorCode == "invalid_grant" {
			expired, err := expire(userID, account.RefreshToken)
			if err != nil {
				return "", err
			}
			if !expired && again {
				// Linked again while Google was asked: the new link's turn.
				return refresh(ctx, userID, false)
			}
			return "", &ErrNeedsRelink{}
		}
		log.Errorf("[Cria Google] A new access token for user %d: %s", userID, describe(err))
		return "", &ErrUnreachable{}
	}
	remember(userID, token)
	return token.AccessToken, nil
}

// expire marks the link as one Google no longer takes. It reports false,
// and changes nothing, when the user has linked again in the meantime.
func expire(userID int64, sealed string) (bool, error) {
	s, err := db.NewWriteSession()
	if err != nil {
		return false, err
	}
	defer s.Close()
	changed, err := s.Where("user_id = ? AND refresh_token = ?", userID, sealed).Cols("expired").Update(&Account{Expired: true})
	if err != nil || changed == 0 {
		return false, err
	}
	if err := s.Commit(); err != nil {
		return false, err
	}
	tokens.Delete(userID)
	forgetEvents(userID)
	return true, nil
}

// describe says what failed without the answer's body, which can hold what
// was sent.
func describe(err error) string {
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) {
		status := 0
		if refused.Response != nil {
			status = refused.Response.StatusCode
		}
		return fmt.Sprintf("status %d, error %q", status, clip(refused.ErrorCode))
	}
	return describeErr(err).Error()
}

// describeErr drops the address from a failed call: a query can hold a
// token.
func describeErr(err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		return fmt.Errorf("%s: %w", failed.Op, failed.Err)
	}
	return err
}

func clip(s string) string {
	if len(s) > 100 {
		return s[:100]
	}
	return s
}

// StandIn points the package at a stand-in for Google at base, called with
// c. For tests only, see package googletest. It returns the way back.
func StandIn(base string, c *http.Client) (restore func()) {
	old := endpoints
	endpoints.auth = base + "/auth"
	endpoints.token = base + "/token"
	endpoints.revoke = base + "/revoke"
	endpoints.userinfo = base + "/userinfo"
	endpoints.calendar = base + "/calendar"
	clientMu.Lock()
	oldClient := client
	client = c
	clientMu.Unlock()
	tokens.Clear()
	clearEvents()
	return func() {
		clearEvents()
		endpoints = old
		clientMu.Lock()
		client = oldClient
		clientMu.Unlock()
		tokens.Clear()
	}
}
