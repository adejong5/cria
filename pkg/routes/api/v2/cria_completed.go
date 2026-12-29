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

	"code.vikunja.io/api/pkg/cria/completed"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"

	"github.com/danielgtaylor/huma/v2"
)

type criaCompletedInput struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the list."`
}

type criaCompletedDeleteInput struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the list."`
	// The maximum and the default are completed.MaxAtOnce, which a tag
	// can't name: TestCriaCompletedTasks holds the two together.
	Limit int `query:"limit" minimum:"1" maximum:"100" default:"100" doc:"The most tasks to delete in this request."`
}

type criaCompletedCount struct {
	Count int64 `json:"count" doc:"How many completed tasks the list has. Tasks of the lists under it, and tasks in the trash, are not counted."`
}

type criaCompletedDeleted struct {
	Deleted int64 `json:"deleted" doc:"How many tasks this request moved to the trash."`
	Left    int64 `json:"left" doc:"How many completed tasks the list still has. Ask again until this is 0."`
}

// RegisterCriaCompletedRoutes wires deleting a list's completed tasks onto the Huma API.
func RegisterCriaCompletedRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-project-completed-count",
		Summary:     "Count a list's completed tasks",
		Description: "How many completed tasks the list itself has: what deleting them all would delete. Needs read access to the list.",
		Method:      http.MethodGet,
		Path:        "/projects/{project}/completed-tasks",
		Tags:        tags,
	}, criaCompletedCountRead)
	Register(api, huma.Operation{
		OperationID:   "cria-project-completed-delete",
		Summary:       "Delete a list's completed tasks",
		Description:   "Moves the list's completed tasks to the trash, the oldest first, at most `limit` in one request (100 at most): repeat it until `left` is 0. A task that was opened again or moved while the request ran is left alone. Each task is deleted as one deleted by hand, with its webhook event, and can be restored from the trash for as long as the trash keeps tasks. Tasks of the lists under this one are not touched. Needs write access to the list.",
		Method:        http.MethodDelete,
		Path:          "/projects/{project}/completed-tasks",
		DefaultStatus: http.StatusOK,
		Tags:          tags,
	}, criaCompletedDelete)
}

func init() { AddRouteRegistrar(RegisterCriaCompletedRoutes) }

func criaCompletedCountRead(ctx context.Context, in *criaCompletedInput) (*singleBody[criaCompletedCount], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewSession()
	defer s.Close()
	if err := criaProjectRead(s, a, in.ProjectID); err != nil {
		return nil, err
	}
	count, err := completed.Count(s, in.ProjectID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaCompletedCount]{Body: &criaCompletedCount{Count: count}}, nil
}

func criaCompletedDelete(ctx context.Context, in *criaCompletedDeleteInput) (*singleBody[criaCompletedDeleted], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	// A write session: the check and the reads come before the writes.
	s, err := db.NewWriteSession()
	if err != nil {
		return nil, translateDomainError(err)
	}
	defer s.Close()
	defer events.CleanupPending(s)

	if err := criaProjectWrite(s, a, in.ProjectID); err != nil {
		_ = s.Rollback()
		return nil, err
	}
	deleted, left, err := completed.Delete(s, a, in.ProjectID, in.Limit)
	if err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	events.DispatchPending(ctx, s)
	return &singleBody[criaCompletedDeleted]{Body: &criaCompletedDeleted{Deleted: deleted, Left: left}}, nil
}
