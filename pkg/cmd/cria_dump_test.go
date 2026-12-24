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
	"errors"
	"os"
	"path/filepath"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/modules/dump"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The command learns of a dump that failed, with the settings or without,
// and of one that worked.
func TestCriaDumpFails(t *testing.T) {
	config.InitDefaultConfig()
	log.InitLogger()
	t.Cleanup(func() { criaDumpFailed, dump.CriaWithSettings = false, false })
	path := filepath.Join(t.TempDir(), "dump.zip")

	for _, with := range []bool{false, true} {
		criaDumpFailed, dump.CriaWithSettings = false, with
		require.NoError(t, criaDump(func(string) error { return nil }, path))
		assert.False(t, criaDumpFailed)

		err := criaDump(func(string) error { return errors.New("the database could not be read") }, path)
		require.ErrorContains(t, err, "the database could not be read")
		assert.True(t, criaDumpFailed)
	}
}

// What the dump command runs afterwards ends it with an error when the dump
// failed, and only then. An upstream that sets its own would fail here.
func TestCriaDumpCommandEndsInError(t *testing.T) {
	var status []int
	criaDumpExit = func(code int) { status = append(status, code) }
	t.Cleanup(func() { criaDumpExit, criaDumpFailed = os.Exit, false })
	require.NotNil(t, dumpCmd.PostRun)

	criaDumpFailed = false
	dumpCmd.PostRun(dumpCmd, nil)
	assert.Empty(t, status)

	criaDumpFailed = true
	dumpCmd.PostRun(dumpCmd, nil)
	assert.Equal(t, []int{1}, status)
}
