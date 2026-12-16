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

package taskevents

import (
	"time"

	"code.vikunja.io/api/pkg/db"
)

// EventsOf reads the task's rows, oldest first.
func EventsOf(taskID int64) ([]*Event, error) {
	s := db.NewReadSession()
	defer s.Close()
	var rows []*Event
	return rows, s.Where("task_id = ?", taskID).Asc("id").Find(&rows)
}

// MakeDue makes every row that waits for another try due now.
func MakeDue() error {
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()
	if _, err := s.Where("pending = ?", true).Cols("next_try").Update(&Event{NextTry: time.Now().Add(-time.Minute)}); err != nil {
		return err
	}
	return s.Commit()
}

// Store is store: it saves a row as it was changed since it was read.
func Store(row *Event) error { return store(row) }

// ErrChanged is errChanged.
var ErrChanged = errChanged
