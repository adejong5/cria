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

package apiv2

import (
	"slices"

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

// criaReadableTasks are those of the tasks that the caller can read, in
// the order asked and each once, with those tasks as far as they were
// read (id, project and due date). One permission check for all the
// tasks' projects together. Trashed and missing tasks aren't found, so
// they are left out.
func criaReadableTasks(s *xorm.Session, a web.Auth, ids []int64) (readable []int64, byID map[int64]*models.Task, err error) {
	var tasks []*models.Task
	if err := s.In("id", ids).Cols("id", "project_id", "due_date").Find(&tasks); err != nil {
		return nil, nil, err
	}
	byID = make(map[int64]*models.Task, len(tasks))
	var projectIDs []int64
	for _, task := range tasks {
		byID[task.ID] = task
		if !slices.Contains(projectIDs, task.ProjectID) {
			projectIDs = append(projectIDs, task.ProjectID)
		}
	}
	canRead, err := models.CriaReadableProjects(s, a, projectIDs)
	if err != nil {
		return nil, nil, err
	}
	readable = make([]int64, 0, len(tasks))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		task, found := byID[id]
		if !found || seen[id] {
			continue
		}
		seen[id] = true
		if canRead[task.ProjectID] {
			readable = append(readable, id)
		} else {
			delete(byID, id)
		}
	}
	return readable, byID, nil
}
