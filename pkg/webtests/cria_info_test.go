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
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCriaInfo(t *testing.T) {
	e, err := criaSetupTestEnv()
	require.NoError(t, err)

	t.Run("needs authentication", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/cria/info", "", "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	})

	t.Run("reports the versions", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/cria/info", "", humaTokenFor(t, &testuser1), "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var body struct {
			Version        string `json:"version"`
			VikunjaVersion string `json:"vikunja_version"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "dev", body.Version) // tests build without a release version
		assert.NotEmpty(t, body.VikunjaVersion)
	})
}
