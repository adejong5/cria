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

// Package imported remembers where the shared lists an import brought in
// came from, and gives a household its shared lists back: shared with the
// people they were shared with, each task with the person it was for, and
// one copy however many of them import.
package imported

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/ThreeDotsLabs/watermill/message"
	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// What an Origin is of.
const (
	kindProject = "project"
	kindTask    = "task"
	// A person who shared the project where it came from. ForeignID is the
	// project's id there, a slash and the person's.
	// It is gone once it let them in.
	kindMember = "member"
)

// Origin says what a project or a task was, where it was imported from.
type Origin struct {
	ID int64 `xorm:"bigint autoincr not null unique pk"`
	// The service it came from, as its importer names itself.
	Source string `xorm:"varchar(20) not null unique(origin)"`
	Kind   string `xorm:"varchar(20) not null unique(origin) index"`
	// What the service calls it.
	ForeignID string `xorm:"varchar(190) not null unique(origin)"`
	// The project here: the one a task was imported into, for a task.
	ProjectID int64 `xorm:"bigint not null index"`
	// The task here; zero for the other kinds.
	TaskID int64 `xorm:"bigint not null default 0 index"`
	// Who imported it. Zero when that account is deleted.
	UserID  int64     `xorm:"bigint not null index"`
	Created time.Time `xorm:"created not null"`
}

// TableName gives the table its cria_ name.
func (*Origin) TableName() string { return "cria_import_origins" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261228100000",
		Description: "Create cria_import_origins",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Origin{}) //nolint:forbidigo // a brand-new table
		},
	}})
	db.AddCriaTable(&Origin{})

	models.AddCriaTaskHooks(models.CriaTaskHooks{
		Purged: func(s *xorm.Session, taskID int64) error {
			_, err := s.Where("task_id = ?", taskID).Delete(&Origin{})
			return err
		},
	})
	models.AddCriaUserDeleted(func(s *xorm.Session, userID int64) error {
		// The rows stay: a shared project of a deleted user goes to someone
		// else, and is still where it came from.
		_, err := s.Where("user_id = ?", userID).Cols("user_id").Update(&Origin{})
		return err
	})
	name := (&models.ProjectPurgedEvent{}).Name()
	events.RegisterListener(name, &Listener{})

	// Once a day, at a quiet hour.
	models.AddCriaCron("17 3 * * *", func() {
		err := write(func(s *xorm.Session) error {
			_, err := Forget(s, time.Now())
			return err
		})
		if err != nil {
			log.Errorf("[Cria import] Could not forget old records: %s", err)
		}
	})
}

// Listener forgets where a project came from when the project is deleted
// for good. Exported only because the event system takes a named handler.
type Listener struct{}

// Name defines the name of the listener.
func (*Listener) Name() string { return "cria.imported.project.purged" }

// Handle runs for each deleted project.
func (*Listener) Handle(msg *message.Message) error {
	var event struct {
		Project *struct {
			ID int64 `json:"id"`
		} `json:"project"`
	}
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return err
	}
	if event.Project == nil {
		return nil
	}
	return write(func(s *xorm.Session) error {
		_, err := s.Where("project_id = ?", event.Project.ID).Delete(&Origin{})
		return err
	})
}

// write runs a change in a transaction that takes its turn at writing
// before it reads.
func write(change func(s *xorm.Session) error) error {
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := change(s); err != nil {
		_ = s.Rollback()
		return err
	}
	return s.Commit()
}

// LetInFor is how long after an import the others a project was shared
// with can still be let in by importing themselves. The owner can't see who
// is remembered, so it doesn't last: later, a share is the owner's to give.
const LetInFor = 30 * 24 * time.Hour

// ErrChanged is an import that found the shared lists different, when it
// saved, from what it saw when it started: someone else's import, or a
// change of sharing, came between. Nothing of it is saved.
var ErrChanged = errors.New("a shared list changed while it was imported: nothing was imported, import again")

