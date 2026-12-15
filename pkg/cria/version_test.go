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

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/hashicorp/go-version"
)

// The magefile turns RELEASE_VERSION into version.Version this way (setVersion
// in magefile.go). It's copied, not shared, to keep Cria out of upstream's
// magefile; update it if setVersion changes.
func asBuilt(releaseVersion string) string {
	return strings.Replace(strings.TrimSpace(releaseVersion), "-g", "-", 1)
}

// minImportVersion is the lowest export version the Vikunja-file import accepts
// (pkg/modules/migration/vikunja-file).
const minImportVersion = "0.20.1+61"

// The image's version must parse for dump restore and Vikunja-file import, and
// exports from Cria must pass the import's minimum version.
func TestImageVersionParses(t *testing.T) {
	versions := []string{
		"v2.8.0-604-g379529bc30+cria.0.1.0",
		"v2.8.0-607-gabcdef1234+cria.0.1.0-3-gabcdef1234",
		"v2.8.0-604-g379529bc30+cria",
		"v2.9.0+cria.1.0.0",
	}
	out, err := exec.CommandContext(t.Context(), "../../.github/cria/ci.sh", "image-version").Output()
	switch {
	case err == nil:
		versions = append(versions, string(out))
	case os.Getenv("GITHUB_ACTIONS") == "true":
		// CI checks out the full history, so this must work there.
		t.Fatalf("ci.sh image-version failed: %v", err)
	default:
		t.Logf("ci.sh image-version unavailable (shallow clone?): %v", err)
	}

	minVersion := version.Must(version.NewVersion(minImportVersion))
	for _, raw := range versions {
		v, err := version.NewVersion(asBuilt(raw))
		if err != nil {
			t.Errorf("%q does not parse: %v", raw, err)
			continue
		}
		if v.LessThan(minVersion) {
			t.Errorf("%q is below the import minimum %s", raw, minImportVersion)
		}
		if !strings.Contains(v.Metadata(), "cria") {
			t.Errorf("%q lost its Cria build metadata: %q", raw, v.Metadata())
		}
	}
}

func TestVersion(t *testing.T) {
	tests := []struct{ build, cria, vikunja string }{
		{"v2.8.0-605-796a41bd54+cria.0.1.0", "0.1.0", "v2.8.0-605-796a41bd54"},
		{"v2.8.0-607-abcdef1234+cria.0.1.0-3-gabcdef1234", "0.1.0-3-gabcdef1234", "v2.8.0-607-abcdef1234"},
		{"v2.8.0-605-796a41bd54+cria", "unreleased", "v2.8.0-605-796a41bd54"},
		{"v2.9.0+cria.1.0.0", "1.0.0", "v2.9.0"},
		{"dev", "dev", "dev"},
		{"v2.8.0+other", "dev", "v2.8.0"},
	}
	for _, tt := range tests {
		c, v := Version(tt.build)
		if c != tt.cria || v != tt.vikunja {
			t.Errorf("Version(%q) = %q, %q; want %q, %q", tt.build, c, v, tt.cria, tt.vikunja)
		}
	}
}
