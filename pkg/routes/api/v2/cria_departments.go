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
	"errors"
	"net/http"

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/departments"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"github.com/danielgtaylor/huma/v2"
	"xorm.io/xorm"
)

// Named for the API: a schema's name is its Go type's name alone.
type criaStoreDepartment struct {
	departments.Department
}

type criaTaskDepartment struct {
	departments.TaskDepartment
}

type criaDepartmentSuggestion struct {
	Item       string               `json:"item" doc:"The item name the title was read as: lower case, without spaces or punctuation around its words, and without common English plural endings, so \"Eggs\" and \"egg\" are one item. A key, not a word to show: \"cookies\" reads as \"cooky\". Empty for a title that is no item name: nothing but punctuation, or over 100 characters."`
	Department *criaStoreDepartment `json:"department,omitempty" doc:"The department suggested for the item: the one a task with this item name was last put in, in this project, or else the language model's pick. Left out when there is none: ask the user."`
	Source     string               `json:"source,omitempty" enum:"remembered,model" doc:"Where the suggestion is from: remembered by the project, or picked by the language model. Left out without a suggestion."`
}

type criaDepartmentsInput struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the project."`
}

type criaDepartmentInput struct {
	ProjectID    int64 `path:"project" doc:"The numeric id of the project."`
	DepartmentID int64 `path:"department" doc:"The numeric id of the department."`
}

type criaDepartmentCreateInput struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the project."`
	Body      criaStoreDepartment
}

type criaDepartmentUpdateInput struct {
	ProjectID    int64 `path:"project" doc:"The numeric id of the project."`
	DepartmentID int64 `path:"department" doc:"The numeric id of the department."`
	Body         criaStoreDepartment
}

type criaDepartmentOrder struct {
	DepartmentIDs []int64 `json:"department_ids" required:"true" maxItems:"100" doc:"Ids of the project's departments, in walking order. Departments left out follow, in the order they had."`
}

type criaDepartmentOrderInput struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the project."`
	Body      criaDepartmentOrder
}

type criaDepartmentsBody struct {
	Body []*criaStoreDepartment
}

type criaStores struct {
	ProjectIDs []int64 `json:"project_ids" nullable:"false" doc:"The ids of the projects that have departments."`
}

type criaDepartmentSuggestInput struct {
	ProjectID int64  `path:"project" doc:"The numeric id of the project."`
	Title     string `query:"title" required:"true" minLength:"1" maxLength:"250" doc:"The title of the task, like \"milk\"."`
}

type criaProjectTaskDepartmentsInput struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the project."`
	PageParams
	Done bool `query:"done" doc:"Also the departments of done tasks. Without it, only those of open tasks."`
}

type criaProjectTaskDepartmentsBody struct {
	Body Paginated[*criaTaskDepartment]
}

type criaTaskDepartmentInput struct {
	TaskID int64 `path:"task" doc:"The numeric id of the task."`
}

type criaTaskDepartmentUpdateInput struct {
	TaskID int64 `path:"task" doc:"The numeric id of the task."`
	Body   criaTaskDepartment
}