// Here tells, of a service's shared projects, which are here already for
// the person who imports: its id there to the project's id here. Those are
// the ones the person can write to, or will be let into (see standing). A
// project that is here for others only is in apart: the person gets a copy
// of their own, as of a project that isn't shared. A project that was
// deleted since is neither, nor one in the trash: the next import brings it
// again. me is what the service calls the person.
func Here(s *xorm.Session, source string, foreignIDs []string, importerID int64, me string) (here map[string]int64, apart map[string]bool, err error) {
	here, apart = map[string]int64{}, map[string]bool{}
	for _, some := range models.CriaChunks(foreignIDs) {
		var rows []*Origin
		err := s.Where(builder.And(
			builder.Eq{"source": source, "kind": kindProject},
			builder.In("foreign_id", some),
			builder.In("project_id", liveProjects()),
		)).Find(&rows)
		if err != nil {
			return nil, nil, err
		}
		local := make(map[string]int64, len(rows))
		for _, row := range rows {
			local[row.ForeignID] = row.ProjectID
		}
		standings, err := standingsOf(s, source, me, importerID, local)
		if err != nil {
			return nil, nil, err
		}
		for foreignID, standing := range standings {
			if standing.can() {
				here[foreignID] = standing.access.Project.ID
			} else {
				apart[foreignID] = true
			}
		}
	}
	return here, apart, nil
}

// standing is where a person stands with a project that is here: what they
// may do with it in their own right, and the record that lets them in, if
// they have no access and one does. It is the one rule for who an import
// adds to a project, asked before the conversion and again when it saves.
type standing struct {
	access *models.CriaProjectAccess
	record *Origin
}

// can tells whether the person writes to the project, or will once let in
// (or could, if it weren't archived: an archived project takes no writing
// from anyone). Someone the owner lets only read is not let in to write,
// and an instance admin, who may write everywhere, is not one of a
// project's people by that.
func (st *standing) can() bool {
	if st.access.Has {
		return writes(st.access)
	}
	return st.record != nil
}

// standingsOf tells where a person stands with projects that are here, by
// what the service calls each. local has their ids here. A project that is
// gone, or in the trash, is not in the answer.
//
// Access to a project is access to all below it. So a record lets someone
// into a project only if it has nothing below that they wouldn't get on
// their own: each project below is one they write to already, or one they
// are remembered in as well. A private list its owner moved under a shared
// one stays private.
func standingsOf(s *xorm.Session, source, me string, userID int64, local map[string]int64) (map[string]*standing, error) {
	ids := make([]int64, 0, len(local))
	for _, id := range local {
		ids = append(ids, id)
	}
	accesses, err := models.CriaProjectAccesses(s, ids, userID)
	if err != nil {
		return nil, err
	}
	standings := make(map[string]*standing, len(local))
	var ask []string
	for foreignID, id := range local {
		access := accesses[id]
		if access == nil {
			continue
		}
		standings[foreignID] = &standing{access: access}
		if !access.Has && me != "" {
			ask = append(ask, foreignID+"/"+me)
		}
	}
	var roots []int64
	for _, some := range models.CriaChunks(ask) {
		let, err := rememberedIn(s, source, some)
		if err != nil {
			return nil, err
		}
		for key, record := range let {
			st := standings[strings.TrimSuffix(key, "/"+me)]
			if st != nil && st.access.Project.ID == record.ProjectID {
				st.record = record
				roots = append(roots, record.ProjectID)
			}
		}
	}
	closed, err := closedBelow(s, source, me, userID, roots)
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
// the person neither writes to in their own right nor is remembered in.
func closedBelow(s *xorm.Session, source, me string, userID int64, roots []int64) (map[int64]bool, error) {
	closed := map[int64]bool{}
	// Each project below, to the roots it is below. Upstream keeps every
	// project's ancestors, itself among them at depth 0.
	under := map[int64][]int64{}
	for _, some := range models.CriaChunks(roots) {
		var below []*models.ProjectAncestor
		err := s.In("ancestor_id", some).And("depth > 0").And(builder.In("project_id", liveProjects())).Find(&below)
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
	accesses, err := models.CriaProjectAccesses(s, below, userID)
	if err != nil {
		return nil, err
	}
	remembered := map[int64]bool{}
	for _, some := range models.CriaChunks(below) {
		var records []*Origin
		err := s.Where(builder.Eq{"source": source, "kind": kindMember}).In("project_id", some).Find(&records)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			if strings.HasSuffix(record.ForeignID, "/"+me) && time.Since(record.Created) <= LetInFor {
				remembered[record.ProjectID] = true
			}
		}
	}
	for id, above := range under {
		if access := accesses[id]; remembered[id] || (access != nil && writes(access)) {
			continue
		}
		for _, root := range above {
			closed[root] = true
		}
	}
	return closed, nil
}

// rememberedIn finds the records that let a person into a project: the
// first import saw them among those it was shared with, not too long ago.
// The age is compared here, not by the database, which each keep and compare
// times their own way. They are asked for many at once, by "<project>/<person>"
// as the service calls them. No more than 500, a piece of CriaChunks.
func rememberedIn(s *xorm.Session, source string, foreignIDs []string) (map[string]*Origin, error) {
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
		if time.Since(record.Created) <= LetInFor {
			records[record.ForeignID] = record
		}
	}
	return records, nil
}

