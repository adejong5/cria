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

package app

import (
	"testing"

	"code.vikunja.io/api/pkg/config"

	"github.com/stretchr/testify/assert"
)

func TestLongSession(t *testing.T) {
	t.Cleanup(func() { config.Key("cria.app.disabled").Set(false) })

	assert.True(t, LongSession(ClientID, RedirectURI))
	// Another client, or the app's name with the code sent elsewhere.
	assert.False(t, LongSession("vikunja", RedirectURI))
	assert.False(t, LongSession(ClientID, "vikunja-other://signed-in"))
	assert.False(t, LongSession(ClientID, "http://127.0.0.1:8080/signed-in"))
	assert.False(t, LongSession("", ""))

	// A server set to do nothing for the app.
	config.Key("cria.app.disabled").Set(true)
	assert.False(t, LongSession(ClientID, RedirectURI))
}
