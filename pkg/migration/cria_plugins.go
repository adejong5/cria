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

// MigratePlugins runs the plugin migrations that haven't run on this database
// yet and records them, as an upgrade does. Cria's test harnesses use it to add
// Cria's tables to upstream's test database.
func MigratePlugins(x *xorm.Engine) error {
	if len(pluginMigrations) == 0 {
		return nil // xormigrate refuses an empty list
	}
	return xormigrate.New(x, sortedPluginMigrations()).Migrate()
}

// PartialSync adds columns to an existing table without dropping its other
// indexes, for Cria migrations that change one of their own cria_ tables. See
// partialSync and the migration skill.
func PartialSync(tx *xorm.Engine, beans ...interface{}) error {
	return partialSync(tx, beans...)
}

// In ID order, as initMigration sorts upstream's.
func sortedPluginMigrations() []*xormigrate.Migration {
	ms := slices.Clone(pluginMigrations)
	slices.SortStableFunc(ms, func(a, b *xormigrate.Migration) int {
		return strings.Compare(a.ID, b.ID)
	})
	return ms
}

// runPluginMigrations runs every plugin migration in ID order, for a fresh
// install. xormigrate's InitSchema creates upstream's tables in one step and
// then marks every known migration as done, plugin migrations included, so
// their tables would never be created. Plugin migrations are written against
// upstream's schema, which initSchema has just created, so they run here just
// as they would on an upgrade, and xormigrate then records them as done.
//
// If one fails, the install fails and nothing is recorded, so the next start
// begins the fresh install again from the top. A failed fresh install holds no
// data: empty the database before retrying.
func runPluginMigrations(x *xorm.Engine) error {
	for _, m := range sortedPluginMigrations() {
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