// writes tells whether someone may write to a project in their own right.
func writes(access *models.CriaProjectAccess) bool {
	return access.Has && access.Permission >= models.PermissionWrite
}

// Forget deletes the records of who a project was shared with that are too
// old to let anyone in. They name people, by what the service calls them,
// and are kept no longer than they are of use.
//
// The ages are compared here, as in rememberedIn: there are few such records,
// one for each person of each shared project of a recent import, and kind
// has an index of its own.
func Forget(s *xorm.Session, now time.Time) (int64, error) {
	var records []*Origin
	if err := s.Where("kind = ?", kindMember).Cols("id", "created").Find(&records); err != nil {
		return 0, err
	}
	var old []int64
	for _, record := range records {
		if now.Sub(record.Created) > LetInFor {
			old = append(old, record.ID)
		}
	}
	var forgotten int64
	for _, some := range models.CriaChunks(old) {
		n, err := s.In("id", some).Delete(&Origin{})
		if err != nil {
			return forgotten, err
		}
		forgotten += n
	}
	return forgotten, nil
}

// liveProjects selects the ids of the projects that are not in the trash.
func liveProjects() *builder.Builder {
	return builder.Select("id").From("projects").Where(builder.IsNull{"deleted_at"})
}

// Label is a label by what it says: an import knows no more of it.
type Label struct {
	Title    string
	HexColor string
}

// Task is a task of a shared project, as the service has it for the person
// who imports.
type Task struct {
	// What the service calls the task.
	ID string
	// What the service calls the person the task is for, or empty.
	Responsible string
	// The task created for it by this import, with its id once it is saved.
	// Nil for a task of a project that was here already.
	Local *models.Task
	// For a task of a project that was here already: what this person's
	// side adds to it.
	Labels    []Label
	Reminders []time.Time
}

// Project is a shared project, as the service has it.
type Project struct {
	// What the service calls the project.
	ID string
	// What the service calls the people it is shared with.
	Members []string
	Tasks   []*Task
	// The project created for it by this import, with its id once it is
	// saved. Nil for one that was here already.
	Local *models.Project
	// The project here, for one that was here already.
	LocalID int64
}

// Import is the shared part of what one person imports from a service.
type Import struct {
	// The service, as its importer names itself.
	Source string
	// What the service calls the person who imports. Empty when it didn't say.
	Me string
	// The shared projects this import created.
	New []*Project
	// The shared projects that were here already, which it left alone.
	Here []*Project
}

