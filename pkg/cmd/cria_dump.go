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
	"fmt"

	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/modules/dump"

	"github.com/spf13/cobra"
)

// A dump leaves the server's settings out unless it is asked for them
// (dump.CriaWithSettings says why).
func init() {
	dumpCmd.Flags().BoolVar(&dump.CriaWithSettings, "with-config", false, "Put the config file and the VIKUNJA_ environment variables in the dump too. They hold the server's secrets and keys: whoever has such a dump can use the linked Google accounts and send push notifications. Without this, keep the settings somewhere else: a restore needs the same ones.")
	// Upstream's says that a dump includes the config.
	dumpCmd.Short = "Dump all vikunja data into a zip file: the database and the files, and with --with-config the config too."
	// Upstream's command exits 0 when the dump fails: end in an error, which
	// Execute turns into status 1, so that a backup job sees the failure.
	// Cobra runs a PostRunE in place of a PostRun, so upstream's runs from
	// here, whenever it is set.
	dumpCmd.PostRunE = func(cmd *cobra.Command, args []string) error {
		if dumpCmd.PostRun != nil {
			dumpCmd.PostRun(cmd, args)
		}
		if criaDumpFailed {
			return errCriaDumpFailed
		}
		return nil
	}
	// The error is logged already, and it is no mistake in how the command
	// was called: cobra would print it again, and the usage after it.
	dumpCmd.SilenceErrors = true
	dumpCmd.SilenceUsage = true
}

// criaDumpFailed is whether the dump of this run failed.
var criaDumpFailed bool

// errCriaDumpFailed is what the dump command ends in after a failed dump.
var errCriaDumpFailed = errors.New("the dump failed")

// criaDump makes the dump at path with makeDump. Upstream's Run calls it,
// passing dump.Dump, and logs the error it returns; the command then ends
// in an error (PostRunE, above).
func criaDump(makeDump func(string) error, path string) error {
	if !dump.CriaWithSettings {
		// Upstream's dump goes on to say that no config file was found.
		log.Info("This dump leaves out the config file and the environment: keep those somewhere else, or dump with --with-config.")
	}
	if err := makeDump(path); err != nil {
		criaDumpFailed = true
		// Upstream's dump makes the file first and leaves it when a later
		// step fails. It isn't removed here: when making it failed, the
		// file at path is someone else's.
		return fmt.Errorf("the dump failed (part of one may be left at %s): %w", path, err)
	}
	if dump.CriaWithSettings {
		log.Warning("This dump holds the server's settings beside the database: the key to the linked Google accounts and the push keys among them. Whoever has the file can use them. Keep it private.")
	}
	return nil
}
