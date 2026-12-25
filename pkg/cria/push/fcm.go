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
	"crypto/rand"
	"crypto/subtle"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/modules/keyvalue"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/jwt"
	"xorm.io/xorm"
)

// KindFCM is the Android app's subscription: pushes go through Firebase
// Cloud Messaging, to the registration token the app got from it.
const KindFCM = "fcm"

// keyFCMCredentials is the path of the Firebase project's service-account
// file, see docs/cria/config.md. The path, never the file's content: the
// file holds a private key.
const keyFCMCredentials = config.Key("cria.push.fcm.credentialsfile")

const (
	fcmScope = "https://www.googleapis.com/auth/firebase.messaging"
	// A registration token is well under this; Firebase names no limit.
	maxFCMToken = 4096
)

var (
	// Where a message is sent, with the project's id in it. Tests replace it.
	fcmSendURL = "https://fcm.googleapis.com/v1/projects/%s/messages:send"
	// The client for Firebase. Its addresses are Google's, or the token
	// address the server's own credentials file names: nothing a user gave.
	fcmClient = &http.Client{Timeout: sendTimeout}
	// What the server's sign-in to Firebase runs in: it outlives every
	// request, and is made with fcmClient.
	fcmSignIn = context.WithValue(context.Background(), oauth2.HTTPClient, fcmClient)

	// What a registration token is made of. Checked so that nothing else is
	// stored or sent on in its place.
	fcmTokenForm = regexp.MustCompile(`^[A-Za-z0-9_:.\-]+$`)
)

// fcmSender is the Firebase project the server sends through.
type fcmSender struct {
	project string
	// Signs the server in to Firebase, and keeps the sign-in until it runs out.
	tokens oauth2.TokenSource
}

var (
	fcmMu      sync.Mutex
	fcmRead    bool
	fcmPath    string
	fcmCurrent *fcmSender
)

// fcm is the Firebase project of the configured credentials file, or nil
// without one. The file is read once for a path, the first time something
// asks: within a minute of the server's start, when the job for overdue
// reminders first runs. A file that was wrong is read again when the server
// starts again. What is wrong with it is logged, never its content.
func fcm() *fcmSender {
	path := strings.TrimSpace(keyFCMCredentials.GetString())
	fcmMu.Lock()
	defer fcmMu.Unlock()
	if fcmRead && path == fcmPath {
		return fcmCurrent
	}
	fcmRead, fcmPath, fcmCurrent = true, path, nil
	if path == "" {
		return nil
	}
	sender, err := readFCM(path)
	if err != nil {
		log.Errorf("[Cria push] Pushes to the Android app stay off: %s: %s", keyFCMCredentials, err)
		return nil
	}
	fcmCurrent = sender
	return sender
}

// readFCM reads a service-account file as the Firebase console writes it.
//
//nolint:contextcheck // the sign-in it sets up outlives every request, so it takes no request's context
func readFCM(path string) (*fcmSender, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		// The system's own words name the path and nothing of the file.
		return nil, err
	}
	var file struct {
		Type        string `json:"type"`
		ProjectID   string `json:"project_id"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		// Not the JSON error: it can quote the file.
		return nil, errors.New("the file is not JSON")
	}
	switch {
	case file.Type != "service_account":
		return nil, errors.New(`the file is not a service account's key (its "type" is not "service_account")`)
	case file.ProjectID == "" || file.ClientEmail == "" || file.PrivateKey == "":
		return nil, errors.New("the file lacks project_id, client_email or private_key")
	}
	block, _ := pem.Decode([]byte(file.PrivateKey))
	if block == nil {
		return nil, errors.New("the file's private_key is not a PEM key")
	}
	if _, err := x509.ParsePKCS8PrivateKey(block.Bytes); err != nil {
		if _, err := x509.ParsePKCS1PrivateKey(block.Bytes); err != nil {
			return nil, errors.New("the file's private_key can't be read as a key")
		}
	}
	if file.TokenURI == "" {
		file.TokenURI = "https://oauth2.googleapis.com/token"
	}
	sign := &jwt.Config{
		Email:      file.ClientEmail,
		PrivateKey: []byte(file.PrivateKey),
		Scopes:     []string{fcmScope},
		TokenURL:   file.TokenURI,
	}
	return &fcmSender{
		project: file.ProjectID,
		tokens:  sign.TokenSource(fcmSignIn),
	}, nil
}

