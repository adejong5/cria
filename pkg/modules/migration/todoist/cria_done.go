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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"code.vikunja.io/api/pkg/config"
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
//
// That list leaves two kinds out, as a rehearsal showed: a task Todoist has
// checked without a time it was completed at, and every task of an archived
// project. Upstream's list has them, among the account's own. So it is read
// too, to its end, for the tasks that are not here by then, and each of
// those is fetched by itself as upstream does. And a completed task's
// comments are in no list: they are asked for, task by task, where a task
// says it has any.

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
// holds the server's one worker for imports for as long as it runs, and
// nothing stops a wait (Migrate is given nothing to be stopped by).
const criaBusyTries = 5

// criaKeyWait is the setting for how many minutes in all one import may
// wait for Todoist. Todoist counts requests by the quarter of an hour, and
// an account with years of tasks, thousands of them fetched one by one,
// takes several of those to read: whoever runs the server says whether
// its imports may wait that long.
const criaKeyWait = config.Key("cria.todoist.wait")

var (
	criaBusyWait = 30 * time.Second
	criaBusyMost = 20 * time.Minute
	// A variable so that a test can make it short.
	criaBusyInAll = func() time.Duration {
		if minutes := criaKeyWait.GetInt(); minutes > 0 {
			return time.Duration(minutes) * time.Minute
		}
		return 30 * time.Minute
	}
)

type criaCompletedPage struct {
	Items      []*item `json:"items"`
	NextCursor string  `json:"next_cursor"`
}

// criaCompleted adds every completed task of the list Todoist documents to
// the tasks of the sync answer, done as Todoist has it. It returns true to
// end upstream's loop over its own list of completed tasks: that loop is
// kept unchanged, so that a sync of upstream merges into it, and no longer
// runs. (An error alone and a break without a condition would leave the
// loop's body unreachable, which go vet reports.) Any request that fails,
// fails the import: a part of the completed tasks is never taken for all
// of them.
//
// A task the sync answer has is left as that has it: open, if it is.
//
// What Todoist gives for one task at a time, the tasks that list leaves out
// and the comments of completed tasks, is read later, by criaOneByOne: when
// it is known which shared projects are here, whose tasks are not asked
// for.
func (s *sync) criaCompleted(headers map[string]string, count *int64) (read bool, err error) {
	// First of all, with the first answer in hand: not an account that was imported before.
	if err := s.criaOnce(); err != nil {
		return false, err
	}
	s.fromLists = map[string]bool{}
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
		err := criaFollow(query, func() (string, error) {
			page := &criaCompletedPage{}
			if err := s.criaGetJSON(apiPrefix+"tasks/completed/by_completion_date?"+query.Encode(), headers, page); err != nil {
				return "", err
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
				s.fromLists[i.ID] = true
				added++
				*count++
				if err := migration.CheckItemCount(*count); err != nil {
					return "", err
				}
			}
			return page.NextCursor, nil
		})
		if err != nil {
			return false, fmt.Errorf("reading the completed tasks: %w", err)
		}
	}
	log.Debugf("[Cria import] %s: %d completed tasks in %d requests", criaSource, added, requests)

	s.completed = added
	return true, nil
}

// criaOneByOne reads what Todoist gives for one completed task at a time:
// the completed tasks its documented list leaves out, and the comments of
// completed tasks. criaBefore calls it when the projects that are here are
// taken out of the answer: held are the tasks the answer had before that,
// by id, and here those projects. Nothing is asked for a task of theirs
// that an earlier import brought: Todoist takes only so many requests in
// a quarter of an hour. One that no import brought is read like any
// other. It returns how many completed tasks were passed over as brought,
// of those the documented list leaves out. headers are what Todoist is asked
// with, and count is the import's count of items, as for criaCompleted.
// Every task it looks at is added to held.
func (s *sync) criaOneByOne(headers map[string]string, count *int64, held map[string]bool, here map[string]int64) (unasked int, err error) {
	rest, err := s.criaRestCompleted(headers, count, held, here)
	if err != nil {
		return 0, err
	}
	s.completed += rest.added
	if err := s.criaCompletedComments(headers, count, rest); err != nil {
		return 0, err
	}
	return rest.unasked, nil
}

