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
	"fmt"
	"os"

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
	// Upstream's command logs a dump that fails and ends as if it had
	// worked. Whatever runs a backup has to learn that there is none.
	// Upstream's command has nothing to run afterwards. What it gets one
	// day in its declaration still runs first; one set in an init of
	// upstream's would take the place of this, which a test looks out for.
	after := dumpCmd.PostRun
	dumpCmd.PostRun = func(cmd *cobra.Command, args []string) {
		if after != nil {
			after(cmd, args)
		}
		if criaDumpFailed {
			criaDumpExit(1)
		}
	}
}

// criaDumpFailed is whether the dump of this run failed.
var criaDumpFailed bool

// criaDumpExit ends the command. A test puts its own in its place.
var criaDumpExit = os.Exit

// criaDump makes the dump at path for upstream's dump command, which calls
// it with its own dump.Dump as make, in place of calling that. Upstream logs
// the error it returns; the command then ends with an error (PostRun, above).
func criaDump(makeDump func(string) error, path string) error {
	if !dump.CriaWithSettings {
		// Upstream's dump goes on to say that no config file was found.
		log.Info("This dump leaves out the config file and the environment: keep those somewhere else, or dump with --with-config.")
	}
	if err := makeDump(path); err != nil {
		criaDumpFailed = true
		return fmt.Errorf("no dump was made: %w", err)
	}
	if dump.CriaWithSettings {
		log.Warning("This dump holds the server's settings beside the database: the key to the linked Google accounts and the push keys among them. Whoever has the file can use them. Keep it private.")
	}
	return nil
}
