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
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A dump without the config has neither the config file nor the environment
// in it, and everything else as it was.
func TestCriaDumpDropConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dump.zip")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	w := zip.NewWriter(file)
	entries := map[string]string{
		"config.yml":                         "cria:\n  google:\n    encryptionkey: a-key\n",
		".env":                               "VIKUNJA_CRIA_GOOGLE_ENCRYPTIONKEY=a-key\n",
		"VERSION":                            "0.4.0",
		"database/cria_google_accounts.json": `[{"user_id":1}]`,
		"database/tasks.json":                `[{"id":1}]`,
		"files/1":                            "a picture",
	}
	for name, content := range entries {
		entry, err := w.Create(name)
		require.NoError(t, err)
		_, err = entry.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	require.NoError(t, file.Close())

	require.NoError(t, criaDumpDropConfig(path))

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
	delete(entries, "config.yml")
	delete(entries, ".env")
	assert.Equal(t, entries, got)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "a dump is for its owner alone")
	others, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".dump-*"))
	require.NoError(t, err)
	assert.Empty(t, others, "nothing is left beside the dump")
}

// What is no dump is left as it was.
func TestCriaDumpDropConfigOfWhatIsNoDump(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dump.zip")
	require.NoError(t, os.WriteFile(path, []byte("not a zip"), 0o600))
	require.Error(t, criaDumpDropConfig(path))
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "not a zip", string(content))
}
