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

package departments

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/models"

	"xorm.io/builder"
	"xorm.io/xorm"
)

// OfTask returns the department a task is in: DepartmentID is 0 for none.
// A department of another project doesn't count: the task has moved.
func OfTask(s *xorm.Session, task *models.Task) (*TaskDepartment, error) {
	row := &TaskDepartment{}
	has, err := s.Where("task_id = ?", task.ID).
		And(builder.In("department_id", ofProject(task.ProjectID))).
		Get(row)
	if err != nil {
		return nil, err
	}
	if !has {
		return &TaskDepartment{TaskID: task.ID}, nil
	}
	return row, nil
}

// OfProject returns the departments of a project's tasks, by task id, a
// page at a time, and how many there are in all. Tasks without a department
// and tasks in the trash are left out, and done tasks unless asked for.
func OfProject(s *xorm.Session, projectID int64, withDone bool, page, perPage int) ([]*TaskDepartment, int64, error) {
	const rows, tasks, departments = "cria_task_departments", "tasks", "cria_store_departments"
	query := func() *xorm.Session {
		q := s.Table(rows).
			Join("INNER", tasks, tasks+".id = "+rows+".task_id").
			Join("INNER", departments, departments+".id = "+rows+".department_id").
			Where(tasks+".project_id = ? AND "+departments+".project_id = ?", projectID, projectID).
			And(tasks + ".deleted_at IS NULL")
		if !withDone {
			q = q.And(tasks+".done = ?", false)
		}
		return q
	}
	total, err := query().Count()
	if err != nil {
		return nil, 0, err
	}
	found := []*TaskDepartment{}
	err = query().Select(rows+".*").Asc(rows+".task_id").
		Limit(perPage, (page-1)*perPage).
		Find(&found)
	return found, total, err
}

// Set puts a task in a department of its project, and remembers the
// department for the task's title.
func Set(s *xorm.Session, taskID, departmentID int64) (*TaskDepartment, error) {
	// The task's row is held, so that two changes for one task take turns
	// and the task can't move to another project meanwhile.
	task, err := cria.LockTask(s, taskID)
	if err != nil {
		return nil, err
	}
	// The project's too: the department can't go meanwhile, and two tasks
	// with one title take turns at the memory.
	if err := cria.LockProject(s, task.ProjectID); err != nil {
		return nil, err
	}
	d, err := Get(s, task.ProjectID, departmentID)
	if err != nil {
		return nil, err
	}
	row := &TaskDepartment{}
	has, err := s.Where("task_id = ?", taskID).Get(row)
	if err != nil {
		return nil, err
	}
	switch {
	case !has:
		row = &TaskDepartment{TaskID: taskID, DepartmentID: d.ID}
		_, err = s.Insert(row)
	case row.DepartmentID != d.ID:
		row.DepartmentID = d.ID
		_, err = s.Where("task_id = ?", taskID).Cols("department_id").Update(row)
	}
	if err != nil {
		return nil, err
	}
	if err := remember(s, task.ProjectID, task.Title, d.ID); err != nil {
		return nil, err
	}
	return row, nil
}

// Clear takes a task out of its department. What the memory holds for the
// task's title stays: only another department replaces it.
func Clear(s *xorm.Session, taskID int64) error {
	if _, err := cria.LockTask(s, taskID); err != nil {
		return err
	}
	_, err := s.Where("task_id = ?", taskID).Delete(&TaskDepartment{})
	return err
}

// Suggestion is what a project remembers for a title.
type Suggestion struct {
	Item       string      `json:"item"`
	Department *Department `json:"department,omitempty"`
}

// Suggest returns the department the project remembers for a title.
func Suggest(s *xorm.Session, projectID int64, title string) (*Suggestion, error) {
	out := &Suggestion{Item: Normalize(title)}
	if out.Item == "" {
		return out, nil
	}
	r := &Remembered{}
	has, err := s.Where("project_id = ? AND item = ?", projectID, out.Item).Get(r)
	if err != nil || !has {
		return out, err
	}
	d := &Department{}
	has, err = s.Where("id = ? AND project_id = ?", r.DepartmentID, projectID).Get(d)
	if err != nil || !has {
		return out, err
	}
	out.Department = d
	return out, nil
}

