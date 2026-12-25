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
	"strings"

	"code.vikunja.io/api/pkg/config"
	criaapp "code.vikunja.io/api/pkg/cria/app"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// criaAppCORS lets the Android app's origin in, so that the app works with
// a server as it is installed: the app's requests are cross-origin to every
// server. Upstream's own defaults let in http://localhost and
// http://127.0.0.1 on any port for the same reason.
//
// It stands in front of upstream's CORS middleware and answers for that one
// origin alone. Unlike upstream's, it does not say that credentials are
// allowed: the app sends none (it signs in with a token it asks for), and
// its origin is that of every app built the same way, so nothing a browser
// would send by itself is made readable from there.
//
// It steps aside, and leaves the origin to upstream's middleware and what
// the server is set to, when cors.enable is off, when cria.app.disabled is
// set, and when cors.origins names the origin itself.
func criaAppCORS() echo.MiddlewareFunc {
	return middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:     []string{criaapp.Origin},
		AllowCredentials: false,
		ExposeHeaders:    []string{echo.HeaderRetryAfter},
		MaxAge:           config.CorsMaxAge.GetInt(),
		Skipper: func(c *echo.Context) bool {
			if c.Request().Header.Get(echo.HeaderOrigin) != criaapp.Origin || !criaAppOriginLetIn() {
				return true
			}
			// As upstream's: CalDAV answers OPTIONS its own way, and feed
			// readers are no browsers.
			p := c.Path()
			return strings.HasPrefix(p, "/dav") || strings.HasPrefix(p, "/feeds")
		},
	})
}

// criaAppOriginLetIn says whether it is Cria that lets the app's origin in.
// Read at each request: the settings can change under a running server in
// tests.
func criaAppOriginLetIn() bool {
	if !config.CorsEnable.GetBool() || criaapp.Disabled() {
		return false
	}
	// Named in cors.origins, it is the server's own choice, credentials and all.
	_, named, err := matchCORSOrigin(criaapp.Origin, config.CorsOrigins.GetStringSlice())
	return err == nil && !named
}
