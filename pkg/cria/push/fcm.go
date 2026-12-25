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
	"crypto/sha256"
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

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/jwt"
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
// without one. The file is read once for a path: a file that was wrong is
// read again when the server starts again. What is wrong with it is logged,
// never its content.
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
	sum := sha256.Sum256([]byte("fcm:" + project))
	return hex.EncodeToString(sum[:])
}

// NewDevice is what the Android app sends to subscribe.
type NewDevice struct {
	Token string `json:"token" required:"true" minLength:"1" maxLength:"4096" doc:"The app's registration token, from Firebase Cloud Messaging."`
	Label string `json:"label,omitempty" maxLength:"250" doc:"A name for the device, like \"Pixel 9\"."`
}

// SubscribeDevice saves the Android app's registration token for the user,
// tied to the login session it was sent in, as Subscribe does for a browser.
// A token the server has already moves to this user and session: a token
// is one installation of the app, and whoever has the token has that
// phone. It runs in its own transaction.
func SubscribeDevice(userID int64, sessionID string, in *NewDevice) (*Subscription, error) {
	sender := fcm()
	if sender == nil {
		return nil, &ErrNotConfigured{}
	}
	if sessionID == "" {
		return nil, &ErrNeedsSession{}
	}
	if len(in.Token) > maxFCMToken || !fcmTokenForm.MatchString(in.Token) {
		return nil, &ErrInvalidSubscription{Reason: "the token is not a registration token"}
	}
	want := func() *Subscription {
		return &Subscription{
			UserID:       userID,
			SessionID:    sessionID,
			VAPIDKey:     fcmKeyID(sender.project),
			Kind:         KindFCM,
			Endpoint:     in.Token,
			EndpointHash: endpointHash("fcm:" + in.Token),
			Label:        in.Label,
		}
	}
	always := func(*Subscription) bool { return true }
	sub, err := save(want(), always)
	if db.IsUniqueConstraintError(err, "endpoint_hash") {
		sub, err = save(want(), always) // as in Subscribe
	}
	return sub, err
}

// sendFCM sends the message, as JSON, to one installation of the app. It
// goes as data alone: the app draws the notification itself, with its
// buttons, also when it isn't running.
func sendFCM(payload []byte, sub *Subscription, urgent bool) (status int, err error) {
	sender := fcm()
	if sender == nil {
		return 0, errors.New("no Firebase project is configured")
	}
	access, err := sender.tokens.Token()
	if err != nil {
		return 0, fmt.Errorf("could not sign in to Firebase: %w", stripURL(err))
	}

	android := map[string]any{"ttl": strconv.Itoa(int(timeToLive.Seconds())) + "s", "priority": "NORMAL"}
	if urgent {
		android["priority"] = "HIGH" // wake a sleeping device
	}
	body, err := json.Marshal(map[string]any{"message": map[string]any{
		"token":   sub.Endpoint,
		"data":    map[string]string{"cria": string(payload)},
		"android": android,
	}})
	if err != nil {
		return 0, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf(fcmSendURL, sender.project), bytes.NewReader(body))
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
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096)) // so the connection can be reused
	// 404 is a token Firebase no longer knows: the app was removed, or has
	// a new token. record deletes the subscription then, as for a browser.
	return resp.StatusCode, nil
}
