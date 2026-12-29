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

// Package completed deletes the completed tasks of a list at once: years of
// them come over with an import, and nobody deletes thousands of tasks one
// by one.
package completed

import (
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

// MaxAtOnce is the most tasks one Delete deletes. Each is deleted as one
// deleted by hand is, with its event and all that Task.Delete reads and
// locks for it, in one transaction: so few that it is short, and a list of
// thousands takes many calls. No request runs for minutes, and whoever
// asks sees how far it is.
const MaxAtOnce = 100

// done narrows to the list's completed tasks that are not in the trash.
// Said outright: xorm leaves a task in the trash out by itself only where
// it reads into a Task.
func done(s *xorm.Session, projectID int64) *xorm.Session {
	return s.Where("project_id = ? AND done = ? AND deleted_at IS NULL", projectID, true)
}

// Count is how many completed tasks the list itself has: not those of the
// lists under it, and not those in the trash.
func Count(s *xorm.Session, projectID int64) (int64, error) {
	return done(s, projectID).Count(&models.Task{})
}

// Delete moves up to limit completed tasks of the list to the trash, the
// oldest first, each as Task.Delete does: with its event, and to be had
// back from the trash for as long as that keeps a task. It returns how many
// it deleted and how many are left. The caller has checked that the person
// can write to the list, which is what deleting one of its tasks takes.
//
// Each task's row is held before it is deleted, and looked at again: one
// that someone opened again meanwhile, or moved to another list, stays.
func Delete(s *xorm.Session, a web.Auth, projectID int64, limit int) (deleted, left int64, err error) {
	if limit <= 0 || limit > MaxAtOnce {
		limit = MaxAtOnce
	}
	var ids []int64
	if err := done(s, projectID).Table(&models.Task{}).Cols("id").OrderBy("id").Limit(limit).Find(&ids); err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		task, err := cria.LockTask(s, id)
		if models.IsErrTaskDoesNotExist(err) {
			// Deleted meanwhile.
			continue
		}
		if err != nil {
			return 0, 0, err
		}
		if !task.Done || task.ProjectID != projectID {
			continue
		}
		if err := (&models.Task{ID: id}).Delete(s, a); err != nil {
			return 0, 0, err
		}
		deleted++
	}
	left, err = Count(s, projectID)
	return deleted, left, err
}
