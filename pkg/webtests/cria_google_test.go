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
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/cria/google/googletest"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// criaGoogleStart starts a linking as the user's browser does, and returns
// the cookie it got and the state Google would send it back with.
func criaGoogleStart(t *testing.T, e *echo.Echo, f *googletest.Fake, token string) (cookie *http.Cookie, state string) {
	t.Helper()
	rec := humaRequest(t, e, http.MethodPost, "/api/v2/google/auth-url", "", token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		URL string `json:"url"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	return cookies[0], f.Consent(t, body.URL)
}

// criaGoogleReturn is Google's redirect back, in a browser holding the
// cookie. It returns where the browser is sent next.
func criaGoogleReturn(t *testing.T, e *echo.Echo, cookie *http.Cookie, query url.Values) (location string, rec *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v2/google/callback?"+query.Encode(), nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	return rec.Header().Get("Location"), rec
}

func TestCriaGoogle(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	other := humaTokenFor(t, &testuser2)

	t.Run("while the server has no OAuth client", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/google", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"configured":false,"linked":false,"email":"","scopes":[],"needs_relink":false,"linked_at":"0001-01-01T00:00:00Z"`)

		rec = humaRequest(t, e, http.MethodPost, "/api/v2/google/auth-url", "", me, "")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Result().Cookies())

		location, _ := criaGoogleReturn(t, e, nil, url.Values{"state": {"x"}, "code": {"y"}})
		assert.Equal(t, google.PublicURL()+"?google=failed", location)

		public := config.ServicePublicURL.GetString()
		config.ServicePublicURL.Set("")
		location, _ = criaGoogleReturn(t, e, nil, url.Values{"state": {"x"}, "code": {"y"}})
		config.ServicePublicURL.Set(public)
		assert.Equal(t, "/?google=failed", location, "not back to the callback")
	})

	f := googletest.Start(t)

	t.Run("needs a login, but for Google's redirect", func(t *testing.T) {
		for _, route := range [][2]string{
			{http.MethodGet, "/api/v2/google"},
			{http.MethodPost, "/api/v2/google/auth-url"},
			{http.MethodDelete, "/api/v2/google"},
			{http.MethodGet, "/api/v2/google/calendars"},
			{http.MethodPut, "/api/v2/google/calendars/shown"},
		} {
			rec := humaRequest(t, e, route[0], route[1], `{"shown":[]}`, "", "")
			assert.Equal(t, http.StatusUnauthorized, rec.Code, route)
		}
	})

	t.Run("no calendars without a link", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/google/calendars", "", me, "")
		assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodDelete, "/api/v2/google", "", me, "")
		assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	})

	t.Run("the cookie is for Google's redirect only", func(t *testing.T) {
		cookie, _ := criaGoogleStart(t, e, f, me)
		assert.Equal(t, "cria_google_link", cookie.Name)
		assert.Equal(t, "/api/v2/google/callback", cookie.Path)
		assert.True(t, cookie.HttpOnly)
		assert.True(t, cookie.Secure, "the public URL is https")
		assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
		assert.Equal(t, int(google.LinkingTime.Seconds()), cookie.MaxAge, "as long as the state lasts")
	})

	t.Run("a link sent to someone else doesn't link their account", func(t *testing.T) {
		_, state := criaGoogleStart(t, e, f, me)
		location, _ := criaGoogleReturn(t, e, nil, url.Values{"state": {state}, "code": {"code-1"}})
		assert.Equal(t, config.ServicePublicURL.GetString()+"?google=expired", location)

		theirs, _ := criaGoogleStart(t, e, f, other)
		location, _ = criaGoogleReturn(t, e, theirs, url.Values{"state": {state}, "code": {"code-1"}})
		assert.Contains(t, location, "?google=expired", "nor with the cookie of another linking")
	})

	t.Run("the user says no", func(t *testing.T) {
		cookie, state := criaGoogleStart(t, e, f, me)
		location, rec := criaGoogleReturn(t, e, cookie, url.Values{"state": {state}, "error": {"access_denied"}})
		assert.Contains(t, location, "?google=denied")
		cleared := rec.Result().Cookies()
		require.Len(t, cleared, 1)
		assert.Negative(t, cleared[0].MaxAge, "the cookie is done")
		assert.Empty(t, cleared[0].Value)
	})

	t.Run("linking, the status and the calendars", func(t *testing.T) {
		cookie, state := criaGoogleStart(t, e, f, me)
		location, _ := criaGoogleReturn(t, e, cookie, url.Values{"state": {state}, "code": {"code-1"}})
		assert.Equal(t, config.ServicePublicURL.GetString()+"?google=linked", location)

		location, _ = criaGoogleReturn(t, e, cookie, url.Values{"state": {state}, "code": {"code-1"}})
		assert.Contains(t, location, "?google=failed", "a code works once")

		rec := humaRequest(t, e, http.MethodGet, "/api/v2/google", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"linked":true`)
		assert.Contains(t, rec.Body.String(), `"email":"someone@example.com"`)
		assert.NotContains(t, rec.Body.String(), "refresh")

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/google", "", other, "")
		assert.Contains(t, rec.Body.String(), `"linked":false`, "only for the one who linked")
		rec = humaRequest(t, e, http.MethodGet, "/api/v2/google/calendars", "", other, "")
		assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/google/calendars", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `[
			{"id":"someone@example.com","name":"Mine","color":"#9fe1e7","primary":true,"access_role":"owner","shown":true},
			{"id":"family@group.calendar.example.com","name":"Family","color":"#16a765","primary":false,"access_role":"writer","shown":false},
			{"id":"holidays@group.calendar.example.com","name":"Holidays","color":"","primary":false,"access_role":"reader","shown":false}
		]`, rec.Body.String())
	})

	t.Run("choosing calendars", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPut, "/api/v2/google/calendars/shown", `{"shown":["family@group.calendar.example.com"]}`, me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"id":"family@group.calendar.example.com","name":"Family","color":"#16a765","primary":false,"access_role":"writer","shown":true`)
		assert.Contains(t, rec.Body.String(), `"primary":true,"access_role":"owner","shown":false`)

		rec = humaRequest(t, e, http.MethodPut, "/api/v2/google/calendars/shown", `{"shown":["nobody@example.com"]}`, me, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodPut, "/api/v2/google/calendars/shown", `{}`, me, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())

		// The choice has a path of its own: next to the list's GET, a PUT
		// would get a PATCH made for it that sends the list back as the choice.
		for _, path := range []string{"/api/v2/google/calendars", "/api/v2/google/calendars/shown"} {
			rec = humaRequest(t, e, http.MethodPatch, path, `{"shown":[]}`, me, "application/merge-patch+json")
			assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, rec.Code, path)
		}
	})

	t.Run("Google's troubles", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Down = true })
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/google/calendars", "", me, "")
		assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodDelete, "/api/v2/google", "", me, "")
		assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		f.Set(func(f *googletest.Fake) { f.Down = false })
	})

	t.Run("unlinking", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodDelete, "/api/v2/google", "", me, "")
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
		assert.Equal(t, []string{"refresh-1"}, f.Revoked)
		rec = humaRequest(t, e, http.MethodGet, "/api/v2/google", "", me, "")
		assert.Contains(t, rec.Body.String(), `"linked":false`)
	})

	t.Run("linking again after Google dropped the link", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Code = "code-2" })
		cookie, state := criaGoogleStart(t, e, f, me)
		location, _ := criaGoogleReturn(t, e, cookie, url.Values{"state": {state}, "code": {"code-2"}})
		require.Contains(t, location, "?google=linked")

		f.EndRefreshTokens()
		f.EndAccessTokens()
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/google/calendars", "", me, "")
		assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		rec = humaRequest(t, e, http.MethodGet, "/api/v2/google", "", me, "")
		assert.Contains(t, rec.Body.String(), `"needs_relink":true`)
	})
}

