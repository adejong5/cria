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

package todoist

import (
	"slices"

	"code.vikunja.io/api/pkg/models"
)

// criaTopLevel puts the converted projects where they were in Todoist: at
// the top, or under the project they were under there, in Todoist's
// order. Upstream's conversion puts every one of them under a project of
// its own making ("Migrated from todoist"), flat and in the order of the
// answer; that project is taken out. A project whose parent is not among
// the converted ones (a shared one that is here already, say) is at the
// top. The projects are created in the order they are returned in, and a
// new list comes after the ones that are there.
//
// Nothing changes for an import Cria does nothing with, as in upstream's
// own tests.
func (s *sync) criaTopLevel(all []*models.ProjectWithTasksAndBuckets) []*models.ProjectWithTasksAndBuckets {
	c := s.cria
	if c == nil || len(c.order) == 0 {
		return all
	}
	// The parent of each, by Todoist's id: empty for one at the top. One
	// that would be above itself by way of its parents is at the top too.
	// What is under such a one, and not above itself, stays under it.
	parentOf := make(map[string]string, len(c.order))
	for _, p := range c.order {
		if c.lists[p.ParentID] != nil && p.ParentID != p.ID {
			parentOf[p.ID] = p.ParentID
		}
	}
	for _, p := range c.order {
		seen := map[string]bool{p.ID: true}
		for above := parentOf[p.ID]; above != ""; above = parentOf[above] {
			if above == p.ID {
				delete(parentOf, p.ID)
			}
			if seen[above] {
				break
			}
			seen[above] = true
		}
	}

	children := map[string][]*project{}
	for _, p := range c.order {
		children[parentOf[p.ID]] = append(children[parentOf[p.ID]], p)
	}
	for _, beside := range children {
		// As Todoist orders them; those it gives the same place stay as they came.
		slices.SortStableFunc(beside, func(a, b *project) int {
			switch {
			case a.ChildOrder < b.ChildOrder:
				return -1
			case a.ChildOrder > b.ChildOrder:
				return 1
			}
			return 0
		})
	}

	// Upstream's project above the others, by the id its conversion gave it.
	var upstreams int64
	if above := c.lists[c.order[0].ID].ParentProjectID; above != nil {
		upstreams = *above
	}

	placed := make(map[*models.ProjectWithTasksAndBuckets]bool, len(c.order))
	ordered := make([]*models.ProjectWithTasksAndBuckets, 0, len(all))
	var place func(under string)
	place = func(under string) {
		for _, p := range children[under] {
			list := c.lists[p.ID]
			list.ParentProjectID = nil
			if under != "" {
				// The id upstream's conversion gave the parent: its import
				// puts the project under what that one becomes.
				above := c.lists[under].ID
				list.ParentProjectID = &above
			}
			placed[list] = true
			ordered = append(ordered, list)
			place(p.ID)
		}
	}
	place("")

	// What upstream converted besides (a project Todoist names a second
	// time) comes after them, at the top too. Its own project above the
	// others is left out: nothing is under it any more.
	for _, list := range all {
		switch {
		case placed[list]:
		case list.ParentProjectID == nil && list.ID == upstreams && len(list.Tasks) == 0:
		default:
			if list.ParentProjectID != nil && *list.ParentProjectID == upstreams {
				list.ParentProjectID = nil
			}
			ordered = append(ordered, list)
		}
	}
	return ordered
}
