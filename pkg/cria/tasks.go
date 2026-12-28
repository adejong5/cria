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

package cria

import (
	"fmt"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/xorm"
	"xorm.io/xorm/schemas"
)

// LockTask reads a task and holds its row until the transaction ends, so
// that two changes to what hangs off one task (its schedule, its reminders)
// run one after the other. It fails for a task that doesn't exist.
func LockTask(s *xorm.Session, taskID int64) (*models.Task, error) {
	task := &models.Task{}
	has, err := locking(s.Where("id = ?", taskID)).Get(task)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, models.ErrTaskDoesNotExist{ID: taskID}
	}
	return task, nil
}

// InWriteSession runs a change in a transaction that takes its turn at
// writing before it reads.
func InWriteSession(change func(s *xorm.Session) error) error {
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := change(s); err != nil {
		_ = s.Rollback()
		return err
	}
	return s.Commit()
}

// LockProject holds a project's row until the transaction ends, so that two
// changes to what hangs off one project (its departments) run one after the
// other. It fails for a project that doesn't exist or is in the trash.
func LockProject(s *xorm.Session, projectID int64) error {
	has, err := locking(s.Where("id = ?", projectID)).Cols("id").Get(&models.Project{})
	if err != nil {
		return err
	}
	if !has {
		return models.ErrProjectDoesNotExist{ID: projectID}
	}
	return nil
}

// LockUser holds a user's row until the transaction ends, so that two
// changes to what hangs off one user (their settings) run one after the
// other. It fails for a user who doesn't exist.
func LockUser(s *xorm.Session, userID int64) error {
	has, err := locking(s.Where("id = ?", userID)).Cols("id").Get(&user.User{})
	if err != nil {
		return err
	}
	if !has {
		return user.ErrUserDoesNotExist{UserID: userID}
	}
	return nil
}

// locking makes the query lock the rows it reads. As upstream's
// lockingSession: xorm rejects FOR UPDATE on SQLite, which lets one
// transaction write at a time anyway; use db.NewWriteSession there so that
// the transaction takes its turn before it reads.
func locking(q *xorm.Session) *xorm.Session {
	if t := db.Type(); t == schemas.MYSQL || t == schemas.POSTGRES {
		return q.ForUpdate()
	}
	return q
}

// ListsToAddTo are the lists a person can add tasks to, of the first most
// they can see: not a saved filter, not archived, and theirs to write to.
// They are read the way the app's own are, which reads more of each than
// is used: that is the one place that says which lists a person sees and
// what they may do in each. read is how many of their lists were read,
// and total how many they see.
func ListsToAddTo(s *xorm.Session, u *user.User, most int) (lists []*models.Project, read int, total int64, err error) {
	found, _, total, err := (&models.Project{Expand: models.ProjectExpandableRights}).ReadAll(s, u, "", 1, most)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("the lists of user %d: %w", u.ID, err)
	}
	projects, ok := found.([]*models.Project)
	if !ok {
		return nil, 0, 0, fmt.Errorf("projects.ReadAll returned unexpected type %T", found)
	}
	for _, project := range projects {
		// A saved filter has an id below zero, and takes no tasks.
		if project.ID > 0 && !project.IsArchived && project.MaxPermission != nil && *project.MaxPermission >= models.PermissionWrite {
			lists = append(lists, project)
		}
	}
	return lists, len(projects), total, nil
}