// FCMProject is the id of the Firebase project the server sends through, or
// empty when it can't push to the Android app. An app is built for one
// project, and only that project's server can reach it. The id is no
// secret: every copy of the app carries it.
func FCMProject() string {
	if sender := fcm(); sender != nil {
		return sender.project
	}
	return ""
}

// fcmKeyID names the Firebase project in a subscription's row, as keyID
// names the VAPID keys: a token is of use with its project alone.
func fcmKeyID(project string) string {
	return sha256Hex("fcm:" + project)
}

// NewDevice is what the Android app sends to subscribe.
type NewDevice struct {
	Token string `json:"token" required:"true" minLength:"1" maxLength:"4096" doc:"The app's registration token, from Firebase Cloud Messaging."`
	Label string `json:"label,omitempty" maxLength:"250" doc:"A name for the device, like \"Pixel 9\"."`
}

// DeviceCode is what the app sends to show that a token is its own.
type DeviceCode struct {
	Token string `json:"token" required:"true" minLength:"1" maxLength:"4096" doc:"The registration token the code was sent to."`
	Code  string `json:"code" required:"true" minLength:"1" maxLength:"200" doc:"The code from the message of type \"cria.confirm\"."`
}

// TypeConfirm is the type of the message that carries a code to the app.
// It is never shown as a notification.
const TypeConfirm = "cria.confirm"

const (
	// A code is good for this long: the message is waited for by an app
	// that is running.
	confirmFor = 10 * time.Minute
	// ConfirmEvery is how often one user may ask for a code. Each one makes
	// the server send a message through Firebase.
	ConfirmEvery = 10 * time.Second
	// How many codes one user may have sent to one phone while a code is
	// good. An app needs one.
	codesOfOneUser = 3
)

// How many codes all users together may have sent to one phone while a code
// is good: what keeps many accounts from sending one phone message after
// message. Above what one user may, so that one account asking for a phone
// that is not theirs does not use up its owner's.
var codesToOnePhone int64 = 20

// awaited is a token a user said is theirs, until the app shows it: one for
// each login session, since each is one installation of the app, kept in
// upstream's key-value store for confirmFor.
type awaited struct {
	TokenHash string
	CodeHash  string
	Label     string
}

func awaitedKey(userID int64, sessionID string) string {
	return "cria_push_confirm_" + strconv.FormatInt(userID, 10) + "_" + sessionID
}

// askedKey is there for ConfirmEvery after a user was sent a code, on
// whichever of their devices.
func askedKey(userID int64) string {
	return "cria_push_confirm_asked_" + strconv.FormatInt(userID, 10)
}

// sentToKey counts the codes sent to a token while a code is good: those
// one user asked for, and with userID 0 those of everyone.
func sentToKey(tokenHash string, userID int64) string {
	key := "cria_push_confirm_asked_token_" + tokenHash
	if userID != 0 {
		key += "_" + strconv.FormatInt(userID, 10)
	}
	return key
}

func (sender *fcmSender) subscription(userID int64, sessionID, token, label string) *Subscription {
	return &Subscription{
		UserID:       userID,
		SessionID:    sessionID,
		VAPIDKey:     fcmKeyID(sender.project),
		Kind:         KindFCM,
		Endpoint:     token,
		EndpointHash: fcmTokenHash(token),
		Label:        label,
	}
}

// StandInProject has the server take the service-account file at path for
// its Firebase project, and gives what puts the setting back. For tests,
// as StandIn is.
func StandInProject(path string) (restore func()) {
	old := keyFCMCredentials.GetString()
	keyFCMCredentials.Set(path)
	return func() { keyFCMCredentials.Set(old) }
}

