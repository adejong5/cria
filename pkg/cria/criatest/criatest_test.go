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

package criatest_test

import (
	"testing"

	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/require"
	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

type criaHarness struct {
	ID int64 `xorm:"bigint autoincr not null unique pk"`
}

func (criaHarness) TableName() string { return "cria_harness" }

// Registered the way a Cria feature package registers its migrations.
func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "29990101000002",
		Description: "Create the cria_harness test table",
		Migrate:     func(tx *xorm.Engine) error { return tx.Sync2(criaHarness{}) }, //nolint:forbidigo // brand-new table
	}})
}

func TestMain(m *testing.M) { criatest.Main(m) }

func TestHarness(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()

	t.Run("upstream fixtures are loaded", func(t *testing.T) {
		u, err := user.GetUserByID(s, 1)
		require.NoError(t, err)
		require.Equal(t, "user1", u.Username)
	})

	t.Run("Cria migrations have run", func(t *testing.T) {
		// s is never committed, so the row is rolled back when s closes.
		_, err := s.Insert(&criaHarness{})
		require.NoError(t, err)
	})
}
