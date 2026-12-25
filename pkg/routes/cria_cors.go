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
	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/modules/auth/oauth2server"
)

// CriaAppOrigin is the origin of the pages inside Cria's Android app: the
// app serves them to itself from there (Capacitor's default on Android).
// Requests from it are cross-origin to every server.
const CriaAppOrigin = "https://localhost"

// criaCORSOrigins is the origins the server lets in: those of cors.origins,
// and the Android app's, so that the app works with a server as it is
// installed. Upstream's own defaults let in http://localhost and
// http://127.0.0.1 on any port for the same reason. Nothing is let in when
// cors.enable is off, and the app's origin is not when cria.app.disabled is
// set: it is the origin of every app built this way, not of Cria's alone.
//
// What an origin is let in for is to read answers. A request from there
// carries no sign-in of its own accord: the refresh cookie is SameSite=Lax,
// and the app signs in with a token it asks for (OAuth 2.0 with PKCE).
func criaCORSOrigins() []string {
	origins := config.CorsOrigins.GetStringSlice()
	if oauth2server.CriaAppDisabled() {
		return origins
	}
	for _, origin := range origins {
		if origin == CriaAppOrigin || origin == "*" {
			return origins
		}
	}
	return append(append(make([]string, 0, len(origins)+1), origins...), CriaAppOrigin)
}