// StandIn sends the Android app's messages to a stand-in for Firebase at
// base. For tests only, see package pushtest. It returns the way back.
func StandIn(base string) (restore func()) {
	set := func(to string) (was string) {
		fcmMu.Lock()
		defer fcmMu.Unlock()
		was, fcmSendURL = fcmSendURL, to
		return was
	}
	old := set(base + "/v1/projects/%s/messages:send")
	return func() { set(old) }
}

// fcmSendAddress is where a project's messages are sent.
func fcmSendAddress(project string) string {
	fcmMu.Lock()
	defer fcmMu.Unlock()
	return fmt.Sprintf(fcmSendURL, project)
}

// fcmTokenHash is what a registration token's subscription is looked up
// by: in the same column as a browser's endpoint, and never the same as one.
func fcmTokenHash(token string) string {
	return sha256Hex("fcm:" + token)
}

// SubscribeDevice begins subscribing the Android app: the user says that a
// registration token is their phone's. A token is no secret kept by keys,
// as a browser's subscription is, so saying it is not enough: someone who
// learnt another's token could have their own notifications shown on that
// phone, or keep its owner from subscribing. The server sends a code to
// the token through Firebase, which only the app with that token receives,
// and the subscription is saved when the app sends the code back
// (ConfirmDevice).
//
// A token that is this user's subscription already needs no code: it is
// updated (the login session, the label) and returned. Otherwise pending is
// true: a code is on its way, and there is no subscription yet.
func SubscribeDevice(ctx context.Context, userID int64, sessionID string, in *NewDevice) (sub *Subscription, pending bool, err error) {
	sender := fcm()
	if sender == nil {
		return nil, false, &ErrNotConfigured{}
	}
	if sessionID == "" {
		return nil, false, &ErrNeedsSession{}
	}
	if len(in.Token) > maxFCMToken || !fcmTokenForm.MatchString(in.Token) {
		return nil, false, &ErrInvalidSubscription{Reason: "the token is not a registration token"}
	}
	want := sender.subscription(userID, sessionID, in.Token, in.Label)

	sub, err = renew(want)
	if err != nil || sub != nil {
		return sub, false, err
	}

	code, err := awaitCode(userID, sessionID, want.EndpointHash, in.Label)
	if err != nil {
		return nil, false, err
	}
	// Without who asked: the phone it reaches may be a stranger's, and the
	// app sends the code back as whoever is signed in on it.
	payload, err := encode(&Message{Type: TypeConfirm, Code: code})
	if err != nil {
		return nil, false, err
	}
	// Not urgent: the app is open when it subscribes. A message that wakes
	// the phone and shows nothing counts against the app with Firebase,
	// which would then slow down the reminders.
	status, err := sendFCM(ctx, sender, payload, want, false, confirmFor)
	switch {
	case err == nil && status >= 200 && status <= 299:
		return nil, true, nil
	case err == nil && status == http.StatusGone:
		codeNotSent(userID, sessionID, want.EndpointHash)
		return nil, false, &ErrInvalidSubscription{Reason: "Firebase does not know this token for the server's project"}
	default:
		log.Warningf("[Cria push] A code for user %d could not be sent: %s", userID, err)
	}
	codeNotSent(userID, sessionID, want.EndpointHash)
	return nil, false, &ErrFirebaseAway{}
}

// renew updates the subscription of a token that is this user's already,
// through this project: one made through a project the server had before
// is not known to reach the app, and is shown again. It gives nil for a
// token that is not theirs. Looked up and updated in one write session, so
// that it only ever updates a row that is there: one deleted meanwhile is
// not put back without a code.
func renew(want *Subscription) (*Subscription, error) {
	s, err := db.NewWriteSession()
	if err != nil {
		return nil, err
	}
	defer s.Close()

	sub := &Subscription{}
	theirs, err := s.Where("endpoint_hash = ? AND user_id = ? AND vapid_key = ?", want.EndpointHash, want.UserID, want.VAPIDKey).Get(sub)
	if err != nil || !theirs {
		_ = s.Rollback()
		return nil, err
	}
	sub.SessionID, sub.Label = want.SessionID, want.Label
	updated, err := s.ID(sub.ID).Where("user_id = ?", want.UserID).Cols("session_id", "label").Update(sub)
	if err == nil && updated == 0 {
		// Nothing changed, or (MySQL counts only rows it changed) the row
		// went between the two statements: told apart by looking again.
		theirs, err = s.Where("id = ? AND user_id = ?", sub.ID, want.UserID).Exist(&Subscription{})
	}
	if err != nil || !theirs {
		_ = s.Rollback()
		return nil, err
	}
	return sub, s.Commit()
}

