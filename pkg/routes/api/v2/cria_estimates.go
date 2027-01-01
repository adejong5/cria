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

	"code.vikunja.io/api/pkg/cria/duration"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web"

	"github.com/danielgtaylor/huma/v2"
	"xorm.io/xorm"
)

type criaEstimatesInput struct {
	TaskIDs []int64 `query:"task_ids" required:"true" minItems:"1" maxItems:"250" doc:"Comma-separated ids of the tasks, at most 250."`
}

type criaEstimatesBody struct {
	Body []*duration.OfTask
}

// criaEstimateSettings is what a person has to say about estimates, with
// whether the server makes any.
type criaEstimateSettings struct {
	Enabled bool `json:"enabled" readOnly:"true" doc:"Whether this server has its language model estimate how long tasks take (the setting cria.ai.estimates.enabled, with a model set up). Where it doesn't, no task gets an estimate, whatever wanted says."`
	Wanted  bool `json:"wanted" doc:"Whether the tasks you make are estimated. True until you say otherwise. False: the tasks you made are no longer told to the model for an estimate, and the estimates they had are deleted. Tasks other people made, also in lists you share, go by what they want."`
}

type criaEstimateSettingsInput struct {
	Body criaEstimateSettings
}

// RegisterCriaEstimateRoutes wires the estimates of how long tasks take
// onto the Huma API.
func RegisterCriaEstimateRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-task-estimates-list",
		Summary:     "Get how long several tasks are estimated to take",
		Description: "The server's language model guesses how long each open task takes from its title, notes, list and labels, by itself, some time after the task is made or its words change. This returns what it guessed, for a client to offer as the length when the task is planned: a suggestion, which the person's own choice replaces. Returns an estimate for each requested task you can read that has one, in the order asked. Left out: tasks you can't read or that don't exist, tasks the model hasn't got to yet, tasks that are done or in the trash, tasks made by someone who wants none, and every task on a server that makes no estimates.",
		Method:      http.MethodGet,
		Path:        "/tasks/estimates",
		Tags:        tags,
	}, criaTaskEstimatesList)
	Register(api, huma.Operation{
		OperationID: "cria-ai-estimates-read",
		Summary:     "Get whether your tasks are estimated",
		Description: "Returns whether the server estimates how long tasks take, and whether the user wants the tasks they make estimated. For users: a link share gets an error.",
		Method:      http.MethodGet,
		Path:        "/ai/estimates",
		Tags:        tags,
	}, criaEstimateSettingsRead)
	Register(api, huma.Operation{
		OperationID: "cria-ai-estimates-update",
		Summary:     "Set whether your tasks are estimated",
		Description: "Saves whether the user wants the tasks they make estimated (wanted; enabled is the server's and is ignored). Setting it to false deletes the estimates of the tasks the user made, at once, and the model is no longer told of those tasks for an estimate. Setting it to true again has them estimated as the model has time. For users: a link share gets an error.",
		Method:      http.MethodPut,
		Path:        "/ai/estimates",
		Tags:        tags,
	}, criaEstimateSettingsUpdate)
}

func init() { AddRouteRegistrar(RegisterCriaEstimateRoutes) }

// criaReadableTasks are those of the tasks that the caller can read, in
// the order asked and each once, with the tasks as far as they were read
// (id, project and due date). One permission check for all the tasks'
// projects together. Trashed and missing tasks aren't found, so they are
// left out.
func criaReadableTasks(s *xorm.Session, a web.Auth, ids []int64) (readable []int64, byID map[int64]*models.Task, err error) {
	var tasks []*models.Task
	if err := s.In("id", ids).Cols("id", "project_id", "due_date").Find(&tasks); err != nil {
		return nil, nil, err
	}
	byID = make(map[int64]*models.Task, len(tasks))
	var projectIDs []int64
	for _, task := range tasks {
		byID[task.ID] = task
		if !slices.Contains(projectIDs, task.ProjectID) {
			projectIDs = append(projectIDs, task.ProjectID)
		}
	}
	canRead, err := models.CriaReadableProjects(s, a, projectIDs)
	if err != nil {
		return nil, nil, err
	}
	readable = make([]int64, 0, len(tasks))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		task, found := byID[id]
		if !found || seen[id] {
			continue
		}
		seen[id] = true
		if canRead[task.ProjectID] {
			readable = append(readable, id)
		}
	}
	return readable, byID, nil
}

func criaTaskEstimatesList(ctx context.Context, in *criaEstimatesInput) (*criaEstimatesBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	// What was estimated while the server did is not given out once it
	// is set not to.
	if !duration.Enabled() {
		return &criaEstimatesBody{Body: []*duration.OfTask{}}, nil
	}
	s := db.NewReadSession()
	defer s.Close()

	readable, _, err := criaReadableTasks(s, a, in.TaskIDs)
	if err != nil {
		return nil, translateDomainError(err)
	}
	estimates, err := duration.Many(s, readable)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &criaEstimatesBody{Body: estimates}, nil
}

func criaEstimateSettingsRead(ctx context.Context, _ *struct{}) (*singleBody[criaEstimateSettings], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	wanted, err := duration.Wanted(s, u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaEstimateSettings]{Body: &criaEstimateSettings{Enabled: duration.Enabled(), Wanted: wanted}}, nil
}

func criaEstimateSettingsUpdate(ctx context.Context, in *criaEstimateSettingsInput) (*singleBody[criaEstimateSettings], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := duration.SetWanted(u.ID, in.Body.Wanted); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaEstimateSettings]{Body: &criaEstimateSettings{Enabled: duration.Enabled(), Wanted: in.Body.Wanted}}, nil
}
