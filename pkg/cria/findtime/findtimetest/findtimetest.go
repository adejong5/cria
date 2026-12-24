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

// Package findtimetest is for the tests of packages that find times
// through findtime.
package findtimetest

import (
	"testing"

	"code.vikunja.io/api/pkg/cria/findtime/internal/often"
)

// ForgetAsks forgets how often anyone had times found. Times are found
// for one person only so often in a few minutes, and tests ask often, all
// at one made-up minute. That limit is what keeps someone from mapping
// out another person's days by asking again and again, so this does
// nothing of the kind outside a test: there it panics.
func ForgetAsks() {
	if !testing.Testing() {
		panic("findtimetest: ForgetAsks is for tests")
	}
	often.Forget()
}