// RegisterCriaDepartmentRoutes wires store departments onto the Huma API.
func RegisterCriaDepartmentRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-stores-list",
		Summary:     "List which projects are stores",
		Description: "The ids of the projects with departments, of those the user can read: which lists are shopping lists, in one request. Not paginated.",
		Method:      http.MethodGet,
		Path:        "/stores",
		Tags:        tags,
	}, criaStoresList)
	Register(api, huma.Operation{
		OperationID: "cria-departments-list",
		Summary:     "List a project's departments",
		Description: "A project with departments is a store: its tasks are the shopping list, and the departments are in the order the store is walked. Returns them in that order; none for a project that is no store. Needs read access to the project.",
		Method:      http.MethodGet,
		Path:        "/projects/{project}/departments",
		Tags:        tags,
	}, criaDepartmentsList)
	Register(api, huma.Operation{
		OperationID: "cria-departments-create",
		Summary:     "Add a department to a project",
		Description: "The new department comes last. Its title must differ from the project's other departments, whatever the case (409 otherwise). A project has at most 100. Needs write access to the project.",
		Method:      http.MethodPost,
		Path:        "/projects/{project}/departments",
		Tags:        tags,
	}, criaDepartmentsCreate)
	Register(api, huma.Operation{
		OperationID: "cria-departments-update",
		Summary:     "Rename a department",
		Description: "Only the title changes; the place in the order is set by the order endpoint. There is no route to read one department, and so no PATCH: the list has them all. Needs write access to the project.",
		Method:      http.MethodPut,
		Path:        "/projects/{project}/departments/{department}",
		Tags:        tags,
	}, criaDepartmentsUpdate)
	Register(api, huma.Operation{
		OperationID: "cria-departments-delete",
		Summary:     "Delete a department",
		Description: "Its tasks are left without a department, and the item names remembered for it are forgotten. Needs write access to the project.",
		Method:      http.MethodDelete,
		Path:        "/projects/{project}/departments/{department}",
		Tags:        tags,
	}, criaDepartmentsDelete)
	Register(api, huma.Operation{
		OperationID: "cria-departments-order",
		Summary:     "Put a project's departments in order",
		Description: "The departments named come first, in the order given; any left out follow in the order they had. Naming one twice, or one of another project, is refused (422). Returns the project's departments in the new order. Needs write access to the project.",
		Method:      http.MethodPut,
		Path:        "/projects/{project}/departments/order",
		Tags:        tags,
	}, criaDepartmentsOrder)
	Register(api, huma.Operation{
		OperationID: "cria-departments-suggest",
		Summary:     "Suggest a department for a task title",
		Description: "The department a task with the same item name was last put in, in this project: set a task's department once, and the next \"milk\" is suggested the same one. Titles are compared as item names, so \"Eggs\", \"eggs \" and \"egg\" are one. For a name the project remembers nothing for, a server with a language model asks it to pick one of the project's departments, for a user who can write to the project. That takes some seconds, and longer while the model is busy with other questions; the answer is kept for ten minutes, so asking again is quick. `source` says which of the two it was. Without an answer from the model there is no suggestion, and no error. Nothing is changed: the client sets the department it accepts, which is then remembered. Needs read access to the project.",
		Method:      http.MethodGet,
		Path:        "/projects/{project}/departments/suggest",
		Tags:        tags,
	}, criaDepartmentsSuggest)
	Register(api, huma.Operation{
		OperationID: "cria-departments-tasks",
		Summary:     "Get the departments of a project's tasks",
		Description: "For the list view, in one request: the department of each task of the project that has one, by task id, paginated. Tasks without a department are left out, as are done tasks unless asked for. Needs read access to the project.",
		Method:      http.MethodGet,
		Path:        "/projects/{project}/departments/tasks",
		Tags:        tags,
	}, criaDepartmentsTasks)

	Register(api, huma.Operation{
		OperationID: "cria-task-department-read",
		Summary:     "Get a task's department",
		Description: "department_id is 0 for a task in no department. Needs read access to the task.",
		Method:      http.MethodGet,
		Path:        "/tasks/{task}/department",
		Tags:        tags,
	}, criaTaskDepartmentRead)
	Register(api, huma.Operation{
		OperationID: "cria-task-department-update",
		Summary:     "Put a task in a department",
		Description: "The department must be one of the task's project (404 otherwise). The project remembers it for the task's title, replacing what it remembered before, for the suggest endpoint. A task moved to another project loses its department. Needs write access to the task.",
		Method:      http.MethodPut,
		Path:        "/tasks/{task}/department",
		Tags:        tags,
	}, criaTaskDepartmentUpdate)
	Register(api, huma.Operation{
		OperationID: "cria-task-department-delete",
		Summary:     "Take a task out of its department",
		Description: "What the project remembers for the task's title stays; only putting such a task in another department replaces it. Needs write access to the task.",
		Method:      http.MethodDelete,
		Path:        "/tasks/{task}/department",
		Tags:        tags,
	}, criaTaskDepartmentDelete)
}

func init() { AddRouteRegistrar(RegisterCriaDepartmentRoutes) }

func criaStoreDepartments(list []*departments.Department) []*criaStoreDepartment {
	out := make([]*criaStoreDepartment, 0, len(list))
	for _, d := range list {
		out = append(out, &criaStoreDepartment{Department: *d})
	}
	return out
}

// criaProjectRead refuses someone who can't read the project.
func criaProjectRead(s *xorm.Session, a web.Auth, projectID int64) error {
	can, _, err := (&models.Project{ID: projectID}).CanRead(s, a)
	if err != nil {
		return translateDomainError(err)
	}
	if !can {
		return errReadForbidden(a)
	}
	return nil
}

