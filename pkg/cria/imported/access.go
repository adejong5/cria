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

package imported

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/builder"
	"xorm.io/xorm"
)

// Who an import adds to a shared project that is here: the rule, and what
// it reads. What an import writes is in imported.go.

// LetInFor is how long after an import the others a project was shared
// with can still be let in by importing themselves. The owner can't see who
// is remembered, so it doesn't last: later, a share is the owner's to give.
const LetInFor = 30 * 24 * time.Hour

// ErrChanged is an import that found the shared lists different, when it
// saved, from what it saw when it started: someone else's import, or a
// change of sharing, came between. Nothing of it is saved.
var ErrChanged = errors.New("a shared list changed while it was imported: nothing was imported, import again")

// ErrAtOnce is what the later of two imports of one account that ran at
// the same time ends with, where the account may be imported again.
// Nothing of it is saved.
var ErrAtOnce = errors.New("another import of this account ran at the same time: nothing was imported, import again")

// ErrAgain is what an import ends with when the account it reads was
// imported before: its lists would all come a second time. Nothing of it
// is saved. An importer adds what allows it again for its service.
var ErrAgain = errors.New("this account was imported before: nothing was imported")

// AccountBrought tells whether an account of a service was imported
// before, by a person who is still here (the record goes with the
// person): me is what the service calls the person.
func AccountBrought(s *xorm.Session, source, me string) (bool, error) {
	return s.Where(builder.Eq{"source": source, "kind": kindAccount, "foreign_id": me}).Exist(&Origin{})
}

// account remembers that the account was imported, in the import's
// transaction, and ends the import with ErrAgain where it was before and
// that is not allowed. Of two imports of one account at once, the second
// fails on the record of the first.
func (i *Import) account(s *xorm.Session, importerID int64) error {
	if i.Me == "" {
		return nil
	}
	if i.Again {
		// In place of the record of the import before.
		record := builder.Eq{"source": i.Source, "kind": kindAccount, "foreign_id": i.Me}
		if _, err := s.Where(record).Delete(&Origin{}); err != nil {
			return fmt.Errorf("recording that the account was imported: %w", err)
		}
	} else {
		brought, err := AccountBrought(s, i.Source, i.Me)
		if err != nil {
			return fmt.Errorf("looking up whether the account was imported before: %w", err)
		}
		if brought {
			return ErrAgain
		}
	}
	if _, err := s.Insert(&Origin{Source: i.Source, Kind: kindAccount, ForeignID: i.Me, UserID: importerID}); err != nil {
		if db.IsUniqueConstraintError(err, "cria_import_origins") {
			// Another import of the account, at the same time, was first.
			// Where a second one is allowed, the next try is it.
			if i.Again {
				return ErrAtOnce
			}
			return ErrAgain
		}
		return fmt.Errorf("recording that the account was imported: %w", err)
	}
	return nil
}

// takeInbox makes the project the import created for the account's inbox
// the person's inbox here, in place of the one they have, which is
// deleted (to the trash, like any list). Only an inbox nothing would be
// lost with is replaced: the person's own, not archived, with no task in
// it (none in the trash either), no list under it, no webhook on it,
// nothing of Cria's own set up for it (a store's departments) and shared
// with nobody.
// Any other stays the inbox, and the imported one is a list like the
// others, called what the service calls it. A person who has no inbox
// gets the imported one.
func (i *Import) takeInbox(s *xorm.Session, importerID int64, res *Result) error {
	if i.Inbox == nil || i.Inbox.ID == 0 {
		return nil
	}
	importer, err := user.GetUserByID(s, importerID)
	if err != nil {
		return fmt.Errorf("reading who imports, for their inbox: %w", err)
	}
	if old := importer.DefaultProjectID; old != 0 && old != i.Inbox.ID {
		project, err := models.GetProjectSimpleByID(s, old)
		switch {
		case models.IsErrProjectDoesNotExist(err):
			// Gone: the person has no inbox.
		case err != nil:
			return fmt.Errorf("reading the inbox %d the person has: %w", old, err)
		default:
			spare, err := spareInbox(s, project, importerID)
			if err != nil {
				return fmt.Errorf("looking whether the inbox %d is empty: %w", old, err)
			}
			if !spare {
				return nil
			}
			if err := project.Delete(s, importer); err != nil {
				return fmt.Errorf("deleting the empty inbox %d: %w", old, err)
			}
		}
	}
	if _, err := s.ID(importerID).Cols("default_project_id").Update(&user.User{DefaultProjectID: i.Inbox.ID}); err != nil {
		return fmt.Errorf("making project %d the person's inbox: %w", i.Inbox.ID, err)
	}
	res.Inbox = true
	log.Infof("[Cria import] %s, user %d: the imported inbox, project %d, is their inbox now", i.Source, importerID, i.Inbox.ID)
	return nil
}

