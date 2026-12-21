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

package groups

import (
	"fmt"
	"net/http"

	"code.vikunja.io/api/pkg/web"
)

// Cria's error codes for groups.
const (
	ErrCodeGroupHoldsNoTasks = 90040
	ErrCodeProjectHasTasks   = 90041
	ErrCodeDefaultProject    = 90042
)

// ErrGroupHoldsNoTasks is a task created in a group, or moved into one.
type ErrGroupHoldsNoTasks struct {
	ProjectID int64
}

func (err *ErrGroupHoldsNoTasks) Error() string {
	return fmt.Sprintf("project %d is a group: it holds lists, not tasks", err.ProjectID)
}

// HTTPError holds the http error description
func (err *ErrGroupHoldsNoTasks) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusConflict, Code: ErrCodeGroupHoldsNoTasks, Message: err.Error()}
}

// ErrProjectHasTasks is a project with tasks that was to become a group.
type ErrProjectHasTasks struct {
	ProjectID int64
}

func (err *ErrProjectHasTasks) Error() string {
	return fmt.Sprintf("project %d has tasks, or has some in the trash: a group holds none", err.ProjectID)
}

// HTTPError holds the http error description
func (err *ErrProjectHasTasks) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusConflict, Code: ErrCodeProjectHasTasks, Message: err.Error()}
}

// ErrDefaultProject is someone's default project that was to become a group.
type ErrDefaultProject struct {
	ProjectID int64
}

func (err *ErrDefaultProject) Error() string {
	return fmt.Sprintf("project %d is someone's default project, where their new tasks go: it can't be a group", err.ProjectID)
}

// HTTPError holds the http error description
func (err *ErrDefaultProject) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusConflict, Code: ErrCodeDefaultProject, Message: err.Error()}
}