// Result counts what Finish did. It holds numbers only: it is logged.
type Result struct {
	// People let into a project that was here already.
	Shares int
	// Tasks that got their assignee.
	Assigned int
	// Labels and reminders added to tasks that were here already.
	Labels, Reminders int
	// Tasks of projects here already that the import couldn't add to: they
	// are not among the tasks the first import brought.
	LeftOut int
}

// Finish does the shared part of an import, in the import's own transaction,
// when its projects and tasks are created and have their ids. For a project
// the import created: it remembers where the project and its tasks came
// from and who it was shared with, and assigns the importing person the
// tasks that were theirs. For a project that was here already: it lets the
// person in if the first import saw them among those the project was shared
// with, and adds their side to the tasks. Nobody is told: an import is not
// news.
//
// Who someone is, is what the service says of the person who imports: they
// signed in to it. Nobody is found by an email address. An address on an
// account here is not always one the server confirmed, and whoever put
// another person's on theirs would be given that person's lists.
func (i *Import) Finish(s *xorm.Session, importerID int64) (Result, error) {
	var res Result
	importer, err := user.GetUserByID(s, importerID)
	if err != nil {
		return res, err
	}
	f := &finishing{Import: i, s: s, importer: importer, res: &res}
	// Where the person stands with the projects that are here, read once
	// and before anything is written.
	local := make(map[string]int64, len(i.Here))
	for _, p := range i.Here {
		local[p.ID] = p.LocalID
	}
	if f.standings, err = standingsOf(s, i.Source, i.Me, importerID, local); err != nil {
		return res, err
	}
	for _, p := range i.New {
		if err := f.created(p); err != nil {
			return res, err
		}
	}
	for _, p := range i.Here {
		if err := f.alreadyHere(p); err != nil {
			return res, err
		}
	}
	log.Infof("[Cria import] %s, user %d: let into %d projects, %d tasks assigned, %d labels and %d reminders added, %d tasks left out",
		i.Source, importerID, res.Shares, res.Assigned, res.Labels, res.Reminders, res.LeftOut)
	return res, nil
}

type finishing struct {
	*Import
	s        *xorm.Session
	importer *user.User
	// The importing person's labels by title in small letters, once read.
	labels map[string]*models.Label
	// Where the importing person stands with the projects that are here, by
	// what the service calls each.
	standings map[string]*standing
	res       *Result
}

// remember writes where things came from, in place of what was written for
// them before. A task may have been written before: one moved, where it came
// from, from a shared project that is here to one this import creates. A
// project is different. What was written for one that is gone, or in the
// trash, makes room; for one that is still here the unique index refuses,
// and with it the whole import: two imports at once that both took a shared
// project for new don't both keep it.
func (f *finishing) remember(kind string, rows []*Origin) error {
	// A service may name something twice. The first one counts.
	seen := make(map[string]bool, len(rows))
	once := make([]*Origin, 0, len(rows))
	for _, o := range rows {
		if !seen[o.ForeignID] {
			seen[o.ForeignID] = true
			once = append(once, o)
		}
	}
	for _, batch := range models.CriaChunks(once) {
		ids := make([]string, 0, len(batch))
		for _, o := range batch {
			o.Source, o.Kind, o.UserID = f.Source, kind, f.importer.ID
			ids = append(ids, o.ForeignID)
		}
		stale := builder.And(builder.Eq{"source": f.Source, "kind": kind}, builder.In("foreign_id", ids))
		if kind == kindProject {
			stale = stale.And(builder.NotIn("project_id", liveProjects()))
		}
		if _, err := f.s.Where(stale).Delete(&Origin{}); err != nil {
			return err
		}
		if _, err := f.s.Insert(&batch); err != nil {
			if db.IsUniqueConstraintError(err, "cria_import_origins") {
				return ErrChanged
			}
			return err
		}
	}
	return nil
}

