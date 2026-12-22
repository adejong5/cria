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

package speech

// SetLanguage names the language clips are in, and returns the way back.
func SetLanguage(language string) (restore func()) {
	old := keyLanguage.GetString()
	keyLanguage.Set(language)
	return func() { keyLanguage.Set(old) }
}

// SetURL names another address, and returns the way back.
func SetURL(address string) (restore func()) {
	old := keyURL.GetString()
	keyURL.Set(address)
	return func() { keyURL.Set(old) }
}

// SetModel names another model, and returns the way back.
func SetModel(model string) (restore func()) {
	old := keyModel.GetString()
	keyModel.Set(model)
	return func() { keyModel.Set(old) }
}
