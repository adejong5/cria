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

package imported

import (
	"fmt"

	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/xorm"
)

// Dated is a task the import created that is due: whether at a time or on
// a day, in which zone, and how it repeats.
type Dated struct {
	// The task, with its id once it is saved.
	Task *models.Task
	// Its schedule, without the task's id. The rule is one schedule.ParseRule
	// gave.
	Schedule *schedule.Schedule
}

// Comment is a comment of a task the import created.
type Comment struct {
	// The task, with its id once it is saved.
	Task *models.Task
	// The comment, without the task's id: its text as HTML, and when it
	// was written as both its times. Its author is who imports.
	Comment *models.TaskComment
}

// saveOwn stores what the import brings for the tasks it created itself,
// shared or not: when they are due, and their comments. A task without an
// id was not created (it has no title, or its project is gone) and has
// neither.
func (i *Import) saveOwn(s *xorm.Session, importerID int64, res *Result) error {
	if len(i.Dated) == 0 && len(i.Comments) == 0 {
		return nil
	}
	schedules := make([]*schedule.Schedule, 0, len(i.Dated))
	for _, dated := range i.Dated {
		if dated.Task.ID != 0 {
			dated.Schedule.TaskID = dated.Task.ID
			schedules = append(schedules, dated.Schedule)
		}
	}
	if err := schedule.InsertNew(s, schedules); err != nil {
		return fmt.Errorf("saving when the tasks are due: %w", err)
	}
	res.Schedules = len(schedules)

	author := &user.User{ID: importerID}
	for _, each := range i.Comments {
		if each.Task.ID == 0 {
			continue
		}
		each.Comment.ID = 0
		each.Comment.TaskID = each.Task.ID
		if err := each.Comment.CreateWithTimestamps(s, author); err != nil {
			return fmt.Errorf("saving a comment of task %d: %w", each.Task.ID, err)
		}
		res.Comments++
	}
	log.Infof("[Cria import] %s, user %d: %d tasks got their schedule, %d comments", i.Source, importerID, res.Schedules, res.Comments)
	return nil
}
