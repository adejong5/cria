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

package apiv2

import (
	"context"
	"net/http"

	"code.vikunja.io/api/pkg/cria/taskevents"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/danielgtaylor/huma/v2"
)

type criaTaskEventInput struct {
	TaskID int64 `path:"task" doc:"The numeric id of the task."`
}

// Named for the API: a schema's name is its Go type's name alone.
type criaTaskCalendarEvent struct {
	taskevents.Status
}

// RegisterCriaTaskEventRoutes wires the state of a task's Google Calendar
// event onto the Huma API.
func RegisterCriaTaskEventRoutes(api huma.API) {
	Register(api, huma.Operation{
		OperationID: "cria-task-calendar-event",
		Summary:     "Get the state of a task's calendar event",
		Description: "A task with a due date that has a time (see the task's schedule) gets an event in the Google calendar of the user who created the task, with the task's other assignees invited by the address of their linked Google account. The event follows the task, never the other way: it starts at the due date and ends at the end date, or 30 minutes later without one; it is deleted with the task or when the time goes; a done task's event stays, with a ✓ before its title; and each occurrence of a repeating task gets its own. The server writes it after the task is saved, so this may say \"pending\" right after a change. Needs read access to the task.",
		Method:      http.MethodGet,
		Path:        "/tasks/{task}/calendar-event",
		Tags:        []string{"cria"},
	}, criaTaskCalendarEventRead)
}

func init() { AddRouteRegistrar(RegisterCriaTaskEventRoutes) }

func criaTaskCalendarEventRead(ctx context.Context, in *criaTaskEventInput) (*singleBody[criaTaskCalendarEvent], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()

	// CanRead loads the task.
	task := &models.Task{ID: in.TaskID}
	can, _, err := task.CanRead(s, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	if !can {
		return nil, errReadForbidden(a)
	}
	// A link share reads as nobody: the link to the event is its owner's.
	var readerID int64
	if u, is := a.(*user.User); is {
		readerID = u.ID
	}
	status, err := taskevents.StatusOf(s, task, readerID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaTaskCalendarEvent]{Body: &criaTaskCalendarEvent{Status: *status}}, nil
}