// share lets a user write to a project that was shared with them where it
// came from, unless they own it or have a share of their own already. Upstream's ProjectUser.Create does the same and
// sends an event, which this leaves out.
func (f *finishing) share(project *models.Project, u *user.User) error {
	if project.OwnerID == u.ID {
		return nil
	}
	exists, err := f.s.Where("project_id = ? AND user_id = ?", project.ID, u.ID).Exist(&models.ProjectUser{})
	if err != nil || exists {
		return err
	}
	if _, err := f.s.Insert(&models.ProjectUser{ProjectID: project.ID, UserID: u.ID, Permission: models.PermissionWrite}); err != nil {
		return err
	}
	f.res.Shares++
	// Who got which project: ids only, so that it can be traced.
	log.Infof("[Cria import] %s: user %d was let into project %d of user %d, who shared it with them there", f.Source, u.ID, project.ID, project.OwnerID)
	return nil
}

// assign makes the importing person the assignee of tasks, and returns
// those it did.
func (f *finishing) assign(projectID int64, taskIDs []int64) ([]int64, error) {
	assigned, err := models.CriaAssignQuietly(f.s, projectID, f.importer, taskIDs)
	f.res.Assigned += len(assigned)
	return assigned, err
}

// created finishes a shared project this import created.
func (f *finishing) created(p *Project) error {
	if p.Local == nil || p.Local.ID == 0 {
		return nil
	}
	if err := f.remember(kindProject, []*Origin{{ForeignID: p.ID, ProjectID: p.Local.ID}}); err != nil {
		return err
	}

	// The others it was shared with are remembered, for when they import
	// themselves.
	var others []*Origin
	for _, member := range p.Members {
		if member != "" && member != f.Me {
			others = append(others, &Origin{ForeignID: p.ID + "/" + member, ProjectID: p.Local.ID})
		}
	}
	if err := f.remember(kindMember, others); err != nil {
		return err
	}

	origins := make([]*Origin, 0, len(p.Tasks))
	var mine []int64
	for _, t := range p.Tasks {
		if t.Local == nil || t.Local.ID == 0 {
			continue
		}
		origins = append(origins, &Origin{ForeignID: t.ID, ProjectID: p.Local.ID, TaskID: t.Local.ID})
		if f.Me != "" && t.Responsible == f.Me {
			mine = append(mine, t.Local.ID)
		}
	}
	if err := f.remember(kindTask, origins); err != nil {
		return err
	}
	// The tasks are new: nothing has read them yet, so nothing is marked
	// as changed.
	_, err := f.assign(p.Local.ID, mine)
	return err
}

// alreadyHere adds this person's side to a project someone imported before.
func (f *finishing) alreadyHere(p *Project) error {
	// Here said the project is here for this person. If it no longer is,
	// what the import left out of its own lists would be lost: nothing is
	// saved, and the next try gives the person a copy of their own.
	st := f.standings[p.ID]
	if st == nil || st.access.Project.ID != p.LocalID || !st.can() {
		return ErrChanged
	}
	project := st.access.Project
	shares := f.res.Shares
	let, err := f.letIn(st)
	if err != nil {
		return err
	}
	if !let {
		return ErrChanged
	}
	if project.IsArchived {
		// The person can see the archive now. Nothing is added to it: an
		// archived project takes no writing.
		f.res.LeftOut += len(p.Tasks)
		if f.res.Shares > shares {
			return models.CriaProjectChanged(f.s, project.ID)
		}
		return nil
	}
	here, known, err := f.tasksHere(project.ID, p.Tasks)
	if err != nil {
		return err
	}
	has, err := f.read(known)
	if err != nil {
		return err
	}

	add := &additions{}
	for _, t := range p.Tasks {
		taskID, isHere := here[t.ID]
		if !isHere {
			f.res.LeftOut++
			continue
		}
		if err := f.addTo(add, has, taskID, t); err != nil {
			return err
		}
	}

	for _, some := range models.CriaChunks(add.labels) {
		if _, err := f.s.Insert(&some); err != nil {
			return err
		}
	}
	for _, some := range models.CriaChunks(add.reminders) {
		if _, err := f.s.Insert(&some); err != nil {
			return err
		}
	}
	f.res.Labels += len(add.labels)
	f.res.Reminders += len(add.reminders)
	assigned, err := f.assign(project.ID, add.assign)
	if err != nil {
		return err
	}
	// Once for the project, whatever was written.
	touched := make([]int64, 0, len(add.changed)+len(assigned))
	touched = append(append(touched, add.changed...), assigned...)
	if len(touched) > 0 {
		return models.CriaTasksChanged(f.s, project.ID, touched)
	}
	if f.res.Shares > shares {
		return models.CriaProjectChanged(f.s, project.ID)
	}
	return nil
}

