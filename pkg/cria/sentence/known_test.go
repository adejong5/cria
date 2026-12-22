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
package sentence_test

import (
	"testing"

	"code.vikunja.io/api/pkg/cria/sentence"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// From the fixtures: user 1 owns project 1 alone, shares others, can only
// read project 9, and project 22 is archived.
func TestGather(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	gather := func(t *testing.T, userID, list int64) *sentence.Known {
		t.Helper()
		u, err := user.GetUserByID(s, userID)
		require.NoError(t, err)
		known, err := sentence.Gather(s, u, list)
		require.NoError(t, err)
		return known
	}
	ids := func(known *sentence.Known) (lists, labels, people []int64) {
		for _, each := range known.Lists {
			lists = append(lists, each.ID)
		}
		for _, each := range known.Labels {
			labels = append(labels, each.ID)
		}
		for _, each := range known.People {
			people = append(people, each.ID)
		}
		return
	}

	t.Run("the lists a person can add tasks to, their labels, and whom those lists' tasks can be given to", func(t *testing.T) {
		known := gather(t, 1, 1)
		lists, labels, people := ids(known)
		assert.Equal(t, "user1", known.Self)
		assert.Contains(t, lists, int64(1))
		assert.Contains(t, known.Lists, sentence.List{ID: 1, Title: "Test1"})
		assert.NotContains(t, lists, int64(9), "one they can only read")
		assert.NotContains(t, lists, int64(22), "one that is archived")
		assert.NotContains(t, lists, int64(2), "someone else's")
		for _, id := range lists {
			assert.Positive(t, id, "no saved filter")
		}
		// Their own labels come before the ones of others that they see on shared tasks.
		assert.Equal(t, []int64{1, 2, 7, 8, 4, 5, 10}, labels)
		assert.Contains(t, known.People, sentence.PreviewPerson{ID: 12, Username: "user12", Name: "Name with spaces"})
		// The list a task goes to is asked about first: its people come first.
		assert.Equal(t, int64(1), people[0])
		assert.Equal(t, map[int64]bool{1: true}, known.PeopleOf[1], "a list of their own, shared with nobody")
		assert.True(t, known.PeopleOf[13][2], "a list that is shared")
		assert.Len(t, known.PeopleOf, len(lists), "every list is asked about")
	})

	t.Run("the list a task goes to is asked about first, whichever it is", func(t *testing.T) {
		_, _, people := ids(gather(t, 1, 19))
		assert.Equal(t, []int64{1, 2, 3}, people[:3])
	})

	t.Run("another person has other lists and labels", func(t *testing.T) {
		lists, labels, _ := ids(gather(t, 13, 0))
		assert.Equal(t, []int64{14, 19, 20, 29}, lists)
		assert.Equal(t, []int64{6, 13, 8}, labels)
	})
}
