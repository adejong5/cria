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

// Which tasks are done. Todoist's list of completed tasks names a task for
// every time it was completed: a task that repeats is in it under its own
// id while it is as open as ever, and so is one that was completed and
// opened again. Upstream takes every task in that list for done, and
// fetches it by its id to add it to the tasks, where it already is. So an
// open task of the sync answer came over done, and twice.

// criaListed tells whether the task a completion is of is in the sync
// answer already, which then says all there is to say of it: it is not
// fetched and added again, and it is done only if the answer has it
// checked. The completion is kept for when that was, as upstream keeps it.
//
// The first call takes the answer's tasks as they are then: before
// upstream adds a fetched one.
func (s *sync) criaListed(completion *doneItem, done map[string]*doneItem) bool {
	if s.listed == nil {
		s.listed = make(map[string]*item, len(s.Items))
		for _, i := range s.Items {
			if i != nil {
				s.listed[i.ID] = i
			}
		}
	}
	listed, is := s.listed[completion.TaskID]
	if !is {
		return false
	}
	if _, has := done[completion.TaskID]; listed.Checked && !has {
		done[completion.TaskID] = completion
	}
	return true
}
