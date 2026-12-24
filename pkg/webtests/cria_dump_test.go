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
	"archive/zip"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/license"
	"code.vikunja.io/api/pkg/modules/dump"
	"code.vikunja.io/api/pkg/modules/migration"

	"github.com/spf13/viper"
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

// criaSyncMigrationOnlyTables makes the tables the test setup leaves out,
// those only a migration makes, which a dump reads too (as upstream's
// setupTestingEnv does for its own tests).
func criaSyncMigrationOnlyTables(t *testing.T) {
	t.Helper()
	engine, err := db.CreateTestEngine()
	require.NoError(t, err)
	require.NoError(t, engine.Sync2(append(append([]any{new(xormigrate.Migration)}, license.GetTables()...), migration.GetTables()...)...))
}

// What a dump holds of a table of Cria's brings its rows back as they were.
func TestCriaDumpBringsBackASchedule(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	const path = "/api/v2/tasks/28/schedule"

	code, saved := criaSchedule(t, e, http.MethodPut, path, `{"has_time":true,"rrule":"RRULE:FREQ=WEEKLY;BYDAY=MO,TH","timezone":"America/New_York"}`, owner)
	require.Equal(t, http.StatusOK, code)

	criaSyncMigrationOnlyTables(t)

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

// A dump has the server's settings in it only when it is asked to: without
// them it holds the version, the database and the files, and nothing else.
func TestCriaDumpSettingsOnlyWhenAsked(t *testing.T) {
	_, err := setupTestEnv()
	require.NoError(t, err)
	criaSyncMigrationOnlyTables(t)

	// The file that the file fixtures name.
	files.InitTestFileFixtures(t)

	// The config file the server uses, under a name of its own, and a
	// setting from the environment.
	configFile := filepath.Join(t.TempDir(), "cria.yml")
	require.NoError(t, os.WriteFile(configFile, []byte("cria:\n  google:\n    encryptionkey: a-key\n"), 0o600))
	// Viper can't be told that there is no config file again, so all of
	// what it holds is put back as it was.
	before := *viper.GetViper()
	viper.SetConfigFile(configFile)
	t.Setenv("VIKUNJA_CRIA_GOOGLE_ENCRYPTIONKEY", "a-key")
	t.Cleanup(func() {
		*viper.GetViper() = before
		dump.CriaWithSettings = false
	})

	entries := func(with bool) (settings []string, others int) {
		dump.CriaWithSettings = with
		path := filepath.Join(t.TempDir(), "dump.zip")
		require.NoError(t, dump.Dump(path))
		made, err := zip.OpenReader(path)
		require.NoError(t, err)
		defer made.Close()
		for _, entry := range made.File {
			if entry.Name == "VERSION" || strings.HasPrefix(entry.Name, "database/") || strings.HasPrefix(entry.Name, "files/") {
				others++
				continue
			}
			settings = append(settings, entry.Name)
		}
		return settings, others
	}

	settings, without := entries(false)
	assert.Empty(t, settings)
	settings, with := entries(true)
	assert.ElementsMatch(t, []string{"cria.yml", ".env"}, settings)
	assert.Equal(t, with, without, "everything else is in a dump either way")
	assert.Positive(t, without)
}

// The test above leaves the config file as it found it: here, none.
func TestCriaDumpLeavesNoConfigFile(t *testing.T) {
	before := viper.ConfigFileUsed()
	t.Run("a dump with a config file", TestCriaDumpSettingsOnlyWhenAsked)
	assert.Equal(t, before, viper.ConfigFileUsed())
}
