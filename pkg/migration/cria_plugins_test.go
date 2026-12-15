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
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
	"xorm.io/xorm/names"
)

type criaSample struct {
	ID   int64  `xorm:"bigint autoincr not null unique pk"`
	Name string `xorm:"varchar(250) not null"`
}

func (criaSample) TableName() string { return "cria_sample" }

var criaSampleMigration = &xormigrate.Migration{
	ID:          "29990101000000",
	Description: "Create the cria_sample test table",
	Migrate: func(tx *xorm.Engine) error {
		return tx.Sync2(criaSample{}) //nolint:forbidigo // brand-new table
	},
}

// A database of its own: the shared test engine already has tables, and
// InitSchema only runs on an empty one. Always SQLite, even in the Postgres CI
// job: these tests cover the migration logic, not the dialect.
func freshCriaTestEngine(t *testing.T) *xorm.Engine {
	t.Helper()
	x, err := xorm.NewEngine("sqlite3", filepath.Join(t.TempDir(), "cria.db"))
	require.NoError(t, err)
	x.SetMapper(names.GonicMapper{})
	t.Cleanup(func() { _ = x.Close() })
	return x
}

// Adds the sample as a plugin migration until the test ends.
func addCriaSampleMigration(t *testing.T) {
	t.Helper()
	savedMigrations, savedPlugins := slices.Clone(migrations), slices.Clone(pluginMigrations)
	t.Cleanup(func() { migrations, pluginMigrations = savedMigrations, savedPlugins })
	AddPluginMigrations([]*xormigrate.Migration{criaSampleMigration})
}

// What initMigration builds, minus its global engine and logging.
func migrateCriaTestEngine(t *testing.T, x *xorm.Engine) {
	t.Helper()
	m := xormigrate.New(x, slices.Clone(migrations))
	m.InitSchema(initSchema)
	require.NoError(t, m.Migrate())
}

func requireCriaSample(t *testing.T, x *xorm.Engine) {
	t.Helper()
	exists, err := x.IsTableExist("cria_sample")
	require.NoError(t, err)
	require.True(t, exists, "cria_sample was not created")

	done, err := x.Exist(&xormigrate.Migration{ID: criaSampleMigration.ID})
	require.NoError(t, err)
	require.True(t, done, "the migration is not recorded as done")

	_, err = x.Insert(&criaSample{Name: "works"})
	require.NoError(t, err)
}

func TestCriaPluginMigrationOnFreshInstall(t *testing.T) {
	addCriaSampleMigration(t)
	x := freshCriaTestEngine(t)

	migrateCriaTestEngine(t, x)

	requireCriaSample(t, x)
	exists, err := x.IsTableExist("tasks")
	require.NoError(t, err)
	require.True(t, exists, "upstream's schema was not created")
}

func TestCriaPluginMigrationOnExistingInstall(t *testing.T) {
	x := freshCriaTestEngine(t)
	migrateCriaTestEngine(t, x)
	exists, err := x.IsTableExist("cria_sample")
	require.NoError(t, err)
	require.False(t, exists)

	addCriaSampleMigration(t)
	migrateCriaTestEngine(t, x)

	requireCriaSample(t, x)
}

// A failing plugin migration must fail the fresh install, so the error is seen
// and the next start retries it, rather than the install carrying on without it.
func TestCriaPluginMigrationErrorFailsFreshInstall(t *testing.T) {
	saved := slices.Clone(pluginMigrations)
	t.Cleanup(func() { pluginMigrations = saved })
	pluginMigrations = append(pluginMigrations, &xormigrate.Migration{ID: "29990101000001"})

	x := freshCriaTestEngine(t)
	err := initSchema(x)
	require.ErrorIs(t, err, xormigrate.ErrMissingMigrate)
	require.ErrorContains(t, err, "29990101000001")
}

// SQLite's DDL is transactional, so a failing session migration leaves nothing behind.
func TestCriaPluginSessionMigrationRollsBack(t *testing.T) {
	saved := slices.Clone(pluginMigrations)
	t.Cleanup(func() { pluginMigrations = saved })
	failed := errors.New("failed halfway")
	pluginMigrations = []*xormigrate.Migration{{
		ID: "29990101000003",
		MigrateSession: func(s *xorm.Session) error {
			if err := s.Sync2(criaSample{}); err != nil { //nolint:forbidigo // brand-new table
				return err
			}
			return failed
		},
	}}

	x := freshCriaTestEngine(t)
	require.ErrorIs(t, runPluginMigrations(x), failed)

	exists, err := x.IsTableExist("cria_sample")
	require.NoError(t, err)
	require.False(t, exists, "the failed migration's table was not rolled back")
}
