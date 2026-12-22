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

	"code.vikunja.io/api/pkg/cria/ai"

	"github.com/danielgtaylor/huma/v2"
)

// A name of its own in the API's schemas: upstream has a "Status" already.
type criaAI struct {
	ai.Status
}

type criaAIStatusBody struct {
	Body criaAI
}

// RegisterCriaAIRoutes wires the AI routes onto the Huma API.
func RegisterCriaAIRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-ai-status",
		Summary:     "Get how the AI stands",
		Description: "Whether this server has a language model set up, and whether the model server answers and has the model. Clients show the AI features only while `ready` is true. Everything else works without it. For users: a link share gets an error.",
		Method:      http.MethodGet,
		Path:        "/ai",
		Tags:        tags,
	}, criaAIStatus)
}

func init() { AddRouteRegistrar(RegisterCriaAIRoutes) }

func criaAIStatus(ctx context.Context, _ *struct{}) (*criaAIStatusBody, error) {
	// For users: a link share isn't told how the server is set up.
	if _, err := criaUser(ctx); err != nil {
		return nil, err
	}
	return &criaAIStatusBody{Body: criaAI{Status: ai.CurrentStatus(ctx)}}, nil
}
