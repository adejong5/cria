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
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCriaInfoInCanonicalAPI(t *testing.T) {
	api, err := NewCanonicalAPI()
	require.NoError(t, err)

	item := api.OpenAPI().Paths["/cria/info"]
	require.NotNil(t, item, "GET /cria/info is missing from the OpenAPI document")
	require.NotNil(t, item.Get)
	assert.Equal(t, "cria-info", item.Get.OperationID)
	assert.Equal(t, []string{"cria"}, item.Get.Tags)
}

// Cria's operations are told apart from upstream's by their ID prefix and tag,
// so the two must always go together.
func TestCriaOperationsArePrefixedAndTagged(t *testing.T) {
	api, err := NewCanonicalAPI()
	require.NoError(t, err)

	for path, item := range api.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Get, item.Put, item.Post, item.Delete, item.Patch, item.Head, item.Options, item.Trace} {
			if op == nil {
				continue
			}
			// AutoPatch names a PATCH after its GET: patch-cria-...
			prefixed := strings.HasPrefix(strings.TrimPrefix(op.OperationID, "patch-"), "cria-")
			tagged := slices.Contains(op.Tags, "cria")
			assert.Equal(t, prefixed, tagged, "%s %s: operation ID %q and tags %v disagree", op.Method, path, op.OperationID, op.Tags)
		}
	}
}
