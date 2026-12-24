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
	"slices"
	"time"

	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"

	"github.com/danielgtaylor/huma/v2"
)

type criaScheduleInput struct {
	TaskID int64 `path:"task" doc:"The numeric id of the task."`
}

type criaScheduleUpdateInput struct {
	TaskID int64 `path:"task" doc:"The numeric id of the task."`
	Body   schedule.Schedule
}

type criaSchedulesInput struct {
	TaskIDs []int64 `query:"task_ids" required:"true" minItems:"1" maxItems:"250" doc:"Comma-separated ids of the tasks, at most 250."`
}

type criaSchedulesBody struct {
	Body []*schedule.Schedule
}

// RegisterCriaTaskScheduleRoutes wires a task's Cria schedule onto the Huma API.
func RegisterCriaTaskScheduleRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-task-schedule-read",
		Summary:     "Get a task's schedule",
		Description: "Whether the task's due date has a time, and its recurrence rule. A task without a saved schedule returns the defaults: all-day, no rule. Needs read access to the task.",
		Method:      http.MethodGet,
		Path:        "/tasks/{task}/schedule",
		Tags:        tags,
	}, criaTaskScheduleRead)
	Register(api, huma.Operation{
		OperationID: "cria-task-schedule-update",
		Summary:     "Set a task's schedule",
		Description: "Replaces the task's schedule. A recurrence rule clears the task's repeat_after and repeat_mode, so only one kind of repeat ever applies. When the task is marked done, the rule moves its due, start and end dates and reminders to the next occurrence and reopens it; when the rule has run out, the task stays done. Needs write access to the task.",
		Method:      http.MethodPut,
		Path:        "/tasks/{task}/schedule",
		Tags:        tags,
	}, criaTaskScheduleUpdate)
	Register(api, huma.Operation{
		OperationID: "cria-task-schedule-delete",
		Summary:     "Remove a task's schedule",
		Description: "Back to the defaults: an all-day due date and no recurrence rule. Needs write access to the task.",
		Method:      http.MethodDelete,
		Path:        "/tasks/{task}/schedule",
		Tags:        tags,
	}, criaTaskScheduleDelete)
	Register(api, huma.Operation{
		OperationID: "cria-task-schedules-list",
		Summary:     "Get the schedules of several tasks",
		Description: "For list views, in one request. Returns a schedule for each requested task you can read, in the order asked; tasks you can't read, and ones that don't exist, are left out.",
		Method:      http.MethodGet,
		Path:        "/tasks/schedules",
		Tags:        tags,
	}, criaTaskSchedulesList)
}

func init() { AddRouteRegistrar(RegisterCriaTaskScheduleRoutes) }

func criaTaskScheduleRead(ctx context.Context, in *criaScheduleInput) (*singleBody[schedule.Schedule], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewSession()
	defer s.Close()

	// CanRead loads the task, due date included.
	task := &models.Task{ID: in.TaskID}
	can, _, err := task.CanRead(s, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	if !can {
		return nil, errReadForbidden(a)
	}
	sch, err := schedule.Get(s, in.TaskID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	schedule.MarkStalled([]*schedule.Schedule{sch}, map[int64]time.Time{in.TaskID: task.DueDate}, time.Now())
	return &singleBody[schedule.Schedule]{Body: sch}, nil
}

func criaTaskScheduleUpdate(ctx context.Context, in *criaScheduleUpdateInput) (*singleBody[schedule.Schedule], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	// A write session: the check and the reads come before the write, and
	// the task's row is locked for it.
	s, err := db.NewWriteSession()
	if err != nil {
		return nil, translateDomainError(err)
	}
	defer s.Close()
	defer events.CleanupPending(s)

	can, err := (&models.Task{ID: in.TaskID}).CanUpdate(s, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	if !can {
		return nil, huma.Error403Forbidden("forbidden")
	}
	sch := in.Body
	sch.TaskID = in.TaskID
	if err := schedule.Save(s, a, &sch); err != nil {
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	events.DispatchPending(ctx, s)
	return &singleBody[schedule.Schedule]{Body: &sch}, nil
}

func criaTaskScheduleDelete(ctx context.Context, in *criaScheduleInput) (*emptyBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	// A write session: the check and the reads come before the write, and
	// the task's row is locked for it.
	s, err := db.NewWriteSession()
	if err != nil {
		return nil, translateDomainError(err)
	}
	defer s.Close()
	defer events.CleanupPending(s)

	can, err := (&models.Task{ID: in.TaskID}).CanUpdate(s, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	if !can {
		return nil, huma.Error403Forbidden("forbidden")
	}
	if err := schedule.Delete(s, in.TaskID); err != nil {
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	events.DispatchPending(ctx, s)
	return &emptyBody{}, nil
}

func criaTaskSchedulesList(ctx context.Context, in *criaSchedulesInput) (*criaSchedulesBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewSession()
	defer s.Close()

	// One permission check for all the tasks' projects together. Trashed and missing
	// tasks aren't found, so they are left out.
	var tasks []*models.Task
	if err := s.In("id", in.TaskIDs).Cols("id", "project_id", "due_date").Find(&tasks); err != nil {
		return nil, translateDomainError(err)
	}
	projectOf := make(map[int64]int64, len(tasks))
	due := make(map[int64]time.Time, len(tasks))
	var projectIDs []int64
	for _, task := range tasks {
		projectOf[task.ID] = task.ProjectID
		due[task.ID] = task.DueDate
		if !slices.Contains(projectIDs, task.ProjectID) {
			projectIDs = append(projectIDs, task.ProjectID)
		}
	}
	canRead, err := models.CriaReadableProjects(s, a, projectIDs)
	if err != nil {
		return nil, translateDomainError(err)
	}
	readable := make([]int64, 0, len(tasks))
	seen := make(map[int64]bool, len(in.TaskIDs))
	for _, id := range in.TaskIDs {
		projectID, found := projectOf[id]
		if !found || seen[id] {
			continue
		}
		seen[id] = true
		if canRead[projectID] {
			readable = append(readable, id)
		}
	}
	schedules, err := schedule.GetMany(s, readable)
	if err != nil {
		return nil, translateDomainError(err)
	}
	schedule.MarkStalled(schedules, due, time.Now())
	return &criaSchedulesBody{Body: schedules}, nil
}
