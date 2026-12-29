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
// answer; that project is taken out. A shared project is at the top, and
// so is one that was under a shared one. A project whose parent is not among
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
	beside := c.beside(c.parents())

	// Upstream's project above the others, by the id its conversion gave it.
	var upstreams int64
	if above := c.lists[c.order[0].ID].ParentProjectID; above != nil {
		upstreams = *above
	}

	placed := make(map[*models.ProjectWithTasksAndBuckets]bool, len(c.order))
	ordered := make([]*models.ProjectWithTasksAndBuckets, 0, len(all))
	var place func(under string)
	place = func(under string) {
		for _, p := range beside[under] {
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

// parents tells the parent of each converted project, by Todoist's ids:
// none for one at the top.
//
// Sharing keeps a project at the top, and what is under it too. In
// Todoist a project is shared by itself; here whoever is let into a
// project is let into what is under it. A project under a shared one
// would be open to people it was never shared with, and a shared one
// under another to the people of that one. Nor would the next person's
// import let them into a shared project that has something under it
// which is not theirs (imported's closedBelow). Shared is what the import
// shares by: criaBefore has set it for a project Todoist calls shared in
// either of its ways, and for one that has more than one person in it.
//
// One that would be above itself by way of its parents is at the top
// too. What is under such a one, and not above itself, stays under it.
func (c *criaImport) parents() map[string]string {
	shared := make(map[string]bool, len(c.order))
	for _, p := range c.order {
		shared[p.ID] = shared[p.ID] || p.Shared
	}
	parentOf := make(map[string]string, len(c.order))
	for _, p := range c.order {
		if c.lists[p.ParentID] != nil && p.ParentID != p.ID && !shared[p.ID] && !shared[p.ParentID] {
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
	return parentOf
}

// beside tells the projects under each parent, and under none ("") the
// ones at the top, as Todoist orders them; those it gives the same place
// stay as they came. At the top, the ones that were there in Todoist come
// first: the place of one that was under another is its place there, and
// says nothing among these.
func (c *criaImport) beside(parentOf map[string]string) map[string][]*project {
	beside := map[string][]*project{}
	for _, p := range c.order {
		beside[parentOf[p.ID]] = append(beside[parentOf[p.ID]], p)
	}
	wasUnder := func(p *project) bool { return parentOf[p.ID] == "" && p.ParentID != "" }
	for _, those := range beside {
		slices.SortStableFunc(those, func(a, b *project) int {
			switch {
			case !wasUnder(a) && wasUnder(b):
				return -1
			case wasUnder(a) && !wasUnder(b):
				return 1
			case a.ChildOrder < b.ChildOrder:
				return -1
			case a.ChildOrder > b.ChildOrder:
				return 1
			}
			return 0
		})
	}
	return beside
}