// criaProjectWrite refuses someone who can't write to the project.
func criaProjectWrite(s *xorm.Session, a web.Auth, projectID int64) error {
	can, err := (&models.Project{ID: projectID}).CanWrite(s, a)
	if err != nil {
		return translateDomainError(err)
	}
	if !can {
		return huma.Error403Forbidden("forbidden")
	}
	return nil
}

// criaInProject runs a change to a project's departments, for someone who
// can write to the project, in one transaction.
func criaInProject[T any](ctx context.Context, projectID int64, change func(s *xorm.Session) (T, error)) (out T, err error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return out, err
	}
	// A write session: the check and the reads come before the write.
	s, err := db.NewWriteSession()
	if err != nil {
		return out, translateDomainError(err)
	}
	defer s.Close()
	if err := criaProjectWrite(s, a, projectID); err != nil {
		_ = s.Rollback()
		return out, err
	}
	out, err = change(s)
	if err != nil {
		_ = s.Rollback()
		return out, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return out, translateDomainError(err)
	}
	return out, nil
}

func criaStoresList(ctx context.Context, _ *struct{}) (*singleBody[criaStores], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	ids, err := departments.Stores(s, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaStores]{Body: &criaStores{ProjectIDs: ids}}, nil
}

func criaDepartmentsList(ctx context.Context, in *criaDepartmentsInput) (*criaDepartmentsBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	if err := criaProjectRead(s, a, in.ProjectID); err != nil {
		return nil, err
	}
	list, err := departments.List(s, in.ProjectID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &criaDepartmentsBody{Body: criaStoreDepartments(list)}, nil
}

func criaDepartmentsCreate(ctx context.Context, in *criaDepartmentCreateInput) (*singleBody[criaStoreDepartment], error) {
	d, err := criaInProject(ctx, in.ProjectID, func(s *xorm.Session) (*departments.Department, error) {
		return departments.Create(s, in.ProjectID, in.Body.Title)
	})
	if err != nil {
		return nil, err
	}
	return &singleBody[criaStoreDepartment]{Body: &criaStoreDepartment{Department: *d}}, nil
}

func criaDepartmentsUpdate(ctx context.Context, in *criaDepartmentUpdateInput) (*singleBody[criaStoreDepartment], error) {
	d, err := criaInProject(ctx, in.ProjectID, func(s *xorm.Session) (*departments.Department, error) {
		return departments.Rename(s, in.ProjectID, in.DepartmentID, in.Body.Title)
	})
	if err != nil {
		return nil, err
	}
	return &singleBody[criaStoreDepartment]{Body: &criaStoreDepartment{Department: *d}}, nil
}

func criaDepartmentsDelete(ctx context.Context, in *criaDepartmentInput) (*emptyBody, error) {
	_, err := criaInProject(ctx, in.ProjectID, func(s *xorm.Session) (struct{}, error) {
		return struct{}{}, departments.Delete(s, in.ProjectID, in.DepartmentID)
	})
	if err != nil {
		return nil, err
	}
	return &emptyBody{}, nil
}

func criaDepartmentsOrder(ctx context.Context, in *criaDepartmentOrderInput) (*criaDepartmentsBody, error) {
	list, err := criaInProject(ctx, in.ProjectID, func(s *xorm.Session) ([]*departments.Department, error) {
		return departments.Reorder(s, in.ProjectID, in.Body.DepartmentIDs)
	})
	if err != nil {
		return nil, err
	}
	return &criaDepartmentsBody{Body: criaStoreDepartments(list)}, nil
}

func criaDepartmentsSuggest(ctx context.Context, in *criaDepartmentSuggestInput) (*singleBody[criaDepartmentSuggestion], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	if err := criaProjectRead(s, a, in.ProjectID); err != nil {
		return nil, err
	}
	suggestion, err := departments.Suggest(s, in.ProjectID, in.Title)
	if err != nil {
		return nil, translateDomainError(err)
	}
	out := &criaDepartmentSuggestion{Item: suggestion.Item}
	if suggestion.Department != nil {
		out.Department = &criaStoreDepartment{Department: *suggestion.Department}
		out.Source = "remembered"
		return &singleBody[criaDepartmentSuggestion]{Body: out}, nil
	}
	if suggestion.Item == "" || !ai.Enabled() {
		return &singleBody[criaDepartmentSuggestion]{Body: out}, nil
	}
	// The model is asked for a user who can put the task there: it answers
	// one question at a time, for everyone.
	who, isUser := a.(*user.User)
	if !isUser {
		return &singleBody[criaDepartmentSuggestion]{Body: out}, nil
	}
	// An archived project takes no tasks, which upstream says as an error:
	// that is no error of asking for a suggestion, and there is none.
	can, err := (&models.Project{ID: in.ProjectID}).CanWrite(s, a)
	if err != nil && !models.IsErrProjectIsArchived(err) {
		return nil, translateDomainError(err)
	}
	if !can || err != nil {
		return &singleBody[criaDepartmentSuggestion]{Body: out}, nil
	}
	all, err := departments.List(s, in.ProjectID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	// The model can take its time: the database is let go of first.
	s.Close()
	// Without the model's answer there is no suggestion, as without a model.
	guessed, err := departments.GuessOnce(ctx, who.ID, in.ProjectID, all, in.Title)
	switch {
	case err == nil && guessed != nil:
		out.Department = &criaStoreDepartment{Department: *guessed}
		out.Source = "model"
	case err == nil, ctx.Err() != nil, errors.As(err, new(*ai.ErrUnavailable)), errors.As(err, new(*ai.ErrNotConfigured)):
		// No answer, which package ai has said why, or nobody left to hear one.
	default:
		// Something else went wrong: said here, so that it doesn't pass for "no suggestion".
		log.Errorf("[Cria AI] Guessing a department in project %d failed: %s", in.ProjectID, err)
	}
	return &singleBody[criaDepartmentSuggestion]{Body: out}, nil
}

func criaDepartmentsTasks(ctx context.Context, in *criaProjectTaskDepartmentsInput) (*criaProjectTaskDepartmentsBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	if err := criaProjectRead(s, a, in.ProjectID); err != nil {
		return nil, err
	}
	rows, total, err := departments.OfProject(s, in.ProjectID, in.Done, in.Page, in.PerPage)
	if err != nil {
		return nil, translateDomainError(err)
	}
	items := make([]*criaTaskDepartment, 0, len(rows))
	for _, row := range rows {
		items = append(items, &criaTaskDepartment{TaskDepartment: *row})
	}
	return &criaProjectTaskDepartmentsBody{Body: NewPaginated(items, total, in.Page, in.PerPage)}, nil
}

func criaTaskDepartmentRead(ctx context.Context, in *criaTaskDepartmentInput) (*singleBody[criaTaskDepartment], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()

	// CanRead loads the task, project included.
	task := &models.Task{ID: in.TaskID}
	can, _, err := task.CanRead(s, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	if !can {
		return nil, errReadForbidden(a)
	}
	row, err := departments.OfTask(s, task)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaTaskDepartment]{Body: &criaTaskDepartment{TaskDepartment: *row}}, nil
}

// criaOnTask runs a change to a task's department, for someone who can
// write to the task, in one transaction.
func criaOnTask(ctx context.Context, taskID int64, change func(s *xorm.Session) error) error {
	a, err := authFromCtx(ctx)
	if err != nil {
		return err
	}
	// A write session: the check and the reads come before the write.
	s, err := db.NewWriteSession()
	if err != nil {
		return translateDomainError(err)
	}
	defer s.Close()
	can, err := (&models.Task{ID: taskID}).CanUpdate(s, a)
	if err != nil {
		_ = s.Rollback()
		return translateDomainError(err)
	}
	if !can {
		_ = s.Rollback()
		return huma.Error403Forbidden("forbidden")
	}
	if err := change(s); err != nil {
		_ = s.Rollback()
		return translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return translateDomainError(err)
	}
	return nil
}

func criaTaskDepartmentUpdate(ctx context.Context, in *criaTaskDepartmentUpdateInput) (*singleBody[criaTaskDepartment], error) {
	var row *departments.TaskDepartment
	err := criaOnTask(ctx, in.TaskID, func(s *xorm.Session) (err error) {
		row, err = departments.Set(s, in.TaskID, in.Body.DepartmentID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &singleBody[criaTaskDepartment]{Body: &criaTaskDepartment{TaskDepartment: *row}}, nil
}

func criaTaskDepartmentDelete(ctx context.Context, in *criaTaskDepartmentInput) (*emptyBody, error) {
	if err := criaOnTask(ctx, in.TaskID, func(s *xorm.Session) error {
		return departments.Clear(s, in.TaskID)
	}); err != nil {
		return nil, err
	}
	return &emptyBody{}, nil
}
