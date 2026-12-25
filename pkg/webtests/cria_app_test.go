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

package webtests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/auth/oauth2server"
	"code.vikunja.io/api/pkg/routes"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// criaAppSignIn signs testuser1 in as a client of a name with the code sent
// to an address, the way an app does, and says whether the sign-in is one
// that lasts.
func criaAppSignIn(t *testing.T, e *echo.Echo, clientID, waitingAt string) bool {
	t.Helper()
	const verifier = "cria-app-sign-in-verifier"
	body := authorizeRequestBody("code", clientID, waitingAt, pkceChallenge(verifier), "S256", "")
	rec := humaRequest(t, e, http.MethodPost, "/api/v2/oauth/authorize", string(body), humaTokenFor(t, &testuser1), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var authorized oauth2server.AuthorizeResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &authorized))

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {authorized.Code},
		"client_id":     {clientID},
		"redirect_uri":  {waitingAt},
		"code_verifier": {verifier},
	}
	rec = humaRequest(t, e, http.MethodPost, "/api/v2/oauth/token", form.Encode(), "", "application/x-www-form-urlencoded")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var token oauth2server.TokenResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &token))
	require.NotEmpty(t, token.RefreshToken)

	s := db.NewSession()
	defer s.Close()
	session, err := models.GetSessionByRefreshToken(s, token.RefreshToken)
	require.NoError(t, err)
	return session.IsLongSession
}

// The Android app stays signed in as long as "stay signed in" does. Any
// other client gets what upstream gives it, and so does one that takes the
// app's name with the code sent somewhere else.
func TestCriaAppSessionLasts(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)

	assert.True(t, criaAppSignIn(t, e, oauth2server.CriaAppClientID, oauth2server.CriaAppRedirectURI))
	assert.False(t, criaAppSignIn(t, e, "vikunja", oauth2server.CriaAppRedirectURI))
	assert.False(t, criaAppSignIn(t, e, oauth2server.CriaAppClientID, "vikunja-other://signed-in"))
	assert.False(t, criaAppSignIn(t, e, oauth2server.CriaAppClientID, "http://127.0.0.1:8080/signed-in"))

	// A server set to do nothing for the app gives it what any client gets.
	config.Key("cria.app.disabled").Set(true)
	t.Cleanup(func() { config.Key("cria.app.disabled").Set(false) })
	assert.False(t, criaAppSignIn(t, e, oauth2server.CriaAppClientID, oauth2server.CriaAppRedirectURI))
}

// The server answers the Android app's origin as one it lets in, as it is
// installed: the app's requests are cross-origin to every server.
func TestCriaAppOriginIsLetIn(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)

	asked := func(origin string) string {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, "/api/v2/info", nil)
		require.NoError(t, err)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		req.Header.Set("Access-Control-Request-Headers", "authorization")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec.Header().Get("Access-Control-Allow-Origin")
	}
	assert.Equal(t, routes.CriaAppOrigin, asked(routes.CriaAppOrigin))
	assert.Empty(t, asked("https://example.com"))

	// Not on a server set to do nothing for the app. The setting is read
	// when the server starts.
	config.Key("cria.app.disabled").Set(true)
	t.Cleanup(func() { config.Key("cria.app.disabled").Set(false) })
	e, err = setupTestEnv()
	require.NoError(t, err)
	assert.Empty(t, asked(routes.CriaAppOrigin))
}