// letIn lets the importing person into a project that is here, if they are
// not in it yet: the first import remembered them among those the project
// was shared with, within LetInFor. Both sides then say so: that import saw
// them, and the service now gave the project to them. False when another
// import used the record meanwhile.
func (f *finishing) letIn(st *standing) (bool, error) {
	if st.access.Has {
		return true, nil
	}
	// The record is used once, and by one import: someone whose share is
	// taken away here since doesn't get it back by importing again. Deleted
	// by its id, and counted: of two imports at once, one uses it.
	used, err := f.s.ID(st.record.ID).Delete(&Origin{})
	if err != nil || used == 0 {
		return false, err
	}
	// Once for a project the service names twice.
	st.access.Permission, st.access.Has = models.PermissionWrite, true
	return true, f.share(st.access.Project, f.importer)
}

// tasksHere finds which of the service's tasks are tasks of the project
// here: what the service calls each to its id here, and those ids. Only
// tasks that still are in the project, and not in the trash: one moved
// since to where this person may not write is left alone.
func (f *finishing) tasksHere(projectID int64, tasks []*Task) (here map[string]int64, known []int64, err error) {
	ids := make([]string, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	here = make(map[string]int64, len(ids))
	inProject := builder.Select("id").From("tasks").Where(builder.Eq{"project_id": projectID}.And(builder.IsNull{"deleted_at"}))
	for _, some := range models.CriaChunks(ids) {
		var rows []*Origin
		err := f.s.Where(builder.And(
			builder.Eq{"source": f.Source, "kind": kindTask},
			builder.In("foreign_id", some),
			builder.In("task_id", inProject),
		)).Find(&rows)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			here[row.ForeignID] = row.TaskID
			known = append(known, row.TaskID)
		}
	}
	return here, known, nil
}

// additions is what a later import adds to the tasks of one project.
type additions struct {
	labels    []*models.LabelTask
	reminders []*models.TaskReminder
	// The tasks the importing person becomes the assignee of.
	assign []int64
	// The tasks that got a label or a reminder.
	changed []int64
}

// addTo collects what this person's side of a task adds to the task here.
func (f *finishing) addTo(add *additions, has *onTasks, taskID int64, t *Task) error {
	before := len(add.labels) + len(add.reminders)

	for _, l := range t.Labels {
		key := sameTitle(l.Title)
		if key == "" || has.labels[taskID][key] {
			continue
		}
		label, err := f.label(l)
		if err != nil {
			return err
		}
		has.label(taskID, key)
		add.labels = append(add.labels, &models.LabelTask{LabelID: label.ID, TaskID: taskID})
	}

	assignees := has.assignees[taskID]
	theirs := false
	for _, id := range assignees {
		theirs = theirs || id == f.importer.ID
	}
	// Whoever was assigned here since the first import stays.
	if len(assignees) == 0 && f.Me != "" && t.Responsible == f.Me {
		add.assign = append(add.assign, taskID)
		// Also for the task named a second time.
		has.assignees[taskID] = []int64{f.importer.ID}
		theirs = true
	}

	// A reminder here is the task's, not one person's: everyone who follows
	// the task gets it. So this person's reminders are only added to a task
	// that is theirs or nobody's.
	if theirs || len(assignees) == 0 {
		for _, moment := range t.Reminders {
			if moment.IsZero() || has.reminders[taskID][moment.Unix()] {
				continue
			}
			has.reminder(taskID, moment.Unix())
			add.reminders = append(add.reminders, &models.TaskReminder{TaskID: taskID, Reminder: moment})
		}
	}
	if len(add.labels)+len(add.reminders) > before {
		add.changed = append(add.changed, taskID)
	}
	return nil
}