// The Android app keeps no cookies and opens Google outside itself: it
// holds the key, and finishes the linking itself.
func TestCriaGoogleInApp(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	other := humaTokenFor(t, &testuser2)
	f := googletest.Start(t)

	start := func(t *testing.T) (key, state string) {
		t.Helper()
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/google/auth-url?app=true", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Result().Cookies(), "the app keeps none")
		assert.Empty(t, rec.Header().Values("Set-Cookie"))
		var body struct {
			URL string `json:"url"`
			Key string `json:"key"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.NotEmpty(t, body.Key)
		return body.Key, f.Consent(t, body.URL)
	}
	finish := func(t *testing.T, token, state, key, code string) string {
		t.Helper()
		sent, err := json.Marshal(map[string]string{"state": state, "key": key, "code": code})
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/google/link", string(sent), token, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body struct {
			Outcome string `json:"outcome"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body.Outcome
	}
	linked := func(t *testing.T, token string) bool {
		t.Helper()
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/google", "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return strings.Contains(rec.Body.String(), `"linked":true`)
	}

	t.Run("finishing needs a login", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/google/link", `{"state":"x","key":"y"}`, "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	})

	key, state := start(t)

	t.Run("Google's redirect opens the app, and links nothing", func(t *testing.T) {
		location, _ := criaGoogleReturn(t, e, nil, url.Values{"state": {state}, "code": {"code-1"}})
		assert.Equal(t, google.AppLink+"?"+url.Values{"state": {state}, "code": {"code-1"}}.Encode(), location)
		// Nor with the key as a cookie: the app's linking is the app's to finish.
		location, _ = criaGoogleReturn(t, e, &http.Cookie{Name: "cria_google_link", Value: key}, url.Values{"state": {state}, "code": {"code-1"}})
		assert.True(t, strings.HasPrefix(location, google.AppLink+"?"), location)
		location, _ = criaGoogleReturn(t, e, nil, url.Values{"state": {state}, "error": {"access_denied"}})
		assert.Equal(t, google.AppLink+"?"+url.Values{"state": {state}, "error": {"access_denied"}}.Encode(), location)
		assert.False(t, linked(t, me))
		assert.Zero(t, f.Exchanges, "Google wasn't asked")
	})

	t.Run("only the one who started it finishes it, with the key", func(t *testing.T) {
		assert.Equal(t, "expired", finish(t, other, state, key, "code-1"), "someone else, with all of it")
		assert.Equal(t, "expired", finish(t, me, state, "another key", "code-1"))
		otherKey, _ := start(t)
		assert.Equal(t, "expired", finish(t, me, state, otherKey, "code-1"), "the key of another linking")
		assert.False(t, linked(t, me))
		assert.False(t, linked(t, other))
		assert.Zero(t, f.Exchanges, "Google wasn't asked")
	})

	t.Run("a linking begun in a browser is not finished here", func(t *testing.T) {
		cookie, browserState := criaGoogleStart(t, e, f, me)
		assert.Equal(t, "expired", finish(t, me, browserState, cookie.Value, "code-1"))
		assert.False(t, linked(t, me))
	})

	t.Run("the person says no", func(t *testing.T) {
		sent, err := json.Marshal(map[string]string{"state": state, "key": key, "error": "access_denied"})
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/google/link", string(sent), me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"outcome":"denied"`)
	})

	t.Run("the app finishes", func(t *testing.T) {
		// Consent was last given to another linking: Google's stand-in
		// holds one challenge at a time.
		key, state := start(t)
		assert.Equal(t, "linked", finish(t, me, state, key, "code-1"))
		assert.True(t, linked(t, me))
		assert.False(t, linked(t, other))
		assert.Equal(t, "failed", finish(t, me, state, key, "code-1"), "a code works once")
	})
}

