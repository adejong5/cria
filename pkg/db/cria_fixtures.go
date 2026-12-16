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

package db

import "context"

var criaTestTables []string

// AddCriaTestTable registers a Cria table for tests: LoadFixtures empties it
// every time it loads upstream's fixtures, so each test starts without rows
// an earlier one left behind. Cria's tables have no fixtures of their own.
// Call it only from an init() function, next to the table's migration.
func AddCriaTestTable(name string) {
	criaTestTables = append(criaTestTables, name)
}

// criaEmptyTestTables empties the registered tables that exist. A test binary
// that never creates Cria's tables has nothing to empty.
func criaEmptyTestTables() error {
	for _, name := range criaTestTables {
		exists, err := x.IsTableExist(name)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		// database/sql handle, like the sequence reset in LoadFixtures: xorm's
		// would count this as a write and make the next load do its work again.
		//nolint:gosec // G202: a table name can't be a parameter; these come from init() functions, not from input
		if _, err := x.DB().DB.ExecContext(context.Background(), "DELETE FROM "+x.Quote(name)); err != nil {
			return err
		}
	}
	return nil
}