// remember notes the department for a title's item name. The caller holds
// the project's row.
func remember(s *xorm.Session, projectID int64, title string, departmentID int64) error {
	item := Normalize(title)
	if item == "" {
		return nil
	}
	r := &Remembered{}
	has, err := s.Where("project_id = ? AND item = ?", projectID, item).Get(r)
	if err != nil {
		return err
	}
	if has {
		// Also when the department is the same: the write moves updated,
		// and the items set longest ago are the ones forgotten.
		r.DepartmentID = departmentID
		_, err = s.ID(r.ID).Cols("department_id").Update(r)
		return err
	}
	count, err := s.Where("project_id = ?", projectID).Count(&Remembered{})
	if err != nil {
		return err
	}
	if over := int(count) - MaxRemembered + 1; over > 0 {
		var oldest []int64
		err = s.Table(&Remembered{}).Where("project_id = ?", projectID).
			Asc("updated", "id").Limit(over).Cols("id").Find(&oldest)
		if err != nil {
			return err
		}
		if _, err := s.In("id", oldest).Delete(&Remembered{}); err != nil {
			return err
		}
	}
	_, err = s.Insert(&Remembered{ProjectID: projectID, Item: item, DepartmentID: departmentID})
	return err
}

// Normalize reads a task title as an item name, so that the ways one item
// gets written are one name: lower case, single spaces, no punctuation
// around a word, no common English plural ending. It is a key to compare,
// not a word to show. Empty for a title that is no item name.
func Normalize(title string) string {
	words := strings.Fields(strings.ToLower(title))
	kept := words[:0]
	for _, word := range words {
		word = strings.TrimFunc(word, func(r rune) bool {
			return unicode.IsPunct(r) || unicode.IsSymbol(r)
		})
		if word != "" {
			kept = append(kept, stem(word))
		}
	}
	item := strings.Join(kept, " ")
	if utf8.RuneCountInString(item) > maxItem {
		return ""
	}
	return item
}

// stem maps a word and its plural to one string. It only has to do the
// same to both, not to give a real word: "cookie" and "cookies" both come
// out as "cooky", "leaf" and "leaves" as "leaf", "tomatoes" as "tomato".
func stem(word string) string {
	// The plural s. Words on -ss and -us are singular: "swiss", "hummus".
	if utf8.RuneCountInString(word) > 3 && strings.HasSuffix(word, "s") &&
		!strings.HasSuffix(word, "ss") && !strings.HasSuffix(word, "us") {
		word = word[:len(word)-1]
	}
	// What is left of -ies, -ves and -es, and the singulars that end the same.
	switch {
	case strings.HasSuffix(word, "ie"):
		return word[:len(word)-2] + "y"
	case strings.HasSuffix(word, "ve"), strings.HasSuffix(word, "fe"):
		return word[:len(word)-2] + "f"
	}
	for _, before := range []string{"oe", "che", "she", "sse", "use", "xe", "ze"} {
		if strings.HasSuffix(word, before) {
			return word[:len(word)-1]
		}
	}
	return word
}

// insertAtOnce is how many rows one insert carries.
const insertAtOnce = 500

// insertRows inserts rows in parts. keepTimes stores the rows' own times.
func insertRows[T any](s *xorm.Session, rows []*T, keepTimes bool) error {
	insert := func(s *xorm.Session) *xorm.Session {
		if keepTimes {
			return s.NoAutoTime()
		}
		return s
	}
	for len(rows) > 0 {
		part := rows[:min(len(rows), insertAtOnce)]
		rows = rows[len(part):]
		if _, err := insert(s).Insert(&part); err != nil {
			return err
		}
	}
	return nil
}

