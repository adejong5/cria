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
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/license"
	"code.vikunja.io/api/pkg/modules/migration"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"src.techknowlogick.com/xormigrate"
)

// A dump holds the tables that are registered and no others. Every table
// of Cria's has to be among them, or a restore brings tasks back without
// what Cria keeps of them.
func TestCriaTablesAreDumped(t *testing.T) {
	_, err := setupTestEnv()
	require.NoError(t, err)
	engine, err := db.CreateTestEngine()
	require.NoError(t, err)
	tables, err := engine.DBMetas()
	require.NoError(t, err)

	registered := map[string]bool{}
	for _, name := range db.RegisteredTableNames() {
		registered[name] = true
	}
	found := 0
	for _, table := range tables {
		// cria_harness is the test harness's own table (criatest): where tests
		// share a database it is there too, and no server ever has it.
		if !strings.HasPrefix(table.Name, "cria_") || table.Name == "cria_harness" {
			continue
		}
		found++
		assert.True(t, registered[table.Name], "%s is not registered with db.AddCriaTable: a dump would leave it out", table.Name)
	}
	assert.GreaterOrEqual(t, found, 10, "the test database has Cria's tables")
}

// What a dump holds of a table of Cria's brings its rows back as they were.
func TestCriaDumpBringsBackASchedule(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	const path = "/api/v2/tasks/28/schedule"

	code, saved := criaSchedule(t, e, http.MethodPut, path, `{"has_time":true,"rrule":"RRULE:FREQ=WEEKLY;BYDAY=MO,TH","timezone":"America/New_York"}`, owner)
	require.Equal(t, http.StatusOK, code)

	// The test setup leaves out the tables only a migration makes, which a
	// dump reads too (as in setupTestingEnv).
	engine, err := db.CreateTestEngine()
	require.NoError(t, err)
	require.NoError(t, engine.Sync2(append(append([]any{new(xormigrate.Migration)}, license.GetTables()...), migration.GetTables()...)...))

	dumped, err := db.Dump()
	require.NoError(t, err)
	require.Contains(t, dumped, "cria_task_schedules")
	var rows []map[string]interface{}
	require.NoError(t, json.Unmarshal(dumped["cria_task_schedules"], &rows))
	require.Len(t, rows, 1)

	// The schedule is gone, as in a database that is being restored into.
	code, _ = criaSchedule(t, e, http.MethodDelete, path, "", owner)
	require.Equal(t, http.StatusNoContent, code)
	code, gone := criaSchedule(t, e, http.MethodGet, path, "", owner)
	require.Equal(t, http.StatusOK, code)
	require.Empty(t, gone.Rule)

	require.NoError(t, db.RestoreAndTruncate("cria_task_schedules", rows))
	code, back := criaSchedule(t, e, http.MethodGet, path, "", owner)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, saved, back)
}