// criaRest counts what became of the tasks of the account's own list of
// completions that the answer didn't hold.
type criaRest struct {
	// Fetched and added to the answer.
	added int
	// Of a shared project that is here, and brought by an earlier import:
	// not asked for.
	unasked int
	// Of a project Todoist says is deleted.
	deleted int
	// Of a project the answer has not: nowhere to go.
	homeless int
	// Todoist no longer has the task.
	gone int
	// Of those added, how many the list told whole, with no request each.
	told int
	// What the list told of comments, by the task: the comments themselves
	// where it gave them, and how many the task has.
	notes     map[string][]*note
	noteCount map[string]int
}

// tell keeps what an entry tells of its task's comments: how many it has,
// and the comments themselves where the entry gives more than were kept.
func (rest *criaRest) tell(entry *criaRestEntry) {
	rest.noteCount[entry.TaskID] = max(rest.noteCount[entry.TaskID], entry.NoteCount)
	if told := entry.comments(); len(told) > len(rest.notes[entry.TaskID]) {
		rest.notes[entry.TaskID] = told
	}
}

// criaRestEntry is one completion of the account's own list. Asked to, the
// list tells the whole task with each (annotate_items) and its comments
// (annotate_notes), as its Sync API did. Both are read apart from the
// page, so that one that is not as expected is asked for by itself and
// fails nothing.
type criaRestEntry struct {
	doneItem

	ItemObject json.RawMessage `json:"item_object"`
	Notes      json.RawMessage `json:"notes"`
	NoteCount  int             `json:"note_count"`
}

type criaRestPage struct {
	Items      []*criaRestEntry    `json:"items"`
	Projects   map[string]*project `json:"projects"`
	NextCursor string              `json:"next_cursor"`
}

// criaWholeKeys are what a task Todoist gives by itself always names,
// set or null, of what the import reads of a task. A task the list tells
// without one of them is not that task whole.
var criaWholeKeys = []string{"id", "project_id", "content", "description", "priority", "due", "parent_id", "section_id", "labels", "responsible_uid", "checked", "added_at"}

// whole is the task the entry tells, or nil where it tells none that is
// the entry's own task, in a project, with everything a task fetched by
// itself names: the list is not documented to tell tasks, and one told in
// part would come over without what is missing, and nothing would say so.
func (e *criaRestEntry) whole() *item {
	if len(e.ItemObject) == 0 {
		return nil
	}
	var named map[string]json.RawMessage
	if err := json.Unmarshal(e.ItemObject, &named); err != nil {
		return nil
	}
	for _, key := range criaWholeKeys {
		if _, has := named[key]; !has {
			return nil
		}
	}
	i := &item{}
	if err := json.Unmarshal(e.ItemObject, i); err != nil || i.ID != e.TaskID || i.ProjectID == "" || i.Content == "" {
		return nil
	}
	return i
}

// comments are the comments the entry tells, nil where it tells none.
func (e *criaRestEntry) comments() []*note {
	if len(e.Notes) == 0 {
		return nil
	}
	var notes []*note
	if err := json.Unmarshal(e.Notes, &notes); err != nil {
		return nil
	}
	return criaKeep(notes, func(n *note) bool { return n.ID != "" })
}