// spareInbox tells whether nothing is lost with a person's inbox: see takeInbox.
func spareInbox(s *xorm.Session, project *models.Project, ownerID int64) (bool, error) {
	if project.OwnerID != ownerID || project.IsArchived {
		return false, nil
	}
	// Nobody adds a task to it between this look and its deletion: one who
	// creates a task takes the same lock.
	if err := models.CriaLockProject(s, project.ID); err != nil {
		return false, err
	}
	for _, in := range []struct {
		of     any
		column string
		// Read with a lock: on MySQL any other read sees the tables as
		// they were when the import's transaction began, and would miss
		// what came since. Where the column has an index: a read that
		// locks rows of a table without one would hold all of that table
		// until the import ends. A share by link that came during the
		// import is the one thing MySQL may miss.
		locked bool
	}{
		// Each by upstream's own model, and whatever the model leaves out
		// by itself is read too: a task in the trash counts.
		{&models.Task{}, "project_id", true},
		{&models.Project{}, "parent_project_id", true},
		{&models.ProjectUser{}, "project_id", true},
		{&models.TeamProject{}, "project_id", true},
		{&models.LinkSharing{}, "project_id", false},
		{&models.Webhook{}, "project_id", true},
	} {
		var ids []int64
		q := s.Table(in.of).Unscoped().Where(builder.Eq{in.column: project.ID}).Cols("id").Limit(1)
		if in.locked {
			q = cria.Locking(q)
		}
		if err := q.Find(&ids); err != nil || len(ids) > 0 {
			return false, err
		}
	}
	// And what Cria's own packages keep for a project: a store's departments.
	holds, err := models.CriaProjectHolds(s, project.ID)
	return !holds, err
}

// SharedProjectsFor tells, of a service's shared projects, which are here already for
// the person who imports: its id there to the project's id here. Those are
// the ones the person can write to, or will be let into (see standing). A
// project that is here for others only is in apart: the person gets a copy
// of their own, as of a project that isn't shared. A project that was
// deleted since is neither, nor one in the trash: the next import brings it
// again. me is what the service calls the person.
func SharedProjectsFor(s *xorm.Session, source string, foreignIDs []string, importerID int64, me string) (here map[string]int64, apart map[string]bool, err error) {
	here, apart = map[string]int64{}, map[string]bool{}
	local := map[string]int64{}
	for _, chunk := range models.CriaChunks(foreignIDs) {
		var rows []*Origin
		err := s.Where(builder.And(
			builder.Eq{"source": source, "kind": kindProject},
			builder.In("foreign_id", chunk),
			builder.In("project_id", liveProjects()),
		)).Find(&rows)
		if err != nil {
			return nil, nil, fmt.Errorf("finding which shared projects are here: %w", err)
		}
		for _, row := range rows {
			local[row.ForeignID] = row.ProjectID
		}
	}
	// Nothing more is read when none is here.
	if len(local) == 0 {
		return here, apart, nil
	}
	access, err := models.CriaUserAccessOf(s, importerID)
	if err != nil {
		return nil, nil, fmt.Errorf("reading what user %d may do: %w", importerID, err)
	}
	standings, err := standingsOf(s, source, me, access, local, time.Now())
	if err != nil {
		return nil, nil, fmt.Errorf("where user %d stands with the shared projects that are here: %w", importerID, err)
	}
	for foreignID, standing := range standings {
		if standing.mayJoin() {
			here[foreignID] = standing.access.Project.ID
		} else {
			apart[foreignID] = true
		}
	}
	return here, apart, nil
}

