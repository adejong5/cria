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
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/modules/dump"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// criaDumpWithoutConfig is dump's --without-config.
var criaDumpWithoutConfig bool

// criaDumpFolder is what the folder of a whole dump is called, before the
// part of its name that is its own.
const criaDumpFolder = "cria-dump-"

// criaDumpLeftAfter is how old the folder of a whole dump is before it is
// taken for one that a killed run left, and removed: longer than a dump takes.
const criaDumpLeftAfter = 24 * time.Hour

// A dump holds the server's config file and its VIKUNJA_ environment beside
// the database. With Cria's tables in it, that is the key beside what it
// opens: the access to linked Google accounts, and the push keys beside the
// subscriptions. --without-config leaves the settings out, for whoever keeps
// them somewhere else.
//
// Upstream's command is not changed. Its Run is replaced here by one that
// makes the dump with upstream's own dump.Dump, with or without the flag:
// upstream's only logs a dump that fails and ends as if it had worked, and
// whatever runs a backup has to learn that there is none.
func init() {
	dumpCmd.Flags().BoolVar(&criaDumpWithoutConfig, "without-config", false, "Leave the config file and the VIKUNJA_ environment variables out of the dump, so that none of the server's secrets and keys are in it. Keep them somewhere else: a restore needs the same ones.")
	dumpCmd.Run = func(_ *cobra.Command, _ []string) {
		name := dumpFilenameFlag
		if name == "" {
			// Hours, minutes and seconds. Upstream's own name has the hour
			// twice and no minutes; that slip is not copied.
			name = "vikunja-dump_" + time.Now().Format("2006-01-02_15-04-05")
		}
		if !strings.HasSuffix(name, ".zip") {
			name += ".zip"
		}
		folder := config.ServiceRootpath.GetString()
		if dumpPathFlag != "" {
			folder = dumpPathFlag
		}
		path := filepath.Join(folder, name)

		if !criaDumpWithoutConfig {
			if err := dump.Dump(path); err != nil {
				log.Criticalf("No dump was made: %s", err)
				os.Exit(1)
			}
			log.Warning("This dump holds the server's settings beside the database: the key to the linked Google accounts and the push keys among them. Whoever has the file can use them. Keep it private, or make it with --without-config.")
			return
		}
		// Upstream's dump says where it saved a file: that one is the whole
		// dump, and is gone again when this is done.
		log.Infof("The whole dump is written to a temporary folder first, and removed again. The dump that stays will be at %s.", path)
		if err := criaDumpWithoutSettings(path, viper.ConfigFileUsed(), dump.Dump); err != nil {
			log.Criticalf("No dump was made: %s", err)
			os.Exit(1)
		}
		log.Infof("The dump without the config file and the environment is at %s. The whole dump is removed.", path)
	}
}

// criaDumpWithoutSettings makes a dump at path that has none of the server's
// settings in it. The whole dump is first written by dump, into a folder of
// its own that only this user can read, in the system's folder for temporary
// files and not beside the wanted one: that one is often a folder that is
// kept. The folder is removed when this is done or fails, and when the
// command is stopped on the way. A process that is killed outright removes
// nothing: what such a run left is removed by the next one. What stays is
// the dump without the settings, or nothing. A file that is at path already is not written over. configFile is
// the config file the server uses, if any, and makeDump writes a whole dump.
func criaDumpWithoutSettings(path, configFile string, makeDump func(string) error) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s is there already", path)
	}
	// A config file called VERSION would be in the dump under the name of
	// the version, and couldn't be told from it.
	if configFile != "" && criaDumpKeeps(filepath.Base(configFile)) {
		return fmt.Errorf("the config file is called %s, which a dump without the config can't leave out", filepath.Base(configFile))
	}
	// What a run that was killed left behind: a whole dump, with the settings.
	// Only one that is older than any run takes: a younger one may be the
	// folder of a dump that is being made right now.
	if left, err := filepath.Glob(filepath.Join(os.TempDir(), criaDumpFolder+"*")); err == nil {
		for _, folder := range left {
			if info, err := os.Stat(folder); err == nil && time.Since(info.ModTime()) > criaDumpLeftAfter {
				_ = os.RemoveAll(folder)
			}
		}
	}
	private, err := os.MkdirTemp("", criaDumpFolder)
	if err != nil {
		return fmt.Errorf("making a folder for the whole dump: %w", err)
	}
	defer os.RemoveAll(private)
	// Stopped on the way, the whole dump would stay, with every secret in it:
	// by a key, by whatever ends the process, or by a terminal that closes.
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	defer func() {
		signal.Stop(stopped)
		close(done)
	}()
	// ours is whether the file at path is this run's, and not yet whole:
	// only then is it removed with the rest. A file someone else put there
	// since, or the finished dump, is left alone.
	var ours atomic.Bool
	go func() {
		select {
		case <-stopped:
			_ = os.RemoveAll(private)
			if ours.Load() {
				_ = os.Remove(path)
			}
			os.Exit(1)
		case <-done:
		}
	}()

	whole := filepath.Join(private, "dump.zip")
	if err := makeDump(whole); err != nil {
		return fmt.Errorf("writing the whole dump: %w", err)
	}
	return criaDumpDropSettings(whole, path, &ours)
}

// criaDumpKeeps says whether a dump's entry stays in a dump without the
// server's settings: the version, the database and the files do. Anything
// else doesn't, by whatever name: the config file is in a dump under its own
// name, which can be any, and the environment is in it as .env.
func criaDumpKeeps(name string) bool {
	return name == "VERSION" || strings.HasPrefix(name, "database/") || strings.HasPrefix(name, "files/")
}

// criaDumpDropSettings writes the dump at from to a new file at to, without
// the server's settings. The entries that stay are copied as they are,
// without unpacking them. Nothing is left at to unless all of it was written.
// ours is set while the file at to is this call's and not yet whole.
func criaDumpDropSettings(from, to string, ours *atomic.Bool) (err error) {
	whole, err := zip.OpenReader(from)
	if err != nil {
		return fmt.Errorf("reading the whole dump: %w", err)
	}
	defer whole.Close()

	// For its owner alone, as upstream writes a dump, and never over a file.
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("making the dump without the settings: %w", err)
	}
	ours.Store(true)
	defer func() {
		_ = out.Close()
		if err != nil {
			_ = os.Remove(to)
		}
		ours.Store(false)
	}()
	w := zip.NewWriter(out)
	for _, entry := range whole.File {
		if !criaDumpKeeps(entry.Name) {
			continue
		}
		if err := w.Copy(entry); err != nil {
			return fmt.Errorf("%s: %w", entry.Name, err)
		}
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("finishing the dump without the settings: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("finishing the dump without the settings: %w", err)
	}
	return nil
}
