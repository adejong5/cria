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
	"encoding/json"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/findtime"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A restore reads a table's json columns from its registered bean. A table
// of Cria's is registered (db.AddCriaTable), so its json columns come back:
// as text, the way SQLite and MySQL dump them, and base64, the way
// PostgreSQL does.
func TestCriaRestoreJSONColumns(t *testing.T) {
	config.InitDefaultConfig()
	log.InitLogger()
	engine, err := db.CreateTestEngine()
	require.NoError(t, err)
	require.NoError(t, engine.Sync2(&findtime.Hours{}))

	days, shared := `[1,2,3]`, `[{"name":"robin","since":"2026-12-01T10:00:00Z"}]`
	for name, as := range map[string]func(string) string{
		"as text":   func(json string) string { return jsonString(t, json) },
		"as base64": func(json string) string { return `"` + base64.StdEncoding.EncodeToString([]byte(json)) + `"` },
	} {
		t.Run(name, func(t *testing.T) {
			_, err := engine.Exec(`DELETE FROM cria_hours`)
			require.NoError(t, err)

			row := `[{"user_id":1,"sleep_from":1380,"sleep_to":400,"work_from":540,"work_to":1020,` +
				`"work_days":` + as(days) + `,"timezone":"America/New_York","shared_with":` + as(shared) + `,` +
				`"shared_version":2,"created":"2026-12-01T10:00:00Z","updated":"2026-12-02T10:00:00Z"}]`
			require.NoError(t, restoreTableData(map[string]*zip.File{
				"cria_hours": zipEntry(t, "database/cria_hours.json", row),
			}))

			hours := &findtime.Hours{UserID: 1}
			has, err := engine.Get(hours)
			require.NoError(t, err)
			require.True(t, has)
			assert.Equal(t, []int{1, 2, 3}, hours.WorkDays)
			require.Len(t, hours.Shared, 1)
			assert.Equal(t, "robin", hours.Shared[0].Name)
			assert.Equal(t, 1380, hours.SleepFrom)
			assert.Equal(t, int64(2), hours.Version)
		})
	}
}

// jsonString is a JSON document as a JSON string.
func jsonString(t *testing.T, document string) string {
	t.Helper()
	quoted, err := json.Marshal(document)
	require.NoError(t, err)
	return string(quoted)
}
