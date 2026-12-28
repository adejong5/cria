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
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/xorm"
)

// CriaInsertFromStructure is InsertFromStructureWithFileProvider with a step
// of Cria's at its end, in the same transaction: then runs when everything
// is created, with the new ids in the structure, and before the commit. When
// it fails, nothing of the import is saved, so that trying again starts
// from nothing. A nil then is left out.
func CriaInsertFromStructure(str []*models.ProjectWithTasksAndBuckets, u *user.User, provider FileProvider, then func(s *xorm.Session) error) error {
	if then == nil {
		return insertFromStructureWithFileProvider(str, u, provider)
	}
	return insertFromStructureWithFileProvider(str, u, provider, then)
}

func criaRunThen(s *xorm.Session, then []func(s *xorm.Session) error) error {
	for _, step := range then {
		if err := step(s); err != nil {
			return err
		}
	}
	return nil
}
