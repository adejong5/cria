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
package webtests

import (
	"net/http"
	"testing"

	"code.vikunja.io/api/pkg/cria/ai/aitest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCriaAIStatus(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	me := humaTokenFor(t, &testuser1)

	t.Run("needs a login", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	})
	t.Run("off while the server has no model set up", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"enabled":false,"ready":false,"model":""`)
	})
	t.Run("ready once the model server has the model", func(t *testing.T) {
		aitest.Start(t)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/ai", "", me, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"enabled":true,"ready":true,"model":"`+aitest.Model+`"`)
	})
}
