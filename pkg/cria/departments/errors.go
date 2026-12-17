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

package departments

import (
	"fmt"
	"net/http"

	"code.vikunja.io/api/pkg/web"
)

// Cria's error codes for store departments.
const (
	ErrCodeDepartmentDoesNotExist = 90030
	ErrCodeDepartmentExists       = 90031
	ErrCodeInvalidTitle           = 90032
	ErrCodeTooManyDepartments     = 90033
	ErrCodeInvalidOrder           = 90034
)

// ErrDepartmentDoesNotExist is a department that isn't one of the project's.
type ErrDepartmentDoesNotExist struct {
	ID int64
}

func (err *ErrDepartmentDoesNotExist) Error() string {
	return fmt.Sprintf("the project has no department with the id %d", err.ID)
}

// HTTPError holds the http error description
func (err *ErrDepartmentDoesNotExist) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusNotFound, Code: ErrCodeDepartmentDoesNotExist, Message: err.Error()}
}

// ErrDepartmentExists is a title another department of the project has.
type ErrDepartmentExists struct {
	Title string
}

func (err *ErrDepartmentExists) Error() string {
	return fmt.Sprintf("the project already has a department called %q", err.Title)
}

// HTTPError holds the http error description
func (err *ErrDepartmentExists) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusConflict, Code: ErrCodeDepartmentExists, Message: err.Error()}
}

// ErrInvalidTitle is a department title that is empty or too long.
type ErrInvalidTitle struct{}

func (err *ErrInvalidTitle) Error() string {
	return fmt.Sprintf("a department's title has 1 to %d characters", MaxTitle)
}

// HTTPError holds the http error description
func (err *ErrInvalidTitle) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeInvalidTitle, Message: err.Error()}
}

// ErrTooManyDepartments is one department more than a project can have.
type ErrTooManyDepartments struct{}

func (err *ErrTooManyDepartments) Error() string {
	return fmt.Sprintf("a project has at most %d departments", MaxDepartments)
}

// HTTPError holds the http error description
func (err *ErrTooManyDepartments) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeTooManyDepartments, Message: err.Error()}
}

// ErrInvalidOrder is an order that names a department twice, or one that
// isn't the project's.
type ErrInvalidOrder struct {
	ID int64
}

func (err *ErrInvalidOrder) Error() string {
	return fmt.Sprintf("department %d is not one of the project's, or is named twice", err.ID)
}

// HTTPError holds the http error description
func (err *ErrInvalidOrder) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusUnprocessableEntity, Code: ErrCodeInvalidOrder, Message: err.Error()}
}