// codeNotSent undoes awaitCode for a code that never reached the phone:
// nothing waits for it, and it counts against no phone. The user's own
// wait of ConfirmEvery stays: it is what keeps a request that fails from
// being sent to Firebase over and over.
func codeNotSent(userID int64, sessionID, tokenHash string) {
	_ = keyvalue.Del(awaitedKey(userID, sessionID))
	takeBack([]codeLimit{
		{sentToKey(tokenHash, userID), codesOfOneUser, confirmFor},
		{sentToKey(tokenHash, 0), codesToOnePhone, confirmFor},
	})
}

// A limit on codes: how many may be counted under key within the time.
type codeLimit struct {
	key    string
	most   int64
	within time.Duration
}

// awaitCode makes the code the user's app is to send back for the token,
// and keeps what it is checked against. Kept before the code is sent: the
// app may answer at once.
//
// Refused when the user was sent a code a moment ago, or had several sent
// to this phone, or the phone was sent many by whoever: each code is a
// message through Firebase to a phone that may be someone else's. What one
// user asks for counts against that user first, so that asking for a phone
// does not keep its owner from subscribing it.
func awaitCode(userID int64, sessionID, tokenHash, label string) (code string, err error) {
	limits := []codeLimit{
		{askedKey(userID), 1, ConfirmEvery},
		{sentToKey(tokenHash, userID), codesOfOneUser, confirmFor},
		{sentToKey(tokenHash, 0), codesToOnePhone, confirmFor},
	}
	// Looked at first, all of them: a request that is refused counts
	// against nothing, the user's own allowance included.
	for _, limit := range limits {
		count, _, err := keyvalue.GetInt64(limit.key)
		if err != nil {
			return "", err
		}
		if count >= limit.most {
			return "", &ErrConfirmTooSoon{}
		}
	}
	// Then counted and checked in one step each, in the store itself: it
	// may be one that several instances of the server share, and two
	// requests at the same moment both got past the look above.
	for i, limit := range limits {
		count, err := keyvalue.IncrByWithTTL(limit.key, 1, limit.within)
		if err != nil {
			takeBack(limits[:i])
			return "", err
		}
		if count > limit.most {
			// Refused after all: what this request counted is taken back.
			takeBack(limits[:i+1])
			return "", &ErrConfirmTooSoon{}
		}
	}
	// From here on a failure means no code: what was counted is taken back.
	defer func() {
		if err != nil {
			takeBack(limits)
		}
	}()
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	code = hex.EncodeToString(random)
	return code, keyvalue.PutWithTTL(awaitedKey(userID, sessionID), awaited{
		TokenHash: tokenHash,
		CodeHash:  sha256Hex(code),
		Label:     label,
	}, confirmFor)
}

// takeBack lowers the counts a request raised that got no code after all.
func takeBack(limits []codeLimit) {
	for _, counted := range limits {
		// Only from a count that is still there: one that has run out
		// meanwhile would begin anew below nothing, and allow one more.
		count, exists, err := keyvalue.GetInt64(counted.key)
		if err == nil && exists && count > 0 {
			_, err = keyvalue.IncrByWithTTL(counted.key, -1, counted.within)
		}
		if err != nil {
			log.Warningf("[Cria push] A count of codes could not be taken back: %s", err)
		}
	}
}

