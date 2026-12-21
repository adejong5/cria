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

	"code.vikunja.io/api/pkg/cria/groups"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web/handler"

	"github.com/danielgtaylor/huma/v2"
	"xorm.io/xorm"
)

// Named for the API: a schema's name is its Go type's name alone.
type criaGroup struct {
	groups.Group
}

type criaNewGroup struct {
	Title    string `json:"title" required:"true" minLength:"1" maxLength:"250" doc:"The group's name."`
	HexColor string `json:"hex_color,omitempty" maxLength:"7" doc:"The group's colour, as a project's."`
}

type criaGroupsInput struct {
	ProjectIDs []int64 `query:"project_ids" required:"true" minItems:"1" maxItems:"250" doc:"Comma-separated ids of the projects to ask about, at most 250."`
}

type criaGroupsBody struct {
	Body []*criaGroup
}

type criaGroupCreateInput struct {
	Body criaNewGroup
}

type criaGroupInput struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the project."`
}

func init() { AddRouteRegistrar(RegisterCriaGroupRoutes) }

// RegisterCriaGroupRoutes wires groups of lists onto the Huma API.
func RegisterCriaGroupRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-groups-list",
		Summary:     "Say which projects are groups",
		Description: "A group is a project that holds other projects (its lists) and no tasks of its own. Returns those of the given projects that are groups, in no order. Projects the user can't read, or that don't exist, are left out.",
		Method:      http.MethodGet,
		Path:        "/cria/groups",
		Tags:        tags,
	}, criaGroupsList)
	Register(api, huma.Operation{
		OperationID: "cria-groups-create",
		Summary:     "Create a group",
		Description: "Creates a project that is a group from the start, owned by the user, and returns the project. Put a project into it by setting that project's `parent_project_id`. Everything else about a group (its name, its place, sharing, archiving, deleting) goes through the project endpoints.",
		Method:      http.MethodPost,
		Path:        "/cria/groups",
		Tags:        tags,
	}, criaGroupsCreate)
	Register(api, huma.Operation{
		OperationID: "cria-groups-make",
		Summary:     "Turn a project into a group",
		Description: "From then on the project takes no tasks: creating one in it, or moving one into it, answers 409. The project must hold no tasks, those in the trash counted, and be no one's default project (409 otherwise). Nothing changes for a project that is a group already. Needs admin access to the project.",
		Method:      http.MethodPut,
		Path:        "/projects/{project}/group",
		Tags:        tags,
	}, criaGroupsMake)
	Register(api, huma.Operation{
		OperationID: "cria-groups-unmake",
		Summary:     "Turn a group back into a list",
		Description: "The project takes tasks again. The projects inside it stay inside it. Nothing changes for a project that is no group. Needs admin access to the project.",
		Method:      http.MethodDelete,
		Path:        "/projects/{project}/group",
		Tags:        tags,
	}, criaGroupsUnmake)
}

func criaGroupsList(ctx context.Context, in *criaGroupsInput) (*criaGroupsBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()

	// The groups first: there are few, and only they need the permission check.
	found, err := groups.Among(s, in.ProjectIDs)
	if err != nil {
		return nil, translateDomainError(err)
	}
	ids := make([]int64, 0, len(found))
	for _, g := range found {
		ids = append(ids, g.ProjectID)
	}
	canRead, err := models.CriaReadableProjects(s, a, ids)
	if err != nil {
		return nil, translateDomainError(err)
	}
	out := make([]*criaGroup, 0, len(found))
	for _, g := range found {
		if canRead[g.ProjectID] {
			out = append(out, &criaGroup{Group: *g})
		}
	}
	return &criaGroupsBody{Body: out}, nil
}

func criaGroupsCreate(ctx context.Context, in *criaGroupCreateInput) (*singleBody[models.Project], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	project := &models.Project{Title: in.Body.Title, HexColor: in.Body.HexColor}
	if err := handler.DoCreate(ctx, &groups.New{Project: project}, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.Project]{Body: project}, nil
}

// criaGroupChange runs a change to whether a project is a group, for
// someone who is admin of the project.
func criaGroupChange(ctx context.Context, projectID int64, change func(s *xorm.Session, projectID int64) error) (*emptyBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	can, err := criaInSession(func(s *xorm.Session) (bool, error) {
		can, err := (&models.Project{ID: projectID}).IsAdmin(s, a)
		if err != nil || !can {
			return false, err
		}
		return true, change(s, projectID)
	})
	if err != nil {
		return nil, translateDomainError(err)
	}
	if !can {
		return nil, huma.Error403Forbidden("forbidden")
	}
	return &emptyBody{}, nil
}

func criaGroupsMake(ctx context.Context, in *criaGroupInput) (*emptyBody, error) {
	return criaGroupChange(ctx, in.ProjectID, groups.Make)
}

func criaGroupsUnmake(ctx context.Context, in *criaGroupInput) (*emptyBody, error) {
	return criaGroupChange(ctx, in.ProjectID, groups.Unmake)
}

// criaInSession runs a change in a transaction that takes its turn at
// writing before it reads, and commits it unless it fails or is refused.
func criaInSession(change func(s *xorm.Session) (bool, error)) (bool, error) {
	s, err := db.NewWriteSession()
	if err != nil {
		return false, err
	}
	defer s.Close()
	done, err := change(s)
	if err != nil || !done {
		_ = s.Rollback()
		return false, err
	}
	return true, s.Commit()
}