func TestCriaCalendarEvents(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)
	other := humaTokenFor(t, &testuser2)
	const week = "/api/v2/calendar/events?from=2026-03-02T00:00:00%2B01:00&to=2026-03-09T00:00:00%2B01:00"

	rec := humaRequest(t, e, http.MethodGet, week, "", "", "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	rec = humaRequest(t, e, http.MethodGet, week, "", me, "")
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code, "the server has no OAuth client: %s", rec.Body.String())

	f := googletest.Start(t)
	rec = humaRequest(t, e, http.MethodGet, week, "", me, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, "nothing linked: %s", rec.Body.String())
	f.Set(func(f *googletest.Fake) {
		f.Events["someone@example.com"] = []map[string]any{
			{"id": "trip", "status": "confirmed", "summary": "Trip", "htmlLink": "https://calendar.example.com/event?eid=trip",
				"start": map[string]any{"date": "2026-03-06"}, "end": map[string]any{"date": "2026-03-08"}},
		}
		f.Events["family@group.calendar.example.com"] = []map[string]any{
			{"id": "call", "status": "confirmed", "summary": "Call across the ocean", "location": "Online",
				"start":              map[string]any{"dateTime": "2026-03-02T19:00:00-05:00", "timeZone": "America/New_York"},
				"end":                map[string]any{"dateTime": "2026-03-02T20:00:00-05:00", "timeZone": "America/New_York"},
				"extendedProperties": map[string]any{"private": map[string]any{"criaTask": "7"}}},
		}
		f.EventsStatus["holidays@group.calendar.example.com"] = http.StatusInternalServerError
	})
	cookie, state := criaGoogleStart(t, e, f, me)
	location, _ := criaGoogleReturn(t, e, cookie, url.Values{"state": {state}, "code": {"code-1"}})
	require.Contains(t, location, "?google=linked")
	rec = humaRequest(t, e, http.MethodPut, "/api/v2/google/calendars/shown",
		`{"shown":["someone@example.com","family@group.calendar.example.com","holidays@group.calendar.example.com"]}`, me, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	t.Run("two calendars' events, and the one that failed", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, week, "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got struct {
			Events    []map[string]any `json:"events"`
			Calendars []map[string]any `json:"calendars"`
			Failed    []map[string]any `json:"failed"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		require.Len(t, got.Events, 2)
		assert.Equal(t, map[string]any{
			"id": "call", "calendar_id": "family@group.calendar.example.com", "title": "Call across the ocean",
			"start": "2026-03-02T19:00:00-05:00", "end": "2026-03-02T20:00:00-05:00", "all_day": false,
			"time_zone": "America/New_York", "location": "Online", "link": "", "task_id": float64(7),
		}, got.Events[0])
		assert.Equal(t, map[string]any{
			"id": "trip", "calendar_id": "someone@example.com", "title": "Trip",
			"start": "2026-03-06T00:00:00Z", "end": "2026-03-08T00:00:00Z", "all_day": true,
			"time_zone": "", "location": "", "link": "https://calendar.example.com/event?eid=trip", "task_id": float64(0),
		}, got.Events[1])
		require.Len(t, got.Calendars, 3)
		assert.Equal(t, "#9fe1e7", got.Calendars[0]["color"])
		assert.Equal(t, []map[string]any{{"calendar_id": "holidays@group.calendar.example.com", "reason": "unavailable"}}, got.Failed)
	})

	t.Run("ranges", func(t *testing.T) {
		for _, query := range []string{
			"",
			"?from=2026-03-02T00:00:00Z",
			"?from=2026-03-02T00:00:00Z&to=2026-03-02T00:00:00Z",
			"?from=2026-03-02T00:00:00Z&to=2026-04-14T00:00:01Z",
			"?from=monday&to=sunday",
		} {
			rec := humaRequest(t, e, http.MethodGet, "/api/v2/calendar/events"+query, "", me, "")
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s: %s", query, rec.Body.String())
		}
	})

	t.Run("only your own", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, week, "", other, "")
		assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	})
}
