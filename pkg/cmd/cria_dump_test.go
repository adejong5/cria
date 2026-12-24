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

package cmd

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// criaTestDump writes what stands for a whole dump: entries by name.
func criaTestDump(t *testing.T, entries map[string]string) func(string) error {
	t.Helper()
	return func(path string) error {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		require.NoError(t, err)
		w := zip.NewWriter(file)
		for name, content := range entries {
			entry, err := w.Create(name)
			require.NoError(t, err)
			_, err = entry.Write([]byte(content))
			require.NoError(t, err)
		}
		require.NoError(t, w.Close())
		return file.Close()
	}
}

func criaTestEntries(t *testing.T, path string) map[string]string {
	t.Helper()
	left, err := zip.OpenReader(path)
	require.NoError(t, err)
	defer left.Close()
	got := map[string]string{}
	for _, entry := range left.File {
		r, err := entry.Open()
		require.NoError(t, err)
		content, err := io.ReadAll(r)
		require.NoError(t, err)
		require.NoError(t, r.Close())
		got[entry.Name] = string(content)
	}
	return got
}

// criaTestTemporary gives a test a temporary folder of its own, which the
// whole dump goes to, and checks when the test is over that nothing is left
// in it.
func criaTestTemporary(t *testing.T) {
	t.Helper()
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	t.Cleanup(func() {
		left, err := os.ReadDir(temporary)
		require.NoError(t, err)
		assert.Empty(t, left, "the whole dump is removed")
	})
}

// A dump without the config has neither the config file, by whatever name
// it goes, nor the environment in it, and everything else as it was.
func TestCriaDumpWithoutSettings(t *testing.T) {
	kept := map[string]string{
		"VERSION":                            "0.4.0",
		"database/cria_google_accounts.json": `[{"user_id":1}]`,
		"database/tasks.json":                `[{"id":1}]`,
		"files/1":                            "a picture",
	}
	for _, config := range []string{"config.yml", "cria.yml", "settings.toml"} {
		t.Run("a config file called "+config, func(t *testing.T) {
			whole := map[string]string{
				config: "cria:\n  google:\n    encryptionkey: a-key\n",
				".env": "VIKUNJA_CRIA_GOOGLE_ENCRYPTIONKEY=a-key\n",
			}
			for name, content := range kept {
				whole[name] = content
			}
			folder := t.TempDir()
			path := filepath.Join(folder, "dump.zip")

			criaTestTemporary(t)

			require.NoError(t, criaDumpWithoutSettings(path, "/etc/"+config, criaTestDump(t, whole)))
			assert.Equal(t, kept, criaTestEntries(t, path))

			info, err := os.Stat(path)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "a dump is for its owner alone")
			all, err := os.ReadDir(folder)
			require.NoError(t, err)
			assert.Len(t, all, 1, "the whole dump was never beside it")
		})
	}

	t.Run("a dump that fails leaves nothing", func(t *testing.T) {
		criaTestTemporary(t)
		folder := t.TempDir()
		err := criaDumpWithoutSettings(filepath.Join(folder, "dump.zip"), "", func(path string) error {
			// Part of a dump, as upstream leaves it when it fails on the way.
			require.NoError(t, os.WriteFile(path, []byte("PK part of a zip"), 0o600))
			return errors.New("the database could not be read")
		})
		require.ErrorContains(t, err, "the database could not be read")
		all, err := os.ReadDir(folder)
		require.NoError(t, err)
		assert.Empty(t, all)
	})

	t.Run("what is no dump leaves nothing", func(t *testing.T) {
		criaTestTemporary(t)
		folder := t.TempDir()
		err := criaDumpWithoutSettings(filepath.Join(folder, "dump.zip"), "", func(path string) error {
			return os.WriteFile(path, []byte("not a zip"), 0o600)
		})
		require.Error(t, err)
		all, err := os.ReadDir(folder)
		require.NoError(t, err)
		assert.Empty(t, all)
	})

	t.Run("a config file that goes by a name that stays is refused before anything is dumped", func(t *testing.T) {
		criaTestTemporary(t)
		folder := t.TempDir()
		err := criaDumpWithoutSettings(filepath.Join(folder, "dump.zip"), "/etc/VERSION", func(string) error {
			t.Fatal("no dump is made")
			return nil
		})
		require.ErrorContains(t, err, "VERSION")
		all, err := os.ReadDir(folder)
		require.NoError(t, err)
		assert.Empty(t, all)
	})

	t.Run("an entry that is new to Cria is not left out without a word", func(t *testing.T) {
		criaTestTemporary(t)
		folder := t.TempDir()
		whole := map[string]string{"VERSION": "0.4.0", "config.yml": "a: b\n", ".env": "", "plugins/one.json": "{}"}
		err := criaDumpWithoutSettings(filepath.Join(folder, "dump.zip"), "/etc/config.yml", criaTestDump(t, whole))
		require.ErrorContains(t, err, "plugins/one.json")
		all, err := os.ReadDir(folder)
		require.NoError(t, err)
		assert.Empty(t, all)
	})

	t.Run("a file that is there already is not written over", func(t *testing.T) {
		criaTestTemporary(t)
		path := filepath.Join(t.TempDir(), "dump.zip")
		require.NoError(t, os.WriteFile(path, []byte("an older dump"), 0o600))
		err := criaDumpWithoutSettings(path, "", func(string) error {
			t.Fatal("no dump is made")
			return nil
		})
		require.ErrorContains(t, err, "is there already")
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "an older dump", string(content))
	})
}