// onTasks is what tasks here have already: who is assigned, which label
// titles in small letters, and at which moments a reminder.
type onTasks struct {
	assignees map[int64][]int64
	labels    map[int64]map[string]bool
	reminders map[int64]map[int64]bool
}

func (o *onTasks) label(taskID int64, title string) {
	if o.labels[taskID] == nil {
		o.labels[taskID] = map[string]bool{}
	}
	o.labels[taskID][title] = true
}

func (o *onTasks) reminder(taskID, unix int64) {
	if o.reminders[taskID] == nil {
		o.reminders[taskID] = map[int64]bool{}
	}
	o.reminders[taskID][unix] = true
}

// read reads what tasks have, a few statements for all of them.
func (f *finishing) read(taskIDs []int64) (*onTasks, error) {
	has := &onTasks{assignees: map[int64][]int64{}, labels: map[int64]map[string]bool{}, reminders: map[int64]map[int64]bool{}}
	for _, some := range models.CriaChunks(taskIDs) {
		var assigned []*models.TaskAssginee
		if err := f.s.In("task_id", some).Find(&assigned); err != nil {
			return nil, err
		}
		for _, a := range assigned {
			has.assignees[a.TaskID] = append(has.assignees[a.TaskID], a.UserID)
		}

		var titles []struct {
			TaskID int64  `xorm:"task_id"`
			Title  string `xorm:"title"`
		}
		err := f.s.Table("label_tasks").Join("INNER", "labels", "labels.id = label_tasks.label_id").
			In("label_tasks.task_id", some).Cols("label_tasks.task_id", "labels.title").Find(&titles)
		if err != nil {
			return nil, err
		}
		for _, row := range titles {
			has.label(row.TaskID, sameTitle(row.Title))
		}

		var reminders []*models.TaskReminder
		if err := f.s.In("task_id", some).Find(&reminders); err != nil {
			return nil, err
		}
		for _, r := range reminders {
			has.reminder(r.TaskID, r.Reminder.Unix())
		}
	}
	return has, nil
}

// sameTitle is what two label titles that count as the same have in common:
// the letters, whatever their size, without the space around them.
func sameTitle(title string) string {
	return strings.ToLower(strings.TrimSpace(title))
}

// label finds the importing person's label of a title, or creates it.
func (f *finishing) label(l Label) (*models.Label, error) {
	if f.labels == nil {
		var mine []*models.Label
		if err := f.s.Where("created_by_id = ?", f.importer.ID).OrderBy("id").Find(&mine); err != nil {
			return nil, err
		}
		f.labels = make(map[string]*models.Label, len(mine))
		for _, label := range mine {
			if key := sameTitle(label.Title); f.labels[key] == nil {
				f.labels[key] = label
			}
		}
	}
	title := strings.TrimSpace(l.Title)
	key := sameTitle(title)
	if label, mine := f.labels[key]; mine {
		return label, nil
	}
	label := &models.Label{Title: title, HexColor: l.HexColor}
	if err := label.Create(f.s, f.importer); err != nil {
		return nil, err
	}
	f.labels[key] = label
	return label, nil
}
