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
	// was written as both its times. Its author is who imports. No event
	// tells of it: it is part of the task the import created.
	Comment *models.TaskComment
}

// ZoneOf is the time zone a person has set here, or empty. Read from their
// saved account: the user an import is handed comes from a sign-in's token
// and has none.
func ZoneOf(s *xorm.Session, userID int64) (string, error) {
	u, err := user.GetUserByID(s, userID)
	if err != nil {
		return "", fmt.Errorf("reading user %d: %w", userID, err)
	}
	return u.Timezone, nil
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

	// Written as rows, as upstream's TaskComment.CreateWithTimestamps
	// writes one, and without what it does around each: the tasks were
	// created a moment ago in this transaction, so they are changed as of
	// now already, and nobody else is on them to be told. An account has
	// thousands of comments.
	comments := make([]*models.TaskComment, 0, len(i.Comments))
	for _, each := range i.Comments {
		if each.Task.ID == 0 {
			continue
		}
		each.Comment.ID = 0
		each.Comment.TaskID = each.Task.ID
		each.Comment.AuthorID = importerID
		comments = append(comments, each.Comment)
	}
	for _, chunk := range models.CriaChunks(comments) {
		// With the times they were written at.
		if _, err := s.NoAutoTime().Insert(chunk); err != nil {
			return fmt.Errorf("saving comments: %w", err)
		}
	}
	res.Comments = len(comments)
	log.Infof("[Cria import] %s, user %d: %d tasks got their schedule, %d comments", i.Source, importerID, res.Schedules, res.Comments)
	return nil
}
