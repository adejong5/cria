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
	"path/filepath"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/modules/dump"

	"github.com/spf13/cobra"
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

// What the dump command runs afterwards ends it in an error when the dump
// failed, and only then, after what upstream has it run afterwards.
func TestCriaDumpCommandEndsInError(t *testing.T) {
	upstream := dumpCmd.PostRun
	ran := 0
	dumpCmd.PostRun = func(*cobra.Command, []string) { ran++ }
	t.Cleanup(func() { dumpCmd.PostRun, criaDumpFailed = upstream, false })
	require.NotNil(t, dumpCmd.PostRunE)

	criaDumpFailed = false
	require.NoError(t, dumpCmd.PostRunE(dumpCmd, nil))

	criaDumpFailed = true
	require.ErrorIs(t, dumpCmd.PostRunE(dumpCmd, nil), errCriaDumpFailed)
	assert.Equal(t, 2, ran)
}
