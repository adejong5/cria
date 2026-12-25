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
	"testing"

	"code.vikunja.io/api/pkg/config"

	"github.com/stretchr/testify/assert"
)

// The Android app's origin is let in beside what the server is set to let in.
func TestCriaCORSOrigins(t *testing.T) {
	before := config.CorsOrigins.GetStringSlice()
	enabled := config.CorsEnable.GetBool()
	t.Cleanup(func() {
		config.CorsOrigins.Set(before)
		config.CorsEnable.Set(enabled)
	})
	config.CorsEnable.Set(true)

	config.CorsOrigins.Set([]string{"http://127.0.0.1:*", "https://cria.example.com"})
	assert.Equal(t, []string{"http://127.0.0.1:*", "https://cria.example.com", CriaAppOrigin}, criaCORSOrigins())
	assert.True(t, corsOriginAllowed("https://localhost"))
	assert.True(t, corsOriginAllowed("https://cria.example.com"))
	// The app's origin and no other like it.
	assert.False(t, corsOriginAllowed("https://localhost:8443"))
	assert.False(t, corsOriginAllowed("https://localhost.example.com"))
	assert.False(t, corsOriginAllowed("https://example.com"))

	// Named already, it isn't named twice; with every origin let in, there is nothing to add.
	config.CorsOrigins.Set([]string{CriaAppOrigin})
	assert.Equal(t, []string{CriaAppOrigin}, criaCORSOrigins())
	config.CorsOrigins.Set([]string{"*"})
	assert.Equal(t, []string{"*"}, criaCORSOrigins())

	// With none set, the app's is the only one.
	config.CorsOrigins.Set([]string{})
	assert.Equal(t, []string{CriaAppOrigin}, criaCORSOrigins())

	// A server set to do nothing for the app lets in what it is set to, and no more.
	config.CorsOrigins.Set([]string{"https://cria.example.com"})
	config.Key("cria.app.disabled").Set(true)
	t.Cleanup(func() { config.Key("cria.app.disabled").Set(false) })
	assert.Equal(t, []string{"https://cria.example.com"}, criaCORSOrigins())
	assert.False(t, corsOriginAllowed("https://localhost"))
	assert.True(t, corsOriginAllowed("https://cria.example.com"))
	config.Key("cria.app.disabled").Set(false)

	// Turned off, nothing is let in.
	config.CorsEnable.Set(false)
	assert.False(t, corsOriginAllowed("https://localhost"))
}
