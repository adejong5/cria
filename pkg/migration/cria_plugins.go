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

package migration

import (
	"fmt"
	"slices"
	"strings"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

// pluginMigrations holds the migrations added through AddPluginMigrations:
// Cria's, and those of any loaded plugin.
var pluginMigrations []*xormigrate.Migration

// RunPluginMigrations runs every migration added through AddPluginMigrations,
// in ID order, without recording them.
//
// A fresh install needs it: xormigrate's InitSchema creates upstream's tables in
// one step and then marks every known migration as done, plugin migrations
// included, so their tables would never be created. Plugin migrations are
// written against upstream's schema, which initSchema has just created, so they
// run here just as they would on an upgrade. Cria's test harness uses it too.
//
// Each migration must be safe to run on a database that already has its
// tables, which xorm's Sync2 is for brand-new tables.
func RunPluginMigrations(x *xorm.Engine) error {
	ms := slices.Clone(pluginMigrations)
	slices.SortStableFunc(ms, func(a, b *xormigrate.Migration) int {
		return strings.Compare(a.ID, b.ID)
	})
	for _, m := range ms {
		if err := runPluginMigration(x, m); err != nil {
			return fmt.Errorf("migration %s failed: %w", m.ID, err)
		}
	}
	return nil
}

// Runs one migration the way xormigrate does, except that a MigrateSession
// migration runs in a transaction (xormigrate never begins one), so a failure
// rolls back what it did where the database allows.
func runPluginMigration(x *xorm.Engine, m *xormigrate.Migration) error {
	if m.Migrate != nil {
		return m.Migrate(x)
	}
	if m.MigrateSession == nil {
		return xormigrate.ErrMissingMigrate
	}
	s := x.NewSession()
	defer s.Close()
	if err := s.Begin(); err != nil {
		return err
	}
	if err := m.MigrateSession(s); err != nil {
		_ = s.Rollback() // the migration's error is the one to report
		return err
	}
	return s.Commit()
}
