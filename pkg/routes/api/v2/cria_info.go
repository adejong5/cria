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

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/version"

	"github.com/danielgtaylor/huma/v2"
)

// Cria's routes live in this package, in cria_*.go files, so that they are in
// the canonical OpenAPI document and the generated client. Their logic lives
// in pkg/cria. See docs/cria/backend.md.

type criaInfoBody struct {
	Body struct {
		Version        string `json:"version" doc:"Cria's version: a release like \"0.1.0\", \"unreleased\" for a build before the first release, or \"dev\" for a local build." example:"0.1.0"`
		VikunjaVersion string `json:"vikunja_version" doc:"The Vikunja version Cria is built on, as upstream's git describe." example:"v2.8.0-605-796a41bd54"`
	}
}

// RegisterCriaInfoRoutes wires GET /cria/info onto the Huma API.
func RegisterCriaInfoRoutes(api huma.API) {
	Register(api, huma.Operation{
		OperationID: "cria-info",
		Summary:     "Cria version",
		Description: "Cria's version and the Vikunja version it is built on. Upstream's GET /info reports the full build string.",
		Method:      http.MethodGet,
		Path:        "/cria/info",
		Tags:        []string{"cria"},
	}, criaInfo)
}

func init() { AddRouteRegistrar(RegisterCriaInfoRoutes) }

func criaInfo(_ context.Context, _ *struct{}) (*criaInfoBody, error) {
	out := &criaInfoBody{}
	out.Body.Version, out.Body.VikunjaVersion = cria.Version(version.Version)
	return out, nil
}