// What a killed run left in the temporary folder is removed once it is older
// than any run takes. A younger one may be a dump that is being made.
func TestCriaDumpSweep(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	days := time.Now().Add(-48 * time.Hour)
	left := filepath.Join(temporary, "cria-dump-123")
	require.NoError(t, os.Mkdir(left, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(left, "dump.zip"), []byte("a whole dump"), 0o600))
	require.NoError(t, os.Chtimes(left, days, days))
	going := filepath.Join(temporary, "cria-dump-456")
	require.NoError(t, os.Mkdir(going, 0o700))
	other := filepath.Join(temporary, "something-else")
	require.NoError(t, os.Mkdir(other, 0o700))
	require.NoError(t, os.Chtimes(other, days, days))

	criaDumpSweep()

	assert.NoDirExists(t, left)
	assert.DirExists(t, going)
	assert.DirExists(t, other)
}

// The command learns of a dump that failed, with the settings or without.
func TestCriaDumpFails(t *testing.T) {
	criaTestTemporary(t)
	config.InitDefaultConfig()
	log.InitLogger()
	for _, with := range []bool{false, true} {
		criaDumpFailed, criaDumpWithConfig = false, with
		t.Cleanup(func() { criaDumpFailed, criaDumpWithConfig = false, false })

		err := criaDump(func(string) error { return errors.New("the database could not be read") }, filepath.Join(t.TempDir(), "dump.zip"))
		require.ErrorContains(t, err, "the database could not be read")
		assert.True(t, criaDumpFailed)
	}
}

// A dump has the settings in it only when it is asked to.
func TestCriaDumpSettingsOnlyWhenAsked(t *testing.T) {
	criaTestTemporary(t)
	config.InitDefaultConfig()
	log.InitLogger()
	whole := map[string]string{
		"config.yml":          "service:\n  secret: a-secret\n",
		".env":                "VIKUNJA_CRIA_GOOGLE_ENCRYPTIONKEY=a-key\n",
		"VERSION":             "0.4.0",
		"database/tasks.json": `[{"id":1}]`,
	}
	// The config file the server uses: a dump has it under its own name.
	viper.SetConfigFile("/etc/config.yml")
	t.Cleanup(func() {
		viper.SetConfigFile("")
		criaDumpFailed, criaDumpWithConfig = false, false
	})

	criaDumpWithConfig = false
	path := filepath.Join(t.TempDir(), "dump.zip")
	require.NoError(t, criaDump(criaTestDump(t, whole), path))
	assert.Equal(t, map[string]string{"VERSION": "0.4.0", "database/tasks.json": `[{"id":1}]`}, criaTestEntries(t, path))

	criaDumpWithConfig = true
	path = filepath.Join(t.TempDir(), "dump.zip")
	require.NoError(t, criaDump(criaTestDump(t, whole), path))
	assert.Equal(t, whole, criaTestEntries(t, path))
	assert.False(t, criaDumpFailed)
}
