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

package push

import (
	"errors"
	"net/url"
	"time"

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

// stripURL takes the URL out of an HTTP client's error, leaving what went
// wrong.
func stripURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

// Snooze reminds about the task again in a while: it adds a reminder at a
// fixed time, as the Snooze button of a pushed reminder asks. It goes
// through upstream's task update, like a client that reads the task, adds a
// reminder and saves it, so webhooks and the rest hear of it. The caller
// checks that the user may change the task, and dispatches the pending
// events after the commit.
func Snooze(s *xorm.Session, a web.Auth, taskID int64, in time.Duration) (time.Time, error) {
	task := &models.Task{ID: taskID}
	if err := task.ReadOne(s, a); err != nil {
		return time.Time{}, err
	}
	// To the second, as the database keeps it.
	at := time.Now().Add(in).Truncate(time.Second)
	task.Reminders = append(task.Reminders, &models.TaskReminder{Reminder: at})
	return at, task.Update(s, a)
}
