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

	"code.vikunja.io/api/pkg/log"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// criaDumpWithConfig is dump's --with-config.
var criaDumpWithConfig bool

// criaDumpFolder is what the folder of a whole dump is called, before the
// part of its name that is its own.
const criaDumpFolder = "cria-dump-"

// criaDumpLeftAfter is how old the folder of a whole dump is before it is
// taken for one that a killed run left, and removed: longer than a dump takes.
const criaDumpLeftAfter = 24 * time.Hour

// Upstream's dump holds the server's config file and its VIKUNJA_
// environment beside the database. With Cria's tables in it, that would be
// the key beside what it opens: the access to linked Google accounts, and
// the push keys beside the subscriptions. So a dump leaves the settings out,
// and holds them only when it is asked to, with --with-config.
func init() {
	dumpCmd.Flags().BoolVar(&criaDumpWithConfig, "with-config", false, "Put the config file and the VIKUNJA_ environment variables in the dump too. They hold the server's secrets and keys: whoever has such a dump can use the linked Google accounts and send push notifications. Without this, keep the settings somewhere else: a restore needs the same ones.")
	// Upstream's says that a dump includes the config.
	dumpCmd.Short = "Dump all vikunja data into a zip file: the database and the files, and with --with-config the config too."
	// Upstream's command logs a dump that fails and ends as if it had
	// worked. Whatever runs a backup has to learn that there is none.
	// Upstream's command has nothing to run afterwards; what it gets one
	// day still runs first.
	after := dumpCmd.PostRun
	dumpCmd.PostRun = func(cmd *cobra.Command, args []string) {
		if after != nil {
			after(cmd, args)
		}
		if criaDumpFailed {
			os.Exit(1)
		}
	}
}

// criaDumpFailed is whether the dump of this run failed.
var criaDumpFailed bool

// criaDump makes the dump at path for upstream's dump command, which calls
// it with its own dump.Dump as whole, in place of calling that: without the
// server's settings, or with them. Upstream logs the error it returns; the
// command then ends with an error (PostRun, above).
func criaDump(whole func(string) error, path string) error {
	// What a run that was killed left, whichever kind of dump this one is.
	criaDumpSweep()
	if criaDumpWithConfig {
		if err := whole(path); err != nil {
			criaDumpFailed = true
			return fmt.Errorf("no dump was made: %w", err)
		}
		log.Warning("This dump holds the server's settings beside the database: the key to the linked Google accounts and the push keys among them. Whoever has the file can use them. Keep it private.")
		return nil
	}
	// Upstream's dump says where it saved a file: that one is the whole
	// dump, and is gone again when this is done.
	log.Infof("The whole dump is written to a temporary folder first, and removed again. The dump that stays will be at %s.", path)
	if err := criaDumpWithoutSettings(path, viper.ConfigFileUsed(), whole); err != nil {
		criaDumpFailed = true
		return fmt.Errorf("no dump was made: %w", err)
	}
	log.Infof("The dump is at %s, without the config file and the environment: keep those somewhere else, or dump with --with-config. The whole dump is removed.", path)
	return nil
}

// criaDumpWithoutSettings makes a dump at path that has none of the server's
// settings in it. The whole dump is first written by dump, into a folder of
// its own that only this user can read, in the system's folder for temporary
// files and not beside the wanted one: that one is often a folder that is
// kept. The folder is removed when this is done or fails, and when the
// command is stopped on the way. A process that is killed outright removes
// nothing: what such a run left is removed by a later one. What stays is
// the dump without the settings, or nothing. A file that is at path already
// is not written over. configFile is the config file the server uses, if
// any, and makeDump writes a whole dump.
func criaDumpWithoutSettings(path, configFile string, makeDump func(string) error) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s is there already", path)
	}
	// A config file called VERSION would be in the dump under the name of
	// the version, and couldn't be told from it.
	if configFile != "" && criaDumpKeeps(filepath.Base(configFile)) {
		return fmt.Errorf("the config file is called %s, which a dump without the config can't leave out", filepath.Base(configFile))
	}
	private, err := os.MkdirTemp("", criaDumpFolder)
	if err != nil {
		return fmt.Errorf("making a folder for the whole dump: %w", err)
	}
	// ours is whether the file at path is this run's, and not yet whole.
	// made is whether the dump is: stopped after that, there is a dump.
	var ours, made atomic.Bool
	// The watching ends last, after the folder is removed: a stop in
	// between would end the command with the whole dump still there.
	defer criaDumpWhenStopped(func() (failed bool) {
		_ = os.RemoveAll(private)
		// A file someone else put there since, or the finished dump, is
		// left alone.
		if ours.Load() {
			_ = os.Remove(path)
		}
		return !made.Load()
	})()
	defer os.RemoveAll(private)

	whole := filepath.Join(private, "dump.zip")
	if err := makeDump(whole); err != nil {
		return fmt.Errorf("writing the whole dump: %w", err)
	}
	return criaDumpDropSettings(whole, path, configFile, &ours, &made)
}

// criaDumpSweep removes what a run that was killed left behind: a whole
// dump, with the settings. Only one that is older than any run takes: a
// younger one may be the folder of a dump that is being made right now.
func criaDumpSweep() {
	left, err := filepath.Glob(filepath.Join(os.TempDir(), criaDumpFolder+"*"))
	if err != nil {
		return
	}
	for _, folder := range left {
		if info, err := os.Stat(folder); err == nil && time.Since(info.ModTime()) > criaDumpLeftAfter {
			_ = os.RemoveAll(folder)
		}
	}
}

// criaDumpWhenStopped has remove run and the command end, with an error if
// remove says that no dump was made, when the command is stopped: by a key,
// by whatever ends the process, or by a terminal that closes. Stopped on the
// way, a whole dump would stay, with every secret in it. What it returns
// ends the watching.
func criaDumpWhenStopped(remove func() (failed bool)) (done func()) {
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	over := make(chan struct{})
	go func() {
		select {
		case <-stopped:
			if remove() {
				os.Exit(1)
			}
			os.Exit(0)
		case <-over:
		}
	}()
	return func() {
		signal.Stop(stopped)
		close(over)
	}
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
// ours is set while the file at to is this call's and not yet whole, and
// made once it is whole, before ours is cleared: there is no moment at which
// a finished dump counts as none.
//
// What is left out is the config file, configFile, and the environment. An
// entry that is neither kept nor one of those is one upstream's dump has
// got since: no dump is made, because leaving it out without a word would
// only show when a restore lacks it.
func criaDumpDropSettings(from, to, configFile string, ours, made *atomic.Bool) (err error) {
	whole, err := zip.OpenReader(from)
	if err != nil {
		return fmt.Errorf("reading the whole dump: %w", err)
	}
	defer whole.Close()

	for _, entry := range whole.File {
		if !criaDumpKeeps(entry.Name) && entry.Name != ".env" && (configFile == "" || entry.Name != filepath.Base(configFile)) {
			return fmt.Errorf("the dump has %s in it, and this version doesn't know whether that is one of the server's settings: dump with --with-config", entry.Name)
		}
	}

	// For its owner alone, as upstream writes a dump, and never over a file.
	// The file is this call's only once it is made: counted as such before,
	// a stop in between would remove a file that someone else put there.
	// Stopped right after it is made, an empty file stays, which the next
	// dump to that name refuses to write over.
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("making the dump without the settings: %w", err)
	}
	ours.Store(true)
	defer func() {
		_ = out.Close()
		if err != nil {
			_ = os.Remove(to)
		} else {
			made.Store(true)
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
