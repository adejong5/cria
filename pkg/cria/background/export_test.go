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

package background

import "xorm.io/xorm"

// Forget takes a kind's handler away, for a test that registers it anew.
func Forget(kind string) {
	mu.Lock()
	defer mu.Unlock()
	delete(handlers, kind)
}

// Waiting is how many jobs of a kind are in the queue.
func Waiting(s *xorm.Session, kind string) (int64, error) {
	return s.Where("kind = ?", kind).Count(&Job{})
}

// ForgetSlow has it be as if the model's last answer came in time.
func ForgetSlow() { slow.Store(false) }
