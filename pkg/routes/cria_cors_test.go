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

	"code.vikunja.io/api/pkg/config"
	criaapp "code.vikunja.io/api/pkg/cria/app"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// criaCORSEcho is a server with Cria's middleware in front of one that
// stands for upstream's, as routes.go has them.
func criaCORSEcho() *echo.Echo {
	e := echo.New()
	e.Use(criaAppCORS())
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		UnsafeAllowOriginFunc: func(_ *echo.Context, origin string) (string, bool, error) {
			return matchCORSOrigin(origin, config.CorsOrigins.GetStringSlice())
		},
		AllowCredentials: true,
	}))
	answer := func(c *echo.Context) error { return c.String(http.StatusOK, "ok") }
	e.GET("/api/v2/info", answer)
	e.GET("/dav/principals", answer)
	return e
}

func criaCORSAsk(e *echo.Echo, method, target, origin string) http.Header {
	req := httptest.NewRequest(method, target, nil)
	req.Header.Set("Origin", origin)
	if method == http.MethodOptions {
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		req.Header.Set("Access-Control-Request-Headers", "authorization")
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Header()
}

func TestCriaAppCORS(t *testing.T) {
	before := config.CorsOrigins.GetStringSlice()
	enabled := config.CorsEnable.GetBool()
	t.Cleanup(func() {
		config.CorsOrigins.Set(before)
		config.CorsEnable.Set(enabled)
		config.Key("cria.app.disabled").Set(false)
	})
	config.CorsEnable.Set(true)
	config.CorsOrigins.Set([]string{"http://127.0.0.1:*", "https://cria.example.com"})
	e := criaCORSEcho()

	t.Run("the app's origin is let in, without credentials", func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodOptions} {
			got := criaCORSAsk(e, method, "/api/v2/info", criaapp.Origin)
			assert.Equal(t, criaapp.Origin, got.Get("Access-Control-Allow-Origin"), method)
			assert.Empty(t, got.Get("Access-Control-Allow-Credentials"), method)
			assert.Contains(t, got.Values("Vary"), "Origin", method)
		}
		got := criaCORSAsk(e, http.MethodOptions, "/api/v2/info", criaapp.Origin)
		assert.Equal(t, "authorization", got.Get("Access-Control-Allow-Headers"))
		assert.Contains(t, got.Get("Access-Control-Allow-Methods"), http.MethodGet)
	})

	t.Run("what the server is set to let in is upstream's business as before", func(t *testing.T) {
		got := criaCORSAsk(e, http.MethodGet, "/api/v2/info", "https://cria.example.com")
		assert.Equal(t, "https://cria.example.com", got.Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "true", got.Get("Access-Control-Allow-Credentials"))
	})

	t.Run("the app's origin and no other like it", func(t *testing.T) {
		for _, origin := range []string{"https://localhost:8443", "https://localhost.example.com", "http://localhost.example.com", "https://example.com"} {
			for _, method := range []string{http.MethodGet, http.MethodOptions} {
				assert.Empty(t, criaCORSAsk(e, method, "/api/v2/info", origin).Get("Access-Control-Allow-Origin"), origin)
			}
		}
	})

	t.Run("not where upstream's steps aside either", func(t *testing.T) {
		assert.Empty(t, criaCORSAsk(e, http.MethodGet, "/dav/principals", criaapp.Origin).Get("Access-Control-Allow-Origin"))
	})

	t.Run("named in cors.origins, it is the server's own choice", func(t *testing.T) {
		config.CorsOrigins.Set([]string{criaapp.Origin})
		defer config.CorsOrigins.Set([]string{"https://cria.example.com"})
		require.False(t, criaAppOriginLetIn())
		got := criaCORSAsk(e, http.MethodGet, "/api/v2/info", criaapp.Origin)
		assert.Equal(t, criaapp.Origin, got.Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "true", got.Get("Access-Control-Allow-Credentials"))
	})

	t.Run("a server set to do nothing for the app lets in what it is set to, and no more", func(t *testing.T) {
		config.Key("cria.app.disabled").Set(true)
		defer config.Key("cria.app.disabled").Set(false)
		for _, method := range []string{http.MethodGet, http.MethodOptions} {
			assert.Empty(t, criaCORSAsk(e, method, "/api/v2/info", criaapp.Origin).Get("Access-Control-Allow-Origin"), method)
		}
		assert.Equal(t, "https://cria.example.com", criaCORSAsk(e, http.MethodGet, "/api/v2/info", "https://cria.example.com").Get("Access-Control-Allow-Origin"))
	})

	t.Run("with CORS turned off, nothing is let in", func(t *testing.T) {
		config.CorsEnable.Set(false)
		defer config.CorsEnable.Set(true)
		assert.Empty(t, criaCORSAsk(e, http.MethodGet, "/api/v2/info", criaapp.Origin).Get("Access-Control-Allow-Origin"))
	})
}
