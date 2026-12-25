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

package oauth2server

import "code.vikunja.io/api/pkg/config"

// What Cria's Android app calls itself when it signs in, and the app's own
// link that it has the code sent to (web-next/src/app/signIn.ts).
const (
	CriaAppClientID    = "cria-app"
	CriaAppRedirectURI = "vikunja-cria://signed-in"
)

// CriaAppDisabled says whether the server is set to do nothing for the
// Android app (cria.app.disabled): its origin is not let in then, and its
// sign-in lasts as any other client's.
func CriaAppDisabled() bool {
	return config.Key("cria.app.disabled").GetBool()
}

// criaLongSession says whether a sign-in lasts as long as one with "stay
// signed in" ticked: service.jwtttllong without being used, where upstream
// gives every client service.jwtttl, three days by default. A phone app
// that is not opened over a long weekend would ask for a sign-in again.
//
// It is the app's by its name and by where the code went: the app's own
// link. Neither is a secret, and there is no registry of clients, so
// another app on the device that takes the same link gets the same. What
// that rules out is a link to anywhere else, a loopback address among
// them, that names itself as the app.
func criaLongSession(clientID, redirectURI string) bool {
	return !CriaAppDisabled() && clientID == CriaAppClientID && redirectURI == CriaAppRedirectURI
}
