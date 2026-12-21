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

package groups_test

import (
	"fmt"
	"testing"

	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/groups"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func TestMain(m *testing.M) { criatest.Main(m) }

// From the fixtures: user 6 owns project 12, which has project 13 inside it
// and no tasks. Project 1 has tasks.
var doer = &user.User{ID: 6}

const empty, withTasks = int64(12), int64(1)

func write(t *testing.T, change func(s *xorm.Session) error) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	require.NoError(t, change(s))
	require.NoError(t, s.Commit())
}

func is(t *testing.T, projectID int64) bool {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	is, err := groups.Is(s, projectID)
	require.NoError(t, err)
	return is
}

func TestAnUpgradeMakesGroupsOfProjectsWithProjectsInside(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	write(t, groups.MarkExisting)

	s := db.NewReadSession()
	defer s.Close()
	var ids []int64
	require.NoError(t, s.Table("cria_groups").Cols("project_id").Asc("project_id").Find(&ids))
	// Of the fixtures' projects with projects inside them, the ones without
	// tasks. 3, 10 and 22 are among those that have both, and stay lists.
	assert.Equal(t, []int64{12, 27, 28, 29}, ids)
}

func TestAGroupTakesNoTasks(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	write(t, func(s *xorm.Session) error { return groups.Make(s, empty) })
	require.True(t, is(t, empty))

	s := db.NewSession()
	defer s.Close()
	err := (&models.Task{Title: "milk", ProjectID: empty}).Create(s, doer)
	var refused *groups.ErrGroupHoldsNoTasks
	require.ErrorAs(t, err, &refused)
	require.NoError(t, s.Rollback())

	// And it is no group that has them.
	s = db.NewSession()
	defer s.Close()
	var has *groups.ErrProjectHasTasks
	require.ErrorAs(t, groups.Make(s, withTasks), &has)
	require.NoError(t, s.Rollback())
	assert.False(t, is(t, withTasks))
}

func TestAGroupIsDuplicatedAsAGroup(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t)
	write(t, func(s *xorm.Session) error { return groups.Make(s, empty) })

	pd := &models.ProjectDuplicate{ProjectID: empty}
	write(t, func(s *xorm.Session) error {
		can, err := pd.CanCreate(s, doer) // also loads the project Create copies
		if err != nil || !can {
			return fmt.Errorf("may not duplicate: %v %w", can, err)
		}
		return pd.Create(s, doer)
	})
	require.NotEqual(t, empty, pd.Project.ID)
	assert.True(t, is(t, pd.Project.ID))
}

func TestAProjectDeletedForGoodIsNoGroupAnyMore(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	write(t, func(s *xorm.Session) error { return groups.Make(s, empty) })
	write(t, func(s *xorm.Session) error { return groups.Make(s, 27) })

	events.TestListener(t, &models.ProjectPurgedEvent{Project: &models.Project{ID: empty}}, &groups.Listener{})

	assert.False(t, is(t, empty))
	assert.True(t, is(t, 27))
}