// criaRestCompleted adds the completed tasks that Todoist's documented
// list leaves out, from upstream's: the account's own completions, newest
// first, a page at a time, to the end of the list. Most are of tasks that
// are held by now and are passed over. What becomes of each of the others
// is criaRestTask's. The list is asked to tell each task whole, and its
// comments: where it does, nothing more is asked for them.
//
// have is written to: every task of the list is in it afterwards.
func (s *sync) criaRestCompleted(headers map[string]string, count *int64, have map[string]bool, here map[string]int64) (rest criaRest, err error) {
	if s.fromLists == nil {
		s.fromLists = map[string]bool{}
	}
	// The projects a task can go to: upstream's conversion drops a task of any other.
	known := make(map[string]bool, len(s.Projects))
	for _, p := range s.Projects {
		if p != nil {
			known[p.ID] = true
		}
	}
	rest.notes, rest.noteCount = map[string][]*note{}, map[string]int{}
	pages, entries, last, err := s.criaRestPages(headers, func(page *criaRestPage) error {
		// Which of the page's tasks an earlier import brought: asked only
		// of tasks of a shared project that is here, which aren't held. A
		// task that turns out to be in such a project only when it is read
		// (it was moved) is asked about by itself (criaRestTask).
		var brought map[string]bool
		if len(here) > 0 {
			var ask []string
			for _, entry := range page.Items {
				if entry == nil || entry.TaskID == "" || have[entry.TaskID] {
					continue
				}
				if _, isHere := here[entry.ProjectID]; isHere {
					ask = append(ask, entry.TaskID)
				}
			}
			var err error
			if brought, err = criaTasksBrought(ask); err != nil {
				return err
			}
		}
		for _, entry := range page.Items {
			if entry == nil || entry.TaskID == "" {
				continue
			}
			// What the list tells of comments is kept for a completed task
			// that is here from a list, and for no other: those are the ones
			// asked for.
			if have[entry.TaskID] {
				if s.fromLists[entry.TaskID] {
					rest.tell(entry)
				}
				continue
			}
			have[entry.TaskID] = true
			i, err := s.criaRestTask(headers, entry, page.Projects, known, here, brought[entry.TaskID], &rest)
			if err != nil {
				return err
			}
			if i == nil {
				continue
			}
			s.Items = append(s.Items, i)
			s.fromLists[i.ID] = true
			rest.tell(entry)
			rest.added++
			*count++
			if err := migration.CheckItemCount(*count); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return rest, err
	}
	log.Infof("[Cria import] %s: the account's own list had %d completions on %d pages, the last of them on page %d; %d more completed tasks from it, %d of them told whole by it and the others asked for one by one; passed over %d that an earlier import brought to projects that are here, %d of deleted projects, %d of projects the answer has not, %d that Todoist no longer has",
		criaSource, entries, pages, last, rest.added, rest.told, rest.unasked, rest.deleted, rest.homeless, rest.gone)
	return rest, nil
}

// criaRestPages reads the account's own list of completions, a page at a
// time, and gives each page that has entries to each. The list is paged by
// how many entries to pass over, and Todoist passes them over before it
// leaves out what it doesn't show: a page can have far fewer entries than
// were asked for, or none, with more of the list behind it. So the next
// page always begins a whole page further on, however many entries this
// one had, and the list has ended only when criaEmptyPages pages in a row
// were empty. A cursor is followed where Todoist names one, and there the
// list ends with the page that names none.
//
// A list that takes neither answers with the same page whatever is
// asked: where that page isn't full it was all of the list, and that is
// its end.
//
// It fails for a list that has no end: one that answers with the same
// full page twice, names a cursor twice, or has more than criaEntriesMost
// entries. It returns how many pages it asked for, how many entries they
// had, and which of the pages was the last that had any: a list that was
// cut short shows in that.
func (s *sync) criaRestPages(headers map[string]string, each func(page *criaRestPage) error) (pages, entries, last int, err error) {
	before, cursor := "", ""
	cursors := criaCursors{}
	empty := 0
	for offset := 0; ; offset += paginationLimit {
		// Entries are not counted against the limit of an import, tasks are: this ends a list that doesn't.
		if int64(offset) > criaEntriesMost {
			return pages, entries, last, fmt.Errorf("reading the completed tasks: todoist lists more than %d completions", criaEntriesMost)
		}
		query := url.Values{"limit": []string{strconv.Itoa(paginationLimit)}, "annotate_items": []string{"true"}, "annotate_notes": []string{"true"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		} else {
			query.Set("offset", strconv.Itoa(offset))
		}
		page := &criaRestPage{}
		if err := s.criaGetJSON(apiPrefix+"tasks/completed?"+query.Encode(), headers, page); err != nil {
			return pages, entries, last, fmt.Errorf("reading the account's own completed tasks: %w", err)
		}
		pages++
		if len(page.Items) == 0 {
			// One empty page is not the end, a run of them is.
			empty++
			if page.NextCursor == "" && empty >= criaEmptyPages {
				// Said by itself: if Todoist ever leaves more than this out
				// in one stretch, the list was cut short here.
				log.Infof("[Cria import] %s: the account's own list of completions was taken to have ended after %d empty pages in a row; the last page with entries was page %d of the %d asked for", criaSource, empty, last, pages)
				return pages, entries, last, nil
			}
		} else {
			// The same page again: the list doesn't take how many to pass
			// over. A page that isn't full was all of it. A full one has no
			// end this way. A list that does take it can't answer with the
			// same page twice: the next page begins a whole page further on.
			mark := page.fingerprint()
			if mark == before {
				if len(page.Items) < paginationLimit {
					return pages, entries, last, nil
				}
				return pages, entries, last, fmt.Errorf("reading the account's own completed tasks: todoist answered with the same page twice")
			}
			before, empty, last = mark, 0, pages
			entries += len(page.Items)
			if err := each(page); err != nil {
				return pages, entries, last, err
			}
		}
		// Where Todoist names a cursor, the list ends with the page that names none.
		if cursor != "" && page.NextCursor == "" {
			return pages, entries, last, nil
		}
		if page.NextCursor != "" && cursors.again(page.NextCursor) {
			return pages, entries, last, fmt.Errorf("reading the account's own completed tasks: %w", errCriaSamePage)
		}
		cursor = page.NextCursor
	}
}

// fingerprint tells a page from another: how long it is, and its first and last entries.
func (p *criaRestPage) fingerprint() string {
	mark := strconv.Itoa(len(p.Items))
	for _, entry := range p.Items {
		if entry != nil {
			mark += " " + entry.ID + " " + entry.TaskID + " " + entry.CompletedDate.String()
			break
		}
	}
	for n := len(p.Items) - 1; n >= 0; n-- {
		if p.Items[n] != nil {
			return mark + " " + p.Items[n].ID
		}
	}
	return mark
}

// criaRestTask is the task of one entry of the account's own list of
// completions, fetched by itself and done as the entry says, or nil for
// one that is passed over, with why counted in rest. Nothing is asked for
// a task the entry already tells is not brought: one of a project Todoist
// says is deleted (as upstream passes it over), of a shared project that
// is here which an earlier import brought, or of a project the answer has
// not. projects are those the entry's page tells of, known the answer's,
// here the shared ones that are here; brought tells whether an earlier
// import brought the task. A task of a shared project that is here which
// none brought is read like any other: it is created in that project
// (criaImport.task).
func (s *sync) criaRestTask(headers map[string]string, entry *criaRestEntry, projects map[string]*project, known map[string]bool, here map[string]int64, brought bool, rest *criaRest) (*item, error) {
	// Why a task of that project is not brought: the counter for it, or nil
	// for a project it is brought to, or one that isn't told.
	why := func(projectID string) *int {
		_, isHere := here[projectID]
		switch {
		case projectID == "":
			return nil
		case isHere && brought:
			return &rest.unasked
		case isHere:
			return nil
		case !known[projectID]:
			return &rest.homeless
		}
		return nil
	}
	if project := projects[entry.ProjectID]; project != nil && project.IsDeleted {
		rest.deleted++
		return nil, nil
	}
	if counter := why(entry.ProjectID); counter != nil {
		*counter++
		return nil, nil
	}
	i := entry.whole()
	told := i != nil
	if !told {
		i = &item{}
		err := s.criaGetJSON(apiPrefix+"tasks/"+url.PathEscape(entry.TaskID), headers, i)
		var failed *migration.ErrUpstreamRequestFailed
		if errors.As(err, &failed) && failed.StatusCode == http.StatusNotFound {
			rest.gone++
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading completed task %s: %w", entry.TaskID, err)
		}
		if i.ID != entry.TaskID {
			rest.gone++
			return nil, nil
		}
	}
	if i.ProjectID == "" {
		rest.homeless++
		return nil, nil
	}
	// In another project than the list named, or one it didn't name.
	if i.ProjectID != entry.ProjectID {
		// One that is here: whether an import brought the task was not
		// asked with the page's others.
		if _, isHere := here[i.ProjectID]; isHere {
			asked, err := criaTasksBrought([]string{i.ID})
			if err != nil {
				return nil, err
			}
			brought = asked[i.ID]
		}
		if counter := why(i.ProjectID); counter != nil {
			*counter++
			return nil, nil
		}
	}
	// It was completed: so the list says, and when, which the task may not.
	i.Checked = true
	if i.DateCompleted.IsZero() {
		i.DateCompleted = entry.CompletedDate
	}
	if told {
		rest.told++
	}
	return i, nil
}

// criaCursors are the cursors Todoist named for one list. One it names
// again is of a list that would have no end.
type criaCursors map[string]bool

func (c criaCursors) again(cursor string) bool {
	seen := c[cursor]
	c[cursor] = true
	return seen
}

var errCriaSamePage = errors.New("todoist named the same page twice")

// criaFollow reads a list of Todoist's that names a cursor for its next
// page. page reads the one query asks for and returns the cursor that
// page named; criaFollow puts it in query and asks again, until a page
// names none. A cursor named twice is an error: the list would have no end.
func criaFollow(query url.Values, page func() (next string, err error)) error {
	cursors := criaCursors{}
	for {
		next, err := page()
		if err != nil {
			return err
		}
		if next == "" {
			return nil
		}
		if cursors.again(next) {
			return errCriaSamePage
		}
		query.Set("cursor", next)
	}
}

// criaEntriesMost is how many completions of an account are read at most.
const criaEntriesMost = 1_000_000

// criaEmptyPages is how many pages of the account's own list of
// completions are empty in a row before the list is taken to have ended:
// 2,000 entries passed over with none shown.
const criaEmptyPages = 10

type criaCommentsPage struct {
	Results    []*note `json:"results"`
	NextCursor string  `json:"next_cursor"`
}

// criaCompletedComments adds the comments of the completed tasks that
// criaCompleted and criaRestCompleted read, and that are still among the
// answer's, to its notes: the sync answer has those of open tasks only.
// Those the account's own list told (rest) are taken as told. For the
// others a task is asked, where it or that list says it has any.
func (s *sync) criaCompletedComments(headers map[string]string, count *int64, rest criaRest) error {
	// A completed task can be in an archived project's answer as well,
	// with its comments: those are here, and are not asked for again.
	has := make(map[string]bool, len(s.Notes))
	for _, n := range s.Notes {
		if n != nil {
			has[n.ItemID] = true
		}
	}
	added, told := 0, 0
	for _, i := range s.Items {
		if i == nil || !s.fromLists[i.ID] || has[i.ID] {
			continue
		}
		// As told, where the list told all of them: it may tell only some.
		if notes := rest.notes[i.ID]; len(notes) > 0 && len(notes) >= max(i.CriaNoteCount, rest.noteCount[i.ID]) {
			for _, n := range notes {
				n.ItemID = i.ID
				s.Notes = append(s.Notes, n)
				told++
				*count++
				if err := migration.CheckItemCount(*count); err != nil {
					return err
				}
			}
			continue
		}
		if i.CriaNoteCount <= 0 && rest.noteCount[i.ID] <= 0 {
			continue
		}
		query := url.Values{"task_id": []string{i.ID}, "limit": []string{strconv.Itoa(paginationLimit)}}
		err := criaFollow(query, func() (string, error) {
			page := &criaCommentsPage{}
			if err := s.criaGetJSON(apiPrefix+"comments?"+query.Encode(), headers, page); err != nil {
				return "", err
			}
			for _, n := range page.Results {
				if n == nil {
					continue
				}
				// Of this task, whatever the comment says: it was asked for by it.
				n.ItemID = i.ID
				s.Notes = append(s.Notes, n)
				added++
				*count++
				if err := migration.CheckItemCount(*count); err != nil {
					return "", err
				}
			}
			return page.NextCursor, nil
		})
		if err != nil {
			return fmt.Errorf("reading the comments of completed task %s: %w", i.ID, err)
		}
	}
	log.Infof("[Cria import] %s: %d comments of completed tasks told by the account's own list, %d asked for task by task", criaSource, told, added)
	return nil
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
		if wait > criaBusyMost || s.waited+wait > criaBusyInAll() {
			return fmt.Errorf("todoist has too many requests and asks for %s of rest, after %s of it in this import: try the import again later, or let imports wait longer (cria.todoist.wait): %w", wait, s.waited, failed)
		}
		s.waited += wait
		time.Sleep(wait)
	}
}

// criaSaidLimit is how much of an answer that is an error is read.
const criaSaidLimit = 4096
