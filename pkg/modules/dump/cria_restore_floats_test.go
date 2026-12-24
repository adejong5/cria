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

package dump

import (
	"archive/zip"
	"encoding/base64"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PostgreSQL dumps a double precision column as base64 text. A task's
// percent_done is one: restored as it is, PostgreSQL refuses the text, after
// the database has been emptied.
func TestCriaRestoreTaskPercentDone(t *testing.T) {
	config.InitDefaultConfig()
	log.InitLogger()
	engine, err := db.CreateTestEngine()
	require.NoError(t, err)
	require.NoError(t, engine.Sync2(&models.Task{}))

	for name, written := range map[string]string{
		"as PostgreSQL dumps it": `"` + base64.StdEncoding.EncodeToString([]byte("0.5")) + `"`,
		"as a number":            `0.5`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := engine.Exec(`DELETE FROM tasks`)
			require.NoError(t, err)

			row := `[{"id":1,"title":"Milk","description":"","done":false,"project_id":1,"created_by_id":1,` +
				`"index":1,"priority":0,"percent_done":` + written + `,` +
				`"created":"2026-12-01T10:00:00Z","updated":"2026-12-01T10:00:00Z"}]`
			require.NoError(t, restoreTableData(map[string]*zip.File{
				"tasks": zipEntry(t, "database/tasks.json", row),
			}))

			var done float64
			has, err := engine.SQL(`SELECT percent_done FROM tasks WHERE id = 1`).Get(&done)
			require.NoError(t, err)
			require.True(t, has)
			assert.InDelta(t, 0.5, done, 0.0001)
		})
	}
}
