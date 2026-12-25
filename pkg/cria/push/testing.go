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

import "testing"

// UseFirebaseAt sends the Android app's pushes to the server at base, in
// Firebase's place, for the rest of the test. Here and not in a _test file
// so that the tests of the routes can use it too, as upstream's packages
// offer their test setup (user.InitTests).
func UseFirebaseAt(t *testing.T, base string) {
	t.Helper()
	old := fcmSendURL
	fcmSendURL = base + "/v1/projects/%s/messages:send"
	t.Cleanup(func() { fcmSendURL = old })
}
