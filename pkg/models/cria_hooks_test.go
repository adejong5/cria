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

package models

import (
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// User 1 owns project 1 and has no access to project 2 (fixtures).
func TestCriaReadableProjects(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	u := &user.User{ID: 1}

	t.Run("agrees with Project.CanRead", func(t *testing.T) {
		ids := []int64{1, 2, 3}
		readable, err := CriaReadableProjects(s, u, ids)
		require.NoError(t, err)
		for _, id := range ids {
			can, _, err := (&Project{ID: id}).CanRead(s, u)
			require.NoError(t, err)
			assert.Equal(t, can, readable[id], "project %d", id)
		}
		assert.True(t, readable[1])
		assert.False(t, readable[2])
	})

	t.Run("a missing project is not readable and doesn't fail the rest", func(t *testing.T) {
		readable, err := CriaReadableProjects(s, u, []int64{1, 999999})
		require.NoError(t, err)
		assert.True(t, readable[1])
		assert.False(t, readable[999999])
	})
}
