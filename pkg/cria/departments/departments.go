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

// Package departments makes a project a store: a list of departments in the
// order they are walked, a department for each task, and a memory of which
// department an item was last put in.
package departments

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web"

	"github.com/ThreeDotsLabs/watermill/message"
	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

const (
	// MaxDepartments is how many departments one project can have.
	MaxDepartments = 100
	// MaxTitle is the longest title of a department, in characters.
	MaxTitle = 250
	// MaxRemembered is how many item names one project remembers. Past it,
	// the one that went longest without being set is forgotten.
	MaxRemembered = 2000
	// maxItem is the longest remembered item name, in characters. A longer
	// title is no shopping item, and is not remembered.
	maxItem = 100
)

// Department is one department of a store, like "Dairy".
type Department struct {
	ID        int64  `xorm:"bigint autoincr not null pk" json:"id" readOnly:"true" doc:"The numeric id of the department."`
	ProjectID int64  `xorm:"bigint not null index" json:"project_id" readOnly:"true" doc:"The project the department belongs to."`
	Title     string `xorm:"varchar(250) not null" json:"title" minLength:"1" maxLength:"250" doc:"The department's name, like \"Dairy\". Unique in its project, whatever the case. Spaces around it are dropped."`
	Position  int64  `xorm:"bigint not null default 0" json:"position" readOnly:"true" doc:"Where the department comes when walking the store: lists are sorted by it, lowest first. A new department comes last. Change it with the order endpoint."`

	Created time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"When the department was created."`
	Updated time.Time `xorm:"updated not null" json:"updated" readOnly:"true" doc:"When the department last changed."`
}

// TableName is the table's name.
func (*Department) TableName() string { return "cria_store_departments" }

// TaskDepartment is the department a task is in. A task without a row, or
// whose department is another project's, has none.
type TaskDepartment struct {
	TaskID       int64 `xorm:"bigint not null pk" json:"task_id" readOnly:"true" doc:"The task."`
	DepartmentID int64 `xorm:"bigint not null index" json:"department_id" doc:"The id of the department the task is in, one of the task's project. 0 in an answer: the task is in none."`

	Updated time.Time `xorm:"updated not null" json:"-"`
}

// TableName is the table's name.
func (*TaskDepartment) TableName() string { return "cria_task_departments" }

// Remembered is the department an item name was last put in, in one project.
type Remembered struct {
	ID           int64  `xorm:"bigint autoincr not null pk"`
	ProjectID    int64  `xorm:"bigint not null unique(project_item)"`
	Item         string `xorm:"varchar(100) not null unique(project_item)"`
	DepartmentID int64  `xorm:"bigint not null index"`

	Updated time.Time `xorm:"updated not null"`
}

// TableName is the table's name.
func (*Remembered) TableName() string { return "cria_department_memory" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261218100000",
		Description: "Create cria_store_departments, cria_task_departments and cria_department_memory",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Department{}, &TaskDepartment{}, &Remembered{}) //nolint:forbidigo // brand-new tables
		},
	}})

	db.AddCriaTable(&Department{})
	db.AddCriaTable(&TaskDepartment{})
	db.AddCriaTable(&Remembered{})

	models.AddCriaTaskHooks(models.CriaTaskHooks{
		Duplicated: duplicateTasks,
		Purged: func(s *xorm.Session, taskID int64) error {
			_, err := s.Where("task_id = ?", taskID).Delete(&TaskDepartment{})
			return err
		},
	})
	models.AddCriaProjectDuplicated(duplicateProject)
	// A project with departments is a store someone set up, also when it
	// has no task in it.
	models.AddCriaProjectHolds(func(s *xorm.Session, projectID int64) (bool, error) {
		return s.Where("project_id = ?", projectID).Exist(&Department{})
	})

	for _, name := range []string{
		(&models.TaskUpdatedEvent{}).Name(),
		(&models.ProjectPurgedEvent{}).Name(),
	} {
		events.RegisterListener(name, &Listener{On: name})
	}
}

// Listener tidies up after changes Cria has no hook in: a task that moved
// to another project loses its department, and a project deleted for good
// loses its departments. Reads don't depend on it: a department only counts
// for a task in its own project, and a project that is gone can't be asked.
type Listener struct {
	// The name of the event it listens to.
	On string
}

// Name defines the name for the listener
func (l *Listener) Name() string { return "cria.departments." + l.On }

// Handle is executed when a task was updated or a project deleted for good.
func (l *Listener) Handle(msg *message.Message) error {
	var event struct {
		Task *struct {
			ID int64 `json:"id"`
		} `json:"task"`
		Project *struct {
			ID int64 `json:"id"`
		} `json:"project"`
	}
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return err
	}
	switch {
	case l.On == (&models.ProjectPurgedEvent{}).Name() && event.Project != nil:
		return cria.InWriteSession(func(s *xorm.Session) error { return purgeProject(s, event.Project.ID) })
	case l.On == (&models.TaskUpdatedEvent{}).Name() && event.Task != nil:
		return dropMoved(event.Task.ID)
	}
	return nil
}

// dropMoved removes a task's department when it is not one of the project
// the task is in now. It runs for every update of every task, so it first
// only reads, and writes for the rare task that has moved.
func dropMoved(taskID int64) error {
	r := db.NewReadSession()
	stale, err := movedFrom(r, taskID)
	r.Close()
	if err != nil || stale == 0 {
		return err
	}
	return cria.InWriteSession(func(s *xorm.Session) error {
		// Read again, now that no one else writes: the task may be back.
		stale, err := movedFrom(s, taskID)
		if err != nil || stale == 0 {
			return err
		}
		_, err = s.Where("task_id = ? AND department_id = ?", taskID, stale).Delete(&TaskDepartment{})
		return err
	})
}

// movedFrom returns the id of the task's department when it is another
// project's than the one the task is in, 0 otherwise. The task is read
// here, not taken from the event: by the time the event is handled, the
// task may have moved again.
func movedFrom(s *xorm.Session, taskID int64) (int64, error) {
	row := &TaskDepartment{}
	has, err := s.Where("task_id = ?", taskID).Get(row)
	if err != nil || !has {
		return 0, err
	}
	task := &models.Task{}
	// Unscoped: a task in the trash keeps its department for a restore.
	has, err = s.Unscoped().Where("id = ?", taskID).Cols("id", "project_id").Get(task)
	if err != nil || !has {
		return 0, err
	}
	inProject, err := s.Where("id = ? AND project_id = ?", row.DepartmentID, task.ProjectID).Exist(&Department{})
	if err != nil || inProject {
		return 0, err
	}
	return row.DepartmentID, nil
}

func purgeProject(s *xorm.Session, projectID int64) error {
	if _, err := s.Where(builder.In("department_id", ofProject(projectID))).Delete(&TaskDepartment{}); err != nil {
		return err
	}
	if _, err := s.Where("project_id = ?", projectID).Delete(&Remembered{}); err != nil {
		return err
	}
	_, err := s.Where("project_id = ?", projectID).Delete(&Department{})
	return err
}

// ofProject selects the ids of a project's departments.
func ofProject(projectID int64) *builder.Builder {
	return builder.Select("id").From((&Department{}).TableName()).Where(builder.Eq{"project_id": projectID})
}

// List returns a project's departments in walking order.
// Permissions are the caller's to check, here and below.
func List(s *xorm.Session, projectID int64) ([]*Department, error) {
	list := []*Department{}
	err := s.Where("project_id = ?", projectID).Asc("position", "id").Find(&list)
	return list, err
}

// Stores returns the ids of the projects that have departments and that a
// can read, in the order of their ids.
func Stores(s *xorm.Session, a web.Auth) ([]int64, error) {
	stores := []int64{}
	if err := s.Table((&Department{}).TableName()).Distinct("project_id").Asc("project_id").Find(&stores); err != nil {
		return nil, err
	}
	if len(stores) == 0 {
		return stores, nil
	}
	readable, err := models.CriaReadableProjects(s, a, stores)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(stores, func(id int64) bool { return !readable[id] }), nil
}

// Get returns one department of a project.
func Get(s *xorm.Session, projectID, id int64) (*Department, error) {
	d := &Department{}
	has, err := s.Where("id = ? AND project_id = ?", id, projectID).Get(d)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, &ErrDepartmentDoesNotExist{ID: id}
	}
	return d, nil
}

// title checks a department's title against the project's other
// departments, and returns it as stored.
func title(raw string, others []*Department, own int64) (string, error) {
	t := strings.Join(strings.Fields(raw), " ")
	if t == "" || utf8.RuneCountInString(t) > MaxTitle {
		return "", &ErrInvalidTitle{}
	}
	for _, d := range others {
		if d.ID != own && strings.EqualFold(d.Title, t) {
			return "", &ErrDepartmentExists{Title: d.Title}
		}
	}
	return t, nil
}

// Create adds a department to the end of a project's list.
func Create(s *xorm.Session, projectID int64, rawTitle string) (*Department, error) {
	// Changes to a project's departments take turns, so that two can't
	// both take the last place, or the same title.
	if err := cria.LockProject(s, projectID); err != nil {
		return nil, err
	}
	list, err := List(s, projectID)
	if err != nil {
		return nil, err
	}
	if len(list) >= MaxDepartments {
		return nil, &ErrTooManyDepartments{}
	}
	t, err := title(rawTitle, list, 0)
	if err != nil {
		return nil, err
	}
	d := &Department{ProjectID: projectID, Title: t}
	if len(list) > 0 {
		d.Position = list[len(list)-1].Position + 1
	}
	if _, err := s.Insert(d); err != nil {
		return nil, err
	}
	// Read back: the database rounds the times it stores.
	return Get(s, projectID, d.ID)
}

// Rename changes a department's title.
func Rename(s *xorm.Session, projectID, id int64, rawTitle string) (*Department, error) {
	if err := cria.LockProject(s, projectID); err != nil {
		return nil, err
	}
	list, err := List(s, projectID)
	if err != nil {
		return nil, err
	}
	var d *Department
	for _, one := range list {
		if one.ID == id {
			d = one
		}
	}
	if d == nil {
		return nil, &ErrDepartmentDoesNotExist{ID: id}
	}
	t, err := title(rawTitle, list, id)
	if err != nil {
		return nil, err
	}
	if t == d.Title {
		return d, nil
	}
	d.Title = t
	if _, err := s.ID(id).Cols("title").Update(d); err != nil {
		return nil, err
	}
	return Get(s, projectID, id)
}

// Delete removes a department, from its tasks and from the memory too.
func Delete(s *xorm.Session, projectID, id int64) error {
	if err := cria.LockProject(s, projectID); err != nil {
		return err
	}
	removed, err := s.Where("id = ? AND project_id = ?", id, projectID).Delete(&Department{})
	if err != nil {
		return err
	}
	if removed == 0 {
		return &ErrDepartmentDoesNotExist{ID: id}
	}
	if _, err := s.Where("department_id = ?", id).Delete(&TaskDepartment{}); err != nil {
		return err
	}
	_, err = s.Where("department_id = ?", id).Delete(&Remembered{})
	return err
}

// Reorder puts the given departments first, in the order given. The
// project's others follow in the order they had, so a department someone
// else just added is not in the way. It returns the new list.
func Reorder(s *xorm.Session, projectID int64, ids []int64) ([]*Department, error) {
	if err := cria.LockProject(s, projectID); err != nil {
		return nil, err
	}
	list, err := List(s, projectID)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*Department, len(list))
	for _, d := range list {
		byID[d.ID] = d
	}
	ordered := make([]*Department, 0, len(list))
	for _, id := range ids {
		d, found := byID[id]
		if !found {
			// Not in the project, or named twice.
			return nil, &ErrInvalidOrder{ID: id}
		}
		delete(byID, id)
		ordered = append(ordered, d)
	}
	for _, d := range list {
		if _, left := byID[d.ID]; left {
			ordered = append(ordered, d)
		}
	}
	moved := false
	for position, d := range ordered {
		if d.Position == int64(position) {
			continue
		}
		d.Position = int64(position)
		moved = true
		if _, err := s.ID(d.ID).Cols("position").Update(d); err != nil {
			return nil, err
		}
	}
	if !moved {
		return ordered, nil
	}
	return List(s, projectID)
}