// ConfirmDevice saves the subscription SubscribeDevice began, when the code
// is the one that was sent to the token: the request comes from the app
// that has it. A token that was someone else's subscription moves to this
// user then, as the phone did. It runs in its own transaction.
func ConfirmDevice(userID int64, sessionID string, in *DeviceCode) (*Subscription, error) {
	sender := fcm()
	if sender == nil {
		return nil, &ErrNotConfigured{}
	}
	if sessionID == "" {
		return nil, &ErrNeedsSession{}
	}
	wrong := &ErrInvalidSubscription{Reason: "the code is not the one sent to this token, or it has run out"}
	// The code this login session asked for: another session's is not its to answer.
	var asked awaited
	waiting, err := keyvalue.GetWithValue(awaitedKey(userID, sessionID), &asked)
	if err != nil {
		return nil, err
	}
	if !waiting ||
		subtle.ConstantTimeCompare([]byte(asked.TokenHash), []byte(fcmTokenHash(in.Token))) != 1 ||
		subtle.ConstantTimeCompare([]byte(asked.CodeHash), []byte(sha256Hex(in.Code))) != 1 {
		return nil, wrong
	}
	shown := func(*xorm.Session, *Subscription) (bool, error) { return true, nil }
	sub, err := save(sender.subscription(userID, sessionID, in.Token, asked.Label), shown)
	if db.IsUniqueConstraintError(err, "endpoint_hash") {
		sub, err = save(sender.subscription(userID, sessionID, in.Token, asked.Label), shown) // as in Subscribe
	}
	if err != nil {
		// The code is still good: the app may send it again.
		return nil, err
	}
	// One code, one subscription. Spent after the save: sent twice at the
	// same moment, it saves the same subscription twice, which is one.
	if err := keyvalue.Del(awaitedKey(userID, sessionID)); err != nil {
		// The subscription is saved all the same, and the code runs out by itself.
		log.Warningf("[Cria push] A used code of user %d could not be removed: %s", userID, err)
	}
	return sub, nil
}

// Shown is the subscription as its owner is shown it. A browser's endpoint
// is shown as it is: the browser knows it, and it is of no use without the
// keys. The app's registration token is all it takes to subscribe that
// phone, so it is shown as its SHA-256 (hex), which the app can match its
// own against.
func (sub *Subscription) Shown() Subscription {
	shown := *sub
	if shown.Kind == KindFCM {
		shown.Endpoint = sha256Hex(shown.Endpoint)
	}
	return shown
}

// A message as Firebase's HTTP v1 API takes it.
type fcmRequest struct {
	Message fcmMessage `json:"message"`
}

type fcmMessage struct {
	Token   string     `json:"token"`
	Data    fcmData    `json:"data"`
	Android fcmAndroid `json:"android"`
}

// The data of a message: Cria's own message, as JSON, in one field.
type fcmData struct {
	Cria string `json:"cria"`
}

type fcmAndroid struct {
	// "HIGH" wakes a sleeping device, "NORMAL" waits for it to wake.
	Priority string `json:"priority"`
	// How long Firebase keeps the message for a device that is off, in
	// seconds, as "86400s".
	TTL string `json:"ttl"`
}

