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

package cria

import "strings"

// Version splits a build's version string (version.Version) into Cria's
// version and the Vikunja version it is built on.
//
// Images carry upstream's `git describe` with Cria's version as semver build
// metadata (see "Releases" in docs/cria/contributing.md):
//
//	v2.8.0-605-796a41bd54+cria.0.1.0  →  "0.1.0", "v2.8.0-605-796a41bd54"
//	v2.8.0-605-796a41bd54+cria        →  "unreleased", "v2.8.0-605-796a41bd54"
//
// Anything else, such as a local "dev" build, is a "dev" build of Cria.
func Version(build string) (cria, vikunja string) {
	vikunja, meta, _ := strings.Cut(build, "+")
	switch {
	case meta == "cria":
		return "unreleased", vikunja
	case strings.HasPrefix(meta, "cria."):
		return strings.TrimPrefix(meta, "cria."), vikunja
	default:
		return "dev", vikunja
	}
}
