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

// Package groups makes a project a group: a collection of lists that holds
// no tasks of its own. The projects inside it are its lists.
package groups

import (
	"database/sql"
	"encoding/json"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"github.com/ThreeDotsLabs/watermill/message"
	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// Group marks a project as a group.
type Group struct {
	ProjectID int64 `xorm:"bigint not null pk" json:"project_id" readOnly:"true" doc:"The project that is a group."`
}

// TableName is the table's name.
func (*Group) TableName() string { return "cria_groups" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261221100000",
		Description: "Create cria_groups; projects with projects inside them and no tasks become groups",
		Migrate: func(tx *xorm.Engine) error {
			if err := tx.Sync2(&Group{}); err != nil { //nolint:forbidigo // brand-new table
				return err
			}
			return markExisting(tx)
		},
	}})

	db.AddCriaTestTable((&Group{}).TableName())

	models.AddCriaTaskHooks(models.CriaTaskHooks{Placed: refuseTasks})
	models.AddCriaProjectDuplicated(func(s *xorm.Session, oldProjectID, newProjectID int64, _ map[int64]int64) error {
		is, err := Is(s, oldProjectID)
		if err != nil || !is {
			return err
		}
		_, err = s.Insert(&Group{ProjectID: newProjectID})
		return err
	})

	events.RegisterListener((&models.ProjectPurgedEvent{}).Name(), &Listener{})
}

// markExisting makes groups of what were groups until now: projects with
// projects inside them. One that also has tasks (the trash counts), or is
// someone's default project, stays a list.
func markExisting(tx interface {
	Exec(sqlOrArgs ...interface{}) (sql.Result, error)
}) error {
	_, err := tx.Exec(`INSERT INTO cria_groups (project_id)
SELECT p.id FROM projects p
WHERE EXISTS (SELECT 1 FROM projects c WHERE c.parent_project_id = p.id)
AND NOT EXISTS (SELECT 1 FROM tasks t WHERE t.project_id = p.id)
AND NOT EXISTS (SELECT 1 FROM users u WHERE u.default_project_id = p.id)`)
	return err
}

// Listener removes the mark of a project that is deleted for good. Reads
// don't depend on it: a project that is gone can't be asked about.
type Listener struct{}

// Name defines the name for the listener
func (*Listener) Name() string { return "cria.groups.project.purged" }

// Handle is executed when a project was deleted for good.
func (*Listener) Handle(msg *message.Message) error {
	var event struct {
		Project *struct {
			ID int64 `json:"id"`
		} `json:"project"`
	}
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return err
	}
	if event.Project == nil {
		return nil
	}
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()
	if _, err := s.Where("project_id = ?", event.Project.ID).Delete(&Group{}); err != nil {
		_ = s.Rollback()
		return err
	}
	return s.Commit()
}

// Is reports whether a project is a group.
func Is(s *xorm.Session, projectID int64) (bool, error) {
	return s.Where("project_id = ?", projectID).Exist(&Group{})
}

// Among returns which of the given projects are groups, in no order.
// Permissions are the caller's to check, here and below.
func Among(s *xorm.Session, projectIDs []int64) ([]*Group, error) {
	list := []*Group{}
	if len(projectIDs) == 0 {
		return list, nil
	}
	err := s.In("project_id", projectIDs).Find(&list)
	return list, err
}

// isNow reports whether a project is a group, for a change that holds the
// project's row: read as it is now, not as the transaction first saw it.
func isNow(s *xorm.Session, projectID int64) (bool, error) {
	return cria.Locking(s.Where("project_id = ?", projectID)).Get(&Group{})
}

// refuseTasks keeps tasks out of groups: where tasks are created, where one
// is moved, and where a project becomes someone's default project. It holds
// the project's row, as Make does, so that a task can't arrive while the
// project becomes a group. No change waits that didn't before: creating a
// task and moving one both end by writing the project's row (its time of
// last change, updateProjectLastUpdated), so each holds that row anyway,
// only from a little earlier now. A shared lock here would have two of them
// wait for each other at that write.
func refuseTasks(s *xorm.Session, projectID int64) error {
	if err := cria.LockProject(s, projectID); err != nil {
		return err
	}
	is, err := isNow(s, projectID)
	if err != nil {
		return err
	}
	if is {
		return &ErrGroupHoldsNoTasks{ProjectID: projectID}
	}
	return nil
}

// Make turns a project into a group. It must hold no tasks, the trash
// counted: a task restored from there would be in the group. And it must be
// no one's default project, where tasks without a project go. Making a group
// of a group changes nothing.
//
// Where a project stands is not checked, here or when a project is moved:
// the app puts lists into groups only and groups into nothing, but the
// stock app and imports nest projects as they like, and the app shows that.
func Make(s *xorm.Session, projectID int64) error {
	if err := cria.LockProject(s, projectID); err != nil {
		return err
	}
	is, err := isNow(s, projectID)
	if err != nil || is {
		return err
	}
	// Both read as they are now: a task, or a user's choice of this project,
	// that was committed while this waited for the project's row counts.
	hasTasks, err := cria.Locking(s.Unscoped().Where("project_id = ?", projectID)).Cols("id").Get(&models.Task{})
	if err != nil {
		return err
	}
	if hasTasks {
		return &ErrProjectHasTasks{ProjectID: projectID}
	}
	isDefault, err := cria.Locking(s.Where(builder.Eq{"default_project_id": projectID})).Cols("id").Get(&user.User{})
	if err != nil {
		return err
	}
	if isDefault {
		return &ErrDefaultProject{ProjectID: projectID}
	}
	_, err = s.Insert(&Group{ProjectID: projectID})
	return err
}

// New is a project that is created as a group. It is a project to the
// generic handlers, which check the right to create it and send its events.
type New struct {
	*models.Project
}

// Create creates the project and marks it as a group.
func (n *New) Create(s *xorm.Session, a web.Auth) error {
	if err := n.Project.Create(s, a); err != nil {
		return err
	}
	_, err := s.Insert(&Group{ProjectID: n.ID})
	return err
}

// Unmake turns a group back into a list. The lists inside it stay inside
// it. Nothing changes for a project that is no group.
func Unmake(s *xorm.Session, projectID int64) error {
	if err := cria.LockProject(s, projectID); err != nil {
		return err
	}
	_, err := s.Where("project_id = ?", projectID).Delete(&Group{})
	return err
}
