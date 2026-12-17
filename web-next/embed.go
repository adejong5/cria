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

// Package webnext holds the build of Cria's web app, for the server to serve.
package webnext

import "embed"

// Files is the build (`pnpm build` here writes dist/). Without a build it
// holds only dist/.gitkeep, which keeps every `go build` working; the server
// then has no app to serve at /.
//
// all: is required to include files starting with _ or ., which the build
// emits.
//
//go:embed all:dist
var Files embed.FS
