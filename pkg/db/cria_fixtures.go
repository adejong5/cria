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

var criaTestTables []string

// AddCriaTable registers a table of Cria's, from an init() function next to
// the table's migration. A registered table is in a dump and is brought back
// by a restore, as upstream's are (RegisterTables). And LoadFixtures empties
// it every time it loads upstream's fixtures, so each test starts without
// rows an earlier one left behind: Cria's tables have no fixtures of their own.
func AddCriaTable(bean interface{ TableName() string }) {
	RegisterTables([]interface{}{bean})
	criaTestTables = append(criaTestTables, bean.TableName())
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
		// Exec here is database/sql's own, as in LoadFixtures' sequence reset:
		// xorm's core.DB wraps only ExecContext with its hooks, and through
		// those this would count as a write and make the next load do its
		// work again.
		// A table name can't be a parameter (gosec G202); these come from
		// init() functions, not from input.
		//nolint:gosec,noctx // test-only helper without a caller context, as upstream excludes test_fixtures.go
		if _, err := x.DB().Exec("DELETE FROM " + x.Quote(name)); err != nil {
			return err
		}
	}
	return nil
}
