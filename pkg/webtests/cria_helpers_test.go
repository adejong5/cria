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

package webtests

import (
	"sync"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/migration"

	"github.com/labstack/echo/v5"
)

var (
	criaMigrateOnce sync.Once
	errCriaMigrate  error
)

// criaSetupTestEnv is setupTestEnv with Cria's migrations applied, so route
// tests can use cria_ tables. Every Cria route test starts with it. The tables
// outlive fixture loads, so the migrations run once per test process.
func criaSetupTestEnv() (*echo.Echo, error) {
	e, err := setupTestEnv()
	if err != nil {
		return nil, err
	}
	criaMigrateOnce.Do(func() {
		x, engineErr := db.CreateTestEngine()
		if engineErr != nil {
			errCriaMigrate = engineErr
			return
		}
		errCriaMigrate = migration.MigratePlugins(x)
	})
	if errCriaMigrate != nil {
		return nil, errCriaMigrate
	}
	return e, nil
}