// access is the token Firebase takes, signing in to Google when the one
// at hand has run out. The sign-in itself knows no context, so it is left
// behind when ctx ends: the request it was made for is answered then, and
// the token it brings is there for the next.
func (sender *fcmSender) access(ctx context.Context) (*oauth2.Token, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type signedIn struct {
		token *oauth2.Token
		err   error
	}
	done := make(chan signedIn, 1)
	go func() {
		token, err := sender.tokens.Token()
		done <- signedIn{token, err}
	}()
	select {
	case got := <-done:
		return got.token, got.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// sendFCM sends the message, as JSON, to one installation of the app. It
// goes as data alone: the app draws the notification itself, with its
// buttons, also when it isn't running. keptFor is how long Firebase keeps
// it for a phone that is off.
// ctx ends the send with the request it is made in; a push from the queue
// has none to end it.
//
// The status is Firebase's, but for a token that will never work with this
// server, which is 410 whatever Firebase answered: record deletes the
// subscription then, as a browser's whose push service says it is gone. No
// other answer says that, so a 404 or 410 of another kind (a project that
// is not there, something in between) comes back as 502.
func sendFCM(ctx context.Context, sender *fcmSender, payload []byte, sub *Subscription, urgent bool, keptFor time.Duration) (status int, err error) {
	if sender == nil {
		return 0, errors.New("no Firebase project is configured")
	}
	access, err := sender.access(ctx)
	if err != nil {
		return 0, fmt.Errorf("could not sign in to Firebase: %w", stripURL(err))
	}

	message := fcmMessage{
		Token:   sub.Endpoint,
		Data:    fcmData{Cria: string(payload)},
		Android: fcmAndroid{Priority: "NORMAL", TTL: strconv.Itoa(int(keptFor.Seconds())) + "s"},
	}
	if urgent {
		message.Android.Priority = "HIGH"
	}
	body, err := json.Marshal(fcmRequest{Message: message})
	if err != nil {
		return 0, err
	}

	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fcmSendAddress(sender.project), bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	access.SetAuthHeader(req)
	resp, err := fcmClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("could not reach Firebase: %w", stripURL(err))
	}
	defer resp.Body.Close()
	said, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return resp.StatusCode, nil
	}
	dead, reason := readFCMRefusal(said)
	if dead {
		return http.StatusGone, nil
	}
	// Not about the token, whatever the status: Firebase's 404 for a
	// project that is not there must not end a subscription.
	return 0, &fcmRefusal{status: resp.StatusCode, reason: reason}
}

// fcmRefusal is Firebase refusing a message for a reason that is not the
// token's: with its status, and the name Firebase gives the reason.
type fcmRefusal struct {
	status int
	reason string
}

func (err *fcmRefusal) Error() string {
	if err.reason == "" {
		return "Firebase answered " + strconv.Itoa(err.status)
	}
	return "Firebase answered " + strconv.Itoa(err.status) + " " + err.reason
}

// readFCMRefusal reads Firebase's refusal of a message: the name it gives
// the reason (one of its own fixed words, like PERMISSION_DENIED, or
// nothing when the answer is not Firebase's), and whether it says that the
// token will never work with this server. That is a token Firebase
// no longer knows (the app was removed, or has a new one), one of another
// Firebase project, or something that is no token at all. Any other
// refusal (the server's own sign-in, the message, too many at once) says
// nothing about the token.
func readFCMRefusal(said []byte) (dead bool, reason string) {
	var refusal struct {
		Error struct {
			Status  string `json:"status"`
			Details []struct {
				ErrorCode       string `json:"errorCode"`
				FieldViolations []struct {
					Field string `json:"field"`
				} `json:"fieldViolations"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(said, &refusal); err != nil {
		return false, ""
	}
	code := ""
	tokenAtFault := false
	for _, detail := range refusal.Error.Details {
		if detail.ErrorCode != "" {
			code = detail.ErrorCode
		}
		for _, violation := range detail.FieldViolations {
			tokenAtFault = tokenAtFault || violation.Field == "message.token"
		}
	}
	reason = fcmReason(code, refusal.Error.Status)
	switch {
	case code == "UNREGISTERED" || code == "SENDER_ID_MISMATCH":
		// Firebase's own words about the token. A bare "not found" is not:
		// a project that is not there answers so for every token.
		return true, reason
	case code == "INVALID_ARGUMENT" || (code == "" && refusal.Error.Status == "INVALID_ARGUMENT"):
		// Also what a message Firebase can't take gets: only the token's
		// own fault ends the subscription.
		return tokenAtFault, reason
	}
	return false, reason
}

// fcmWord is what Firebase's names for a reason look like. Anything else in
// their place is not written to the log.
var fcmWord = regexp.MustCompile(`^[A-Z_]{1,64}$`)

func fcmReason(code, status string) string {
	for _, word := range []string{code, status} {
		if fcmWord.MatchString(word) {
			return word
		}
	}
	return ""
}
