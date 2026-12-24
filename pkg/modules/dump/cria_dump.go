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

package dump

// CriaWithSettings is whether a dump holds the server's settings: its config
// file and its VIKUNJA_ environment. Upstream's dump always does. With
// Cria's tables in a dump, that would be the key beside what it opens: the
// access to linked Google accounts, and the push keys beside the
// subscriptions. So a dump leaves them out, and holds them only when it is
// asked to, with the dump command's --with-config.
var CriaWithSettings bool

// criaSettingsLeftOut is what a dump without the settings logs where
// upstream's dumps the config file.
const criaSettingsLeftOut = "The config file and the environment are left out of this dump: keep them somewhere else, or dump with --with-config."