// Archived tells which of those projects are archived. Archiving a project
// archives those under it, so each says so of itself.
func Archived(s *xorm.Session, projectIDs []int64) (map[int64]bool, error) {
	archived := map[int64]bool{}
	for _, chunk := range models.CriaChunks(projectIDs) {
		var ids []int64
		if err := s.Table("projects").In("id", chunk).And("is_archived = ?", true).Cols("id").Find(&ids); err != nil {
			return nil, fmt.Errorf("finding which projects are archived: %w", err)
		}
		for _, id := range ids {
			archived[id] = true
		}
	}
	return archived, nil
}

// TasksBrought tells which of a service's tasks an import has brought, of
// those named: what the service calls each. Wherever the task is now, in
// the trash too: a task that was moved or deleted here is not brought a
// second time. One that was deleted for good is no longer remembered (the
// Purged hook), and counts as not brought.
func TasksBrought(s *xorm.Session, source string, foreignIDs []string) (map[string]bool, error) {
	brought := map[string]bool{}
	for _, chunk := range models.CriaChunks(foreignIDs) {
		var rows []string
		err := s.Table(&Origin{}).Where(builder.And(
			builder.Eq{"source": source, "kind": kindTask},
			builder.In("foreign_id", chunk),
		)).Cols("foreign_id").Find(&rows)
		if err != nil {
			return nil, fmt.Errorf("finding which tasks an import brought: %w", err)
		}
		for _, id := range rows {
			brought[id] = true
		}
	}
	return brought, nil
}

// standing is where a person stands with a project that is here: what they
// may do with it in their own right, and the record that lets them in, if
// they have no access and one does. It is the one rule for who an import
// adds to a project, asked before the conversion and again when it saves.
type standing struct {
	access *models.CriaProjectAccess
	record *Origin
}

// mayJoin tells whether the person writes to the project, or will once let in
// (or could, if it weren't archived: an archived project takes no writing
// from anyone). Someone the owner lets only read is not let in to write,
// and an instance admin, who may write everywhere, is not one of a
// project's people by that.
func (st *standing) mayJoin() bool {
	if st.access.Has {
		return hasWriteAccess(st.access)
	}
	return st.record != nil
}

// standingsOf tells where a person stands with projects that are here, by
// what the service calls each. local has their ids here. A project that is
// gone, or in the trash, is not in the answer.
//
// Access to a project is access to all below it. So a record lets someone
// into a project only if it has nothing below that they wouldn't get on
// their own: each project below is one they write to already, or one this
// import lets them into as well, by a record of its own that it uses up. A private list its owner moved under a shared
// one stays private.
func standingsOf(s *xorm.Session, source, me string, access *models.CriaUserAccess, local map[string]int64, now time.Time) (map[string]*standing, error) {
	ids := make([]int64, 0, len(local))
	for _, id := range local {
		ids = append(ids, id)
	}
	accesses, err := access.Projects(s, ids)
	if err != nil {
		return nil, err
	}
	standings := make(map[string]*standing, len(local))
	var ask []string
	for foreignID, id := range local {
		projectAccess := accesses[id]
		if projectAccess == nil {
			continue
		}
		standings[foreignID] = &standing{access: projectAccess}
		if !projectAccess.Has && me != "" {
			ask = append(ask, foreignID+"/"+me)
		}
	}
	var roots []int64
	for _, chunk := range models.CriaChunks(ask) {
		records, err := rememberedIn(s, source, chunk, now)
		if err != nil {
			return nil, err
		}
		for key, record := range records {
			st := standings[strings.TrimSuffix(key, "/"+me)]
			if st != nil && st.access.Project.ID == record.ProjectID {
				st.record = record
				roots = append(roots, record.ProjectID)
			}
		}
	}
	closed, err := closedBelow(s, source, me, access, roots, local, now)
	if err != nil {
		return nil, err
	}
	for _, st := range standings {
		if st.record != nil && closed[st.access.Project.ID] {
			st.record = nil
		}
	}
	return standings, nil
}

