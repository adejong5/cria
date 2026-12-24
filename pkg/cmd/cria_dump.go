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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"

	"github.com/spf13/cobra"
)

// criaDumpWithoutConfig is dump's --without-config.
var criaDumpWithoutConfig bool

// A dump holds the server's config file and its VIKUNJA_ environment beside
// the database. With Cria's tables in it, that is the key beside what it
// opens: the access to linked Google accounts, and the push keys beside the
// subscriptions. --without-config leaves the settings out, for whoever keeps
// them somewhere else. Upstream's command is wrapped here and not changed.
func init() {
	dumpCmd.Flags().BoolVar(&criaDumpWithoutConfig, "without-config", false, "Leave the config file and the VIKUNJA_ environment variables out of the dump, so that none of the server's secrets and keys are in it. Keep them somewhere else: a restore needs the same ones.")
	run := dumpCmd.Run
	dumpCmd.Run = func(cmd *cobra.Command, args []string) {
		if !criaDumpWithoutConfig {
			run(cmd, args)
			return
		}
		// The name is settled here, as upstream's command settles it, so
		// that the file it writes is known.
		if dumpFilenameFlag == "" {
			dumpFilenameFlag = "vikunja-dump_" + time.Now().Format("2006-01-02_15-03-05")
		}
		if !strings.HasSuffix(dumpFilenameFlag, ".zip") {
			dumpFilenameFlag += ".zip"
		}
		folder := config.ServiceRootpath.GetString()
		if dumpPathFlag != "" {
			folder = dumpPathFlag
		}
		written := filepath.Join(folder, dumpFilenameFlag)
		// A file that is there already is not this dump: upstream's command
		// doesn't write over one, and neither is it taken apart here.
		if _, err := os.Stat(written); err == nil {
			log.Criticalf("%s is there already", written)
			return
		}
		run(cmd, args)
		if _, err := os.Stat(written); err != nil {
			// Nothing was written: upstream's command has said why.
			return
		}
		if err := criaDumpDropConfig(written); err != nil {
			// A dump with the settings in it is not what was asked for.
			_ = os.Remove(written)
			log.Criticalf("Could not take the config out of the dump, which is removed: %s", err)
			return
		}
		log.Info("The config file and the environment are left out of the dump.")
	}
}

// criaDumpIsConfig says whether a dump's entry is the server's settings: its
// config file or its environment, as a restore tells them.
func criaDumpIsConfig(name string) bool {
	return name == ".env" || strings.HasPrefix(name, "config")
}

// criaDumpDropConfig rewrites a dump without the server's settings. The
// other entries are copied as they are, without unpacking them. The dump is
// replaced only by a whole new one.
func criaDumpDropConfig(path string) (err error) {
	from, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer from.Close()

	to, err := os.CreateTemp(filepath.Dir(path), ".dump-*.zip")
	if err != nil {
		return err
	}
	defer func() {
		_ = to.Close()
		if err != nil {
			_ = os.Remove(to.Name())
		}
	}()
	// A dump is for its owner alone, as upstream writes it.
	if err := to.Chmod(0o600); err != nil {
		return err
	}
	w := zip.NewWriter(to)
	for _, entry := range from.File {
		if criaDumpIsConfig(entry.Name) {
			continue
		}
		if err := w.Copy(entry); err != nil {
			return fmt.Errorf("%s: %w", entry.Name, err)
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	if err := to.Close(); err != nil {
		return err
	}
	return os.Rename(to.Name(), path)
}
