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

package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const criaTestIndex = "<html><script>\n\twindow.API_URL = ''\n</script><div id=\"app\"></div></html>"

// criaTestClassic stands in for upstream's handler: it answers with the path
// it was given, or leaves the request to the rest for "/missing".
func criaTestClassic(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Request().URL.Path == "/missing" {
			return next(c)
		}
		return c.String(http.StatusOK, "classic:"+c.Request().URL.Path+"?"+c.Request().URL.RawQuery)
	}
}

func newCriaStaticEcho(files fstest.MapFS) *echo.Echo {
	log.InitLogger()
	e := echo.New()
	var seen string
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			err := next(c)
			seen = c.Request().URL.Path
			c.Response().Header().Set("X-Seen-After", seen)
			return err
		}
	})
	e.Use(criaStaticFrom(files, criaTestClassic))
	e.GET("/api/v2/ping", func(c *echo.Context) error {
		return c.String(http.StatusOK, "pong")
	})
	e.GET("/health", func(c *echo.Context) error {
		return c.String(http.StatusOK, "healthy")
	})
	return e
}

func criaStaticGet(e *echo.Echo, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestCriaStatic(t *testing.T) {
	files := fstest.MapFS{
		"dist/index.html":           {Data: []byte(criaTestIndex)},
		"dist/assets/app-abc123.js": {Data: []byte("console.log('cria')")},
		"dist/sw.js":                {Data: []byte("// worker")},
		"dist/icons/icon.js":        {Data: []byte("// not named after its content")},
		"dist/manifest.webmanifest": {Data: []byte(`{"name":"Cria"}`)},
		"dist/classical.txt":        {Data: []byte("not the stock app")},
	}
	e := newCriaStaticEcho(files)

	t.Run("the app at the root", func(t *testing.T) {
		rec := criaStaticGet(e, "/")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `<div id="app">`)
		assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
		assert.Equal(t, cacheControlNone, rec.Header().Get("Cache-Control"))
	})

	t.Run("the app is never shown inside another page", func(t *testing.T) {
		for _, target := range []string{"/", "/index.html", "/today", "/oauth/authorize?client_id=x"} {
			rec := criaStaticGet(e, target)
			require.Equal(t, http.StatusOK, rec.Code, target)
			assert.Equal(t, "frame-ancestors 'none'", rec.Header().Get("Content-Security-Policy"), target)
			assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"), target)
		}
	})

	t.Run("the page asked for by its file name has the public URL too", func(t *testing.T) {
		rec := criaStaticGet(e, "/index.html")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, criaStaticGet(e, "/").Body.String(), rec.Body.String())
		assert.Equal(t, cacheControlNone, rec.Header().Get("Cache-Control"))
	})

	t.Run("the app for an address of its own", func(t *testing.T) {
		for _, target := range []string{"/today", "/tasks/12", "/lists/3?sort=due", "/classical"} {
			rec := criaStaticGet(e, target)
			require.Equal(t, http.StatusOK, rec.Code, target)
			assert.Contains(t, rec.Body.String(), `<div id="app">`, target)
		}
	})

	t.Run("a file of the build, cached for good", func(t *testing.T) {
		rec := criaStaticGet(e, "/assets/app-abc123.js")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "console.log('cria')", rec.Body.String())
		assert.Equal(t, cacheControlMax, rec.Header().Get("Cache-Control"))
		assert.NotEmpty(t, rec.Header().Get("Etag"))
	})

	t.Run("what the build doesn't name after its content is asked for again", func(t *testing.T) {
		for _, target := range []string{"/sw.js", "/icons/icon.js"} {
			rec := criaStaticGet(e, target)
			require.Equal(t, http.StatusOK, rec.Code, target)
			assert.Equal(t, cacheControlNone, rec.Header().Get("Cache-Control"), target)
			assert.NotEmpty(t, rec.Header().Get("Etag"), target)
		}
	})

	t.Run("the manifest says what it is", func(t *testing.T) {
		rec := criaStaticGet(e, "/manifest.webmanifest")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/manifest+json", rec.Header().Get("Content-Type"))
	})

	t.Run("a file that hasn't changed isn't sent again", func(t *testing.T) {
		etag := criaStaticGet(e, "/sw.js").Header().Get("Etag")
		req := httptest.NewRequest(http.MethodGet, "/sw.js", nil)
		req.Header.Set("If-None-Match", etag)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotModified, rec.Code)
	})

	t.Run("a file of a build that is gone is not found", func(t *testing.T) {
		rec := criaStaticGet(e, "/assets/app-old999.js")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.NotContains(t, rec.Body.String(), `<div id="app">`)
	})

	t.Run("a file whose name starts like the prefix is the app's", func(t *testing.T) {
		rec := criaStaticGet(e, "/classical.txt")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "not the stock app", rec.Body.String())
	})

	t.Run("nothing outside the build", func(t *testing.T) {
		for _, target := range []string{"/../secret", "/assets/../../secret", "/%2e%2e/%2e%2e/secret", "/..%2f..%2fsecret"} {
			rec := criaStaticGet(e, target)
			assert.NotContains(t, rec.Body.String(), "secret", target)
		}
	})

	t.Run("the server's own routes", func(t *testing.T) {
		rec := criaStaticGet(e, "/api/v2/ping")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "pong", rec.Body.String())

		rec = criaStaticGet(e, "/health")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "healthy", rec.Body.String())

		rec = criaStaticGet(e, "/api/v2/nothing")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.NotContains(t, rec.Body.String(), `<div id="app">`)
	})

	t.Run("the stock app under its prefix, which it doesn't see", func(t *testing.T) {
		for target, want := range map[string]string{
			"/classic":                  "classic:/?",
			"/classic/":                 "classic:/?",
			"/classic/tasks/12":         "classic:/tasks/12?",
			"/classic/?userEmail=a%40b": "classic:/?userEmail=a%40b",
			"/classic/sw.js":            "classic:/sw.js?",
		} {
			rec := criaStaticGet(e, target)
			require.Equal(t, http.StatusOK, rec.Code, target)
			assert.Equal(t, want, rec.Body.String(), target)
		}
	})

	t.Run("the request is whole again after the stock app", func(t *testing.T) {
		rec := criaStaticGet(e, "/classic/tasks/12")
		assert.Equal(t, "/classic/tasks/12", rec.Header().Get("X-Seen-After"))
	})

	t.Run("no API under the prefix", func(t *testing.T) {
		for _, target := range []string{"/classic/api", "/classic/api/v2/ping"} {
			rec := criaStaticGet(e, target)
			assert.Equal(t, http.StatusNotFound, rec.Code, target)
			assert.NotEqual(t, "pong", rec.Body.String(), target)
		}
	})

	t.Run("what the stock app leaves is not answered with Cria's app", func(t *testing.T) {
		rec := criaStaticGet(e, "/classic/missing")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestCriaStaticHasThePublicURL(t *testing.T) {
	before := config.ServicePublicURL.GetString()
	config.ServicePublicURL.Set("https://todo.example.com/")
	t.Cleanup(func() { config.ServicePublicURL.Set(before) })

	e := newCriaStaticEcho(fstest.MapFS{"dist/index.html": {Data: []byte(criaTestIndex)}})

	for _, target := range []string{"/", "/today", "/index.html"} {
		rec := criaStaticGet(e, target)
		require.Equal(t, http.StatusOK, rec.Code, target)
		assert.Contains(t, rec.Body.String(), "window.API_URL = 'https://todo.example.com'", target)
	}
}

// A server built without the app (dist/ holds only .gitkeep) has no page
// for /, and says so instead of failing.
func TestCriaStaticWithoutABuild(t *testing.T) {
	e := newCriaStaticEcho(fstest.MapFS{"dist/.gitkeep": {}})

	for _, target := range []string{"/", "/today"} {
		rec := criaStaticGet(e, target)
		assert.Equal(t, http.StatusNotFound, rec.Code, target)
	}

	rec := criaStaticGet(e, "/api/v2/ping")
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = criaStaticGet(e, "/classic/")
	assert.Equal(t, http.StatusOK, rec.Code)
}
