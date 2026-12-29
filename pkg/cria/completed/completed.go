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
	"fmt"
	"slices"

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

// MaxAtOnce is the most tasks one Delete deletes. Each is deleted as one
// deleted by hand is, with its event and all that Task.Delete reads and
// locks for it, in one transaction: so few that it is short, and a list of
// thousands takes many calls. No request runs for minutes, and whoever
// asks sees how far it is.
//
// The route's limit says the same number in its tags (cria_completed.go).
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

// tries is how often a round picks its tasks, at most: again when one of
// them is gone, or out of the person's reach, by the time it holds them.
// A round that picked in vain every time deletes nothing.
const tries = 3

// Delete moves up to limit completed tasks of the list to the trash, the
// oldest first, each as Task.Delete does: with its event, and to be had
// back from the trash for as long as that keeps a task. Nobody is notified
// of them: whoever follows the list would be, of every one. It returns how many
// it deleted and how many are left. The caller has checked that the person
// can write to the list, which is what deleting one of its tasks takes.
//
// The tasks of a round are held before any is deleted, the list's views
// first as every write to a task holds them, and looked at again: one that
// someone opened again meanwhile, or moved to another list, stays.
func Delete(s *xorm.Session, a web.Auth, projectID int64, limit int) (deleted, left int64, err error) {
	return deleteRound(s, a, projectID, limit, nil)
}

// deleteRound is Delete. picked, when there is one, is told which tasks the
// round is about to hold: for tests, what happens to a task between that
// and the lock.
func deleteRound(s *xorm.Session, a web.Auth, projectID int64, limit int, picked func(*xorm.Session, []int64)) (deleted, left int64, err error) {
	if limit <= 0 || limit > MaxAtOnce {
		limit = MaxAtOnce
	}
	var tasks map[int64]models.Task
	for try := 1; ; try++ {
		var ids []int64
		if err := done(s, projectID).Table(&models.Task{}).Cols("id").OrderBy("id").Limit(limit).Find(&ids); err != nil {
			return 0, 0, fmt.Errorf("picking the completed tasks of project %d: %w", projectID, err)
		}
		if picked != nil {
			picked(s, ids)
		}
		tasks, err = models.CriaLockTasksForWrite(s, a, ids)
		if err == nil {
			break
		}
		// The lock refuses a task that was deleted meanwhile, or moved to
		// where the person may not write, or to an archived list: the round
		// picks again, without it. Anything else is not for a second try.
		changed := models.IsErrTaskDoesNotExist(err) || models.IsErrGenericForbidden(err) || models.IsErrProjectIsArchived(err)
		if !changed {
			return 0, 0, fmt.Errorf("holding the completed tasks of project %d: %w", projectID, err)
		}
		// The tasks keep changing: this round deletes none, and says how
		// many are left. That is not the person's error, who may write here.
		if try == tries {
			left, err = Count(s, projectID)
			if err != nil {
				return 0, 0, fmt.Errorf("counting the completed tasks of project %d: %w", projectID, err)
			}
			return 0, left, nil
		}
	}

	ids := make([]int64, 0, len(tasks))
	for id, task := range tasks {
		if task.Done && task.ProjectID == projectID {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		if err := models.CriaDeleteTaskQuietly(s, a, id); err != nil {
			return 0, 0, fmt.Errorf("deleting task %d of project %d: %w", id, projectID, err)
		}
		deleted++
	}
	left, err = Count(s, projectID)
	if err != nil {
		return 0, 0, fmt.Errorf("counting the completed tasks of project %d: %w", projectID, err)
	}
	return deleted, left, nil
}
