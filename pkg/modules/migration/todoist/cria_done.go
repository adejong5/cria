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

package todoist

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/modules/migration"
)

// The completed tasks. Upstream reads them from a list Todoist doesn't
// document (tasks/completed), which has only what the account's own person
// completed, a task for every time a repeating one was done (under the id
// of the task that is still open) and, for each, no more than its id: the
// task is then fetched by itself. With that an open task came over done
// and twice, the completed tasks of a shared project differed with who
// imported, and all but the newest were left behind.
//
// Cria reads the list Todoist documents, tasks/completed/by_completion_date:
// whole tasks, of everyone in a shared project, a repeating one only when
// it was completed for good. It answers for no more than three months at
// once, so it is asked window by window, from when the account began.

// criaWindow is how much time one request asks for: Todoist takes up to
// three months, and no month is shorter than 28 days.
const criaWindow = 89 * 24 * time.Hour

// criaTodoistBegan is from when completed tasks are asked for where the
// answer doesn't say when the account began: no account is older.
var criaTodoistBegan = time.Date(2007, time.January, 1, 0, 0, 0, 0, time.UTC)

// criaBusyTries is how often one request is made at most when Todoist says
// it has too many (429). Todoist says how long to wait: criaBusyWait is
// waited where it doesn't. Where it asks for more than criaBusyMost at
// once, or the waits of one import come to more than criaBusyInAll, the
// import fails at once, with that said, and is for another time: an import
// holds one of the server's workers for as long as it runs.
const criaBusyTries = 5

var (
	criaBusyWait  = 30 * time.Second
	criaBusyMost  = 5 * time.Minute
	criaBusyInAll = 30 * time.Minute
)

type criaCompletedPage struct {
	Items      []*item `json:"items"`
	NextCursor string  `json:"next_cursor"`
}

// criaCompleted adds every completed task to the tasks of the sync answer,
// done as Todoist has it. It returns true to end upstream's loop over its
// own list of completed tasks: that loop is kept unchanged, so that a sync
// of upstream merges into it, and no longer runs. (An error alone and a
// break without a condition would leave the loop's body unreachable, which
// go vet reports.) Any request that fails, fails the import: a part of the
// completed tasks is never taken for all of them.
//
// A task the sync answer has is left as that has it: open, if it is.
func (s *sync) criaCompleted(headers map[string]string, count *int64) (read bool, err error) {
	have := make(map[string]bool, len(s.Items))
	for _, i := range s.Items {
		if i != nil {
			have[i.ID] = true
		}
	}

	since := criaTodoistBegan
	if s.User != nil && s.User.JoinedAt.After(since) {
		// A day of room for whatever zone that moment is told in.
		since = s.User.JoinedAt.Add(-24 * time.Hour)
	}
	// And past now, for a clock that is behind Todoist's.
	end := time.Now().Add(24 * time.Hour)
	added, requests := 0, 0
	for ; since.Before(end); since = since.Add(criaWindow) {
		query := url.Values{
			"since": []string{since.UTC().Format(time.RFC3339)},
			"until": []string{since.Add(criaWindow).UTC().Format(time.RFC3339)},
			"limit": []string{strconv.Itoa(paginationLimit)},
		}
		for {
			page := &criaCompletedPage{}
			if err := s.criaGetJSON(apiPrefix+"tasks/completed/by_completion_date?"+query.Encode(), headers, page); err != nil {
				return false, fmt.Errorf("reading the completed tasks: %w", err)
			}
			requests++
			for _, i := range page.Items {
				// Once, also where two windows both have it.
				if i == nil || i.ID == "" || have[i.ID] {
					continue
				}
				have[i.ID] = true
				// It is in this list: it is done, whatever else it says.
				i.Checked = true
				s.Items = append(s.Items, i)
				added++
				*count++
				if err := migration.CheckItemCount(*count); err != nil {
					return false, err
				}
			}
			if page.NextCursor == "" {
				break
			}
			query.Set("cursor", page.NextCursor)
		}
	}
	s.completed = added
	log.Debugf("[Cria import] %s: %d completed tasks in %d requests", criaSource, added, requests)
	return true, nil
}

// criaGetJSON reads one answer of Todoist's. Anything but a 200 is an
// error, with what Todoist said of it. When Todoist has too many requests
// it is asked again, after as long as it says, within what an import may
// wait in all.
func (s *sync) criaGetJSON(address string, headers map[string]string, into any) error {
	for try := 1; ; try++ {
		resp, err := migration.DoGetWithHeaders(address, headers)
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusOK {
			err = migration.DecodeJSONLimited(resp.Body, into, migration.MaxResponseBytes)
			resp.Body.Close()
			return err
		}
		said, _ := io.ReadAll(io.LimitReader(resp.Body, criaSaidLimit))
		resp.Body.Close()
		failed := migration.NewErrUpstreamRequestFailed("todoist", resp.StatusCode, string(said))
		if resp.StatusCode != http.StatusTooManyRequests || try == criaBusyTries {
			return failed
		}
		wait := criaBusyWait
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds >= 0 {
			wait = time.Duration(seconds) * time.Second
		}
		if wait > criaBusyMost || s.waited+wait > criaBusyInAll {
			return fmt.Errorf("todoist has too many requests and asks for %s of rest, after %s of it in this import: try the import again later: %w", wait, s.waited, failed)
		}
		s.waited += wait
		time.Sleep(wait)
	}
}

// criaSaidLimit is how much of an answer that is an error is read.
const criaSaidLimit = 4096
