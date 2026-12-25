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

// Package app is what the server knows of Cria's Android app, and what it
// does for it: the app's pages are not served by a server, so its requests
// come from an origin of its own, and it signs in as a client of the OAuth
// server (web-next/src/app).
package app

import "code.vikunja.io/api/pkg/config"

const (
	// ClientID is what the app calls itself when it signs in.
	ClientID = "cria-app"
	// RedirectURI is the app's own link, where it has the code of a
	// sign-in sent.
	RedirectURI = "vikunja-cria://signed-in"
	// Origin is the origin of the pages inside the app: the app serves
	// them to itself from there (Capacitor's default on Android). It is the
	// origin of every app built that way, not of Cria's alone.
	Origin = "https://localhost"
)

// KeyDisabled is the option that has the server do nothing for the app, see
// docs/cria/config.md.
const KeyDisabled = config.Key("cria.app.disabled")

// Disabled says whether the server is set to do nothing for the app: its
// origin is not let in then, and its sign-in lasts as any other client's.
func Disabled() bool {
	return KeyDisabled.GetBool()
}

// LongSession says whether a sign-in through the OAuth server lasts as long
// as one with "stay signed in" ticked: service.jwtttllong without being
// used, where upstream gives every client service.jwtttl, three days by
// default. A phone app that is not opened over a long weekend would ask for
// a sign-in again.
//
// It is the app's by its name and by where the code went: the app's own
// link. Neither is a secret, and there is no registry of clients, so
// another app on the device that takes the same link gets the same. What
// that rules out is a link to anywhere else, a loopback address among
// them, that names itself as the app.
func LongSession(clientID, redirectURI string) bool {
	return !Disabled() && clientID == ClientID && redirectURI == RedirectURI
}