// duplicateTasks gives the copy of a task duplicated within its project
// the same department: old task id to new task id. The tasks of a
// duplicated project are in another project, where the department is not
// one to be in: those are duplicateProject's.
func duplicateTasks(s *xorm.Session, newTaskIDs map[int64]int64) error {
	oldIDs := make([]int64, 0, len(newTaskIDs))
	for oldID := range newTaskIDs {
		oldIDs = append(oldIDs, oldID)
	}
	// In parts: a project's whole task list can hold more ids than a
	// database takes as parameters of one query.
	for len(oldIDs) > 0 {
		part := oldIDs[:min(len(oldIDs), insertAtOnce)]
		oldIDs = oldIDs[len(part):]
		var rows []*TaskDepartment
		if err := s.In("task_id", part).Find(&rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			continue
		}
		// One query for the copies' projects and one for the departments',
		// however many tasks there are.
		newIDs := make([]int64, 0, len(rows))
		departmentIDs := make([]int64, 0, len(rows))
		for _, row := range rows {
			newIDs = append(newIDs, newTaskIDs[row.TaskID])
			departmentIDs = append(departmentIDs, row.DepartmentID)
		}
		var copies []*models.Task
		if err := s.In("id", newIDs).Cols("id", "project_id").Find(&copies); err != nil {
			return err
		}
		projectOfTask := make(map[int64]int64, len(copies))
		for _, task := range copies {
			projectOfTask[task.ID] = task.ProjectID
		}
		var list []*Department
		if err := s.In("id", departmentIDs).Cols("id", "project_id").Find(&list); err != nil {
			return err
		}
		projectOfDepartment := make(map[int64]int64, len(list))
		for _, d := range list {
			projectOfDepartment[d.ID] = d.ProjectID
		}
		copied := make([]*TaskDepartment, 0, len(rows))
		for _, row := range rows {
			newID := newTaskIDs[row.TaskID]
			if project, found := projectOfTask[newID]; found && project == projectOfDepartment[row.DepartmentID] {
				copied = append(copied, &TaskDepartment{TaskID: newID, DepartmentID: row.DepartmentID})
			}
		}
		if err := insertRows(s, copied, false); err != nil {
			return err
		}
	}
	return nil
}

// duplicateProject copies a project's departments, the departments of its
// tasks and its memory to the project's copy.
func duplicateProject(s *xorm.Session, oldProjectID, newProjectID int64, newTaskIDs map[int64]int64) error {
	list, err := List(s, oldProjectID)
	if err != nil || len(list) == 0 {
		return err
	}
	copyOf := make(map[int64]int64, len(list))
	for _, d := range list {
		// One at a time: each one's new id is needed.
		copied := &Department{ProjectID: newProjectID, Title: d.Title, Position: d.Position}
		if _, err := s.Insert(copied); err != nil {
			return err
		}
		copyOf[d.ID] = copied.ID
	}

	var rows []*TaskDepartment
	if err := s.Where(builder.In("department_id", ofProject(oldProjectID))).Find(&rows); err != nil {
		return err
	}
	copied := make([]*TaskDepartment, 0, len(rows))
	for _, row := range rows {
		if newID, duplicated := newTaskIDs[row.TaskID]; duplicated {
			copied = append(copied, &TaskDepartment{TaskID: newID, DepartmentID: copyOf[row.DepartmentID]})
		}
	}
	if err := insertRows(s, copied, false); err != nil {
		return err
	}

	// Oldest first and with their times, so the copy forgets in the same
	// order as the original would.
	var memory []*Remembered
	if err := s.Where("project_id = ?", oldProjectID).Asc("updated", "id").Find(&memory); err != nil {
		return err
	}
	remembered := make([]*Remembered, 0, len(memory))
	for _, r := range memory {
		if departmentID, known := copyOf[r.DepartmentID]; known {
			remembered = append(remembered, &Remembered{ProjectID: newProjectID, Item: r.Item, DepartmentID: departmentID, Updated: r.Updated})
		}
	}
	return insertRows(s, remembered, true)
}
