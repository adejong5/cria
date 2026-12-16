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
	"html"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

var (
	stripTags = bluemonday.StrictPolicy()
	// Where a block ends, the text goes on after a space.
	blockEnd = regexp.MustCompile(`(?i)</(p|div|li|h[1-6]|blockquote|pre|tr|td)>|<br\s*/?>`)
)

// PlainText is a description's or comment's text without its markup, on
// one line.
func PlainText(markup string) string {
	markup = blockEnd.ReplaceAllString(markup, " $0")
	return strings.Join(strings.Fields(html.UnescapeString(stripTags.Sanitize(markup))), " ")
}