// closedBelow tells which of the projects have a project below them that
// the import doesn't join as well: one the person neither writes to in
// their own right nor is let into by this import. local has the shared
// projects the service names to the person now, with their ids here.
func closedBelow(s *xorm.Session, source, me string, access *models.CriaUserAccess, roots []int64, local map[string]int64, now time.Time) (map[int64]bool, error) {
	closed := map[int64]bool{}
	// Each project below, to the roots it is below. Upstream keeps every
	// project's ancestors, itself among them at depth 0.
	under := map[int64][]int64{}
	for _, chunk := range models.CriaChunks(roots) {
		var below []*models.ProjectAncestor
		// Those in the trash too: restored, one is below its project again.
		err := s.In("ancestor_id", chunk).And("depth > 0").Find(&below)
		if err != nil {
			return nil, err
		}
		for _, b := range below {
			under[b.ProjectID] = append(under[b.ProjectID], b.AncestorID)
		}
	}
	if len(under) == 0 {
		return closed, nil
	}
	below := make([]int64, 0, len(under))
	for id := range under {
		below = append(below, id)
	}
	accesses, err := access.Projects(s, below)
	if err != nil {
		return nil, err
	}
	remembered := map[int64]bool{}
	for _, chunk := range models.CriaChunks(below) {
		var records []*Origin
		err := s.Where(builder.Eq{"source": source, "kind": kindMember}).In("project_id", chunk).Find(&records)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			// Both sides say so, as for the project itself: the first
			// import saw the person in it, and the service names it to
			// them now, as this project.
			foreignID, theirs := strings.CutSuffix(record.ForeignID, "/"+me)
			if theirs && record.fresh(now) && local[foreignID] == record.ProjectID {
				remembered[record.ProjectID] = true
			}
		}
	}
	for id, above := range under {
		// The rule of standing.mayJoin, so that a project below is open
		// exactly when the import joins it too, and uses its record up. A
		// project in the trash has no access to read, and is closed.
		if projectAccess := accesses[id]; projectAccess != nil {
			open := hasWriteAccess(projectAccess)
			if !projectAccess.Has {
				open = remembered[id]
			}
			if open {
				continue
			}
		}
		for _, root := range above {
			closed[root] = true
		}
	}
	return closed, nil
}

// rememberedIn finds the records that let a person into a project: the
// first import saw them among those it was shared with, not too long ago
// (see fresh). They are asked for many at once, by "<project>/<person>"
// as the service calls them. No more than 500, a piece of CriaChunks.
func rememberedIn(s *xorm.Session, source string, foreignIDs []string, now time.Time) (map[string]*Origin, error) {
	records := map[string]*Origin{}
	if len(foreignIDs) == 0 {
		return records, nil
	}
	var found []*Origin
	err := s.Where(builder.Eq{"source": source, "kind": kindMember}).In("foreign_id", foreignIDs).Find(&found)
	if err != nil {
		return nil, err
	}
	for _, record := range found {
		if record.fresh(now) {
			records[record.ForeignID] = record
		}
	}
	return records, nil
}

// hasWriteAccess tells whether someone may write to a project in their own right.
func hasWriteAccess(access *models.CriaProjectAccess) bool {
	return access.Has && access.Permission >= models.PermissionWrite
}

// Forget deletes the records of who a project was shared with that are too
// old to let anyone in. They name people, by what the service calls them,
// and are kept no longer than they are of use.
//
// The ages are compared here, with fresh as everywhere: there are few such records,
// one for each person of each shared project of a recent import, and kind
// has an index of its own.
func Forget(s *xorm.Session, now time.Time) (int64, error) {
	var records []*Origin
	if err := s.Where("kind = ?", kindMember).Cols("id", "created").Find(&records); err != nil {
		return 0, err
	}
	var old []int64
	for _, record := range records {
		if !record.fresh(now) {
			old = append(old, record.ID)
		}
	}
	var forgotten int64
	for _, chunk := range models.CriaChunks(old) {
		n, err := s.In("id", chunk).Delete(&Origin{})
		if err != nil {
			return forgotten, err
		}
		forgotten += n
	}
	return forgotten, nil
}

// fresh tells whether a record of who a project was shared with still lets
// them in: it is no older than LetInFor. The one place that says so. The
// age is compared here, not by the database, which each keep and compare
// times their own way.
func (o *Origin) fresh(now time.Time) bool {
	return now.Sub(o.Created) <= LetInFor
}
