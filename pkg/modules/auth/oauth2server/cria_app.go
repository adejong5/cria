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

// CriaAppClientID is what Cria's Android app calls itself when it signs in
// (web-next/src/app/signIn.ts).
const CriaAppClientID = "cria-app"

// criaLongSession says whether the sign-in of a client lasts as long as one
// with "stay signed in" ticked: service.jwtttllong without being used, where
// upstream gives every client service.jwtttl, three days by default. A phone
// app that is not opened over a long weekend would ask for a sign-in again.
//
// A client says itself what it is called. That gives nothing away: whoever
// signs in with a password can tick the same.
func criaLongSession(clientID string) bool {
	return clientID == CriaAppClientID
}
