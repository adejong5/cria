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
	"fmt"
	"slices"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/utils"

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
	// An account of the service that was imported: ForeignID is what the
	// service calls the person, and there is no project.
	kindAccount = "account"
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
		// That the person imported an account says something of them only,
		// and is of no use without them: it goes with them.
		if _, err := s.Where("user_id = ? AND kind = ?", userID, kindAccount).Delete(&Origin{}); err != nil {
			return err
		}
		// The other rows stay: a shared project of a deleted user goes to
		// someone else, and is still where it came from.
		_, err := s.Where("user_id = ?", userID).Cols("user_id").Update(&Origin{})
		return err
	})
	models.AddCriaProjectUnshared(func(s *xorm.Session, projectIDs []int64) error {
		// Whoever takes access to a project away has its sharing in hand:
		// from then on no import lets anyone into it. The records don't say
		// which account a person of the service is, so all of them go.
		// Of the projects below as well: access to a project is access to
		// all below it, and went with it.
		for _, chunk := range models.CriaChunks(projectIDs) {
			below := builder.Select("project_id").From("project_ancestors").Where(builder.In("ancestor_id", chunk))
			_, err := s.Where(builder.And(
				builder.Eq{"kind": kindMember},
				builder.Or(builder.In("project_id", chunk), builder.In("project_id", below)),
			)).Delete(&Origin{})
			if err != nil {
				return err
			}
		}
		return nil
	})
	name := (&models.ProjectPurgedEvent{}).Name()
	events.RegisterListener(name, &Listener{})

	// Once a day, at a quiet hour.
	models.AddCriaCron("17 3 * * *", func() {
		err := cria.InWriteSession(func(s *xorm.Session) error {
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
	return cria.InWriteSession(func(s *xorm.Session) error {
		// Not its tasks' rows: those of the tasks deleted with it go with
		// each task (Purged), and a task that was moved to another project
		// before is still there, and still known.
		_, err := s.Where("project_id = ? AND kind <> ?", event.Project.ID, kindTask).Delete(&Origin{})
		return err
	})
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
	Reminders []Reminder
	// For a task of a project that was here already which no import
	// brought (TasksBrought): the task as the import converted it, to be
	// created in that project, with its id once it is. Its labels are
	// those it names, and its related tasks those among the others created
	// with it.
	New *models.Task
}

// Reminder is one reminder of a task, as the service has it.
type Reminder struct {
	// The moment it is at. For a relative one of a task that is here
	// already, the task's due date here says when, not this.
	At time.Time
	// Whether it is so long before the task is due, and moves with it, and
	// not at a moment of its own.
	Relative bool
	// For a relative one: how long before, in seconds. Zero is when the
	// task is due.
	Before int64
}

// Of is the reminder as one of the task with that id.
func (r Reminder) Of(taskID int64) *models.TaskReminder {
	reminder := &models.TaskReminder{TaskID: taskID, Reminder: r.At}
	if r.Relative {
		reminder.RelativePeriod = -r.Before
		reminder.RelativeTo = models.ReminderRelationDueDate
	}
	return reminder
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

// Import is what Cria adds to what one person imports from a service: the
// shared part, and what the tasks it created have that upstream's import
// has no place for.
type Import struct {
	// The service, as its importer names itself.
	Source string
	// What the service calls the person who imports. Empty when it didn't say.
	Me string
	// The shared projects this import created.
	New []*Project
	// The shared projects that were here already, which it left alone.
	Here []*Project
	// The project this import created for the account's inbox, with its id
	// once it is saved; nil when the account has none. It becomes the
	// person's inbox here (takeInbox).
	Inbox *models.Project
	// Whether an account that was imported before may be imported again.
	Again bool
	// Of the tasks this import created, shared or not: when they are due,
	// and their comments (dated.go).
	Dated    []*Dated
	Comments []*Comment
}

// Result counts what Finish did. It holds numbers only: it is logged.
type Result struct {
	// People let into a project that was here already.
	Shares int
	// Tasks that got their assignee.
	Assigned int
	// Labels and reminders added to tasks that were here already.
	Labels, Reminders int
	// Tasks of projects here already that the import neither added to nor
	// created: one an import brought that is no longer in the project, one
	// that is not to be created (Task.toCreate: it has no title, say), and
	// every task of a project that is archived. A task that was created
	// elsewhere, with its parent in another list, is not among them.
	LeftOut int
	// Tasks created in projects here already: no import had brought them.
	Created int
	// Tasks the import created that got their schedule, and the comments
	// it created.
	Schedules, Comments int
	// Whether the account's inbox became the person's inbox here.
	Inbox bool
}

// Finish does Cria's part of an import, in the import's own transaction,
// when its projects and tasks are created and have their ids. The tasks it
// created get their schedules and comments. For a shared project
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
	if err := i.account(s, importerID); err != nil {
		return res, err
	}
	if err := i.takeInbox(s, importerID, &res); err != nil {
		return res, fmt.Errorf("making the imported inbox the inbox of user %d: %w", importerID, err)
	}
	// An import nothing is shared in: nothing more to read or write.
	if len(i.New) == 0 && len(i.Here) == 0 {
		err := i.saveOwn(s, importerID, &res)
		return res, err
	}
	importer, err := user.GetUserByID(s, importerID)
	if err != nil {
		return res, fmt.Errorf("reading the importing user %d: %w", importerID, err)
	}
	f := &finishing{Import: i, s: s, importer: importer, res: &res}
	// Where the person stands with the projects that are here, read once,
	// when the import has its turn at them, and before anything is written
	// to them. Nothing is read when none is.
	if len(i.Here) > 0 {
		local := make(map[string]int64, len(i.Here))
		for _, p := range i.Here {
			local[p.ID] = p.LocalID
		}
		if err := f.takeTurns(local); err != nil {
			return res, err
		}
		access, err := models.CriaUserAccessOf(s, importerID)
		if err != nil {
			return res, fmt.Errorf("reading what user %d may do: %w", importerID, err)
		}
		if f.standings, err = standingsOf(s, i.Source, i.Me, access, local, time.Now()); err != nil {
			return res, fmt.Errorf("where user %d stands with the shared projects that are here: %w", importerID, err)
		}
	}
	for _, p := range i.New {
		if err := f.created(p); err != nil {
			return res, fmt.Errorf("remembering the new shared project %d: %w", localID(p), err)
		}
	}
	for _, p := range i.Here {
		if err := f.alreadyHere(p); err != nil {
			return res, fmt.Errorf("adding to the shared project %d that is here: %w", p.LocalID, err)
		}
	}
	log.Infof("[Cria import] %s, user %d: let into %d projects, %d tasks assigned, %d labels and %d reminders added, %d tasks created in projects that were here, %d tasks left out",
		i.Source, importerID, res.Shares, res.Assigned, res.Labels, res.Reminders, res.Created, res.LeftOut)
	// Last: the tasks created in projects that were here have their ids by now.
	err = i.saveOwn(s, importerID, &res)
	return res, err
}

// takeTurns holds the rows of the projects that are here until the import
// is saved. All that is read of them from here on (who may do what, whether
// one is archived, what its tasks have) and what is written to them take
// their turn with other changes: another person's import, at least. In the
// order of their ids, so that two imports don't wait for each other.
//
// On PostgreSQL and MySQL. SQLite has no row to hold, and upstream's import
// doesn't open the transaction that would take its turn at writing first:
// there, the second of two imports at once fails with the database's own
// "busy" error, saves nothing, and works when tried again.
func (f *finishing) takeTurns(local map[string]int64) error {
	ids := make([]int64, 0, len(local))
	for _, id := range local {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for _, id := range ids {
		if err := cria.LockProject(f.s, id); err != nil {
			// Gone, or in the trash, since the import began.
			if models.IsErrProjectDoesNotExist(err) {
				return ErrChanged
			}
			return fmt.Errorf("taking a turn at project %d: %w", id, err)
		}
	}
	return nil
}

// localID is the id here of a project an import created, for a message.
func localID(p *Project) int64 {
	if p.Local == nil {
		return 0
	}
	return p.Local.ID
}

type finishing struct {
	*Import
	s        *xorm.Session
	importer *user.User
	// The importing person's labels by title in small letters, once read.
	labels map[string]*models.Label
	// What the import says of each converted task, once asked for.
	named map[*models.Task]*Task
	// The tasks this import created in projects that were here.
	made map[*models.Task]bool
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
// came from, unless they own it or have a share of their own already, as
// upstream's ProjectUser.Create does, with its event when the import is
// saved: the audit log and webhooks get it. Nobody is notified of a share.
// It tells whether it gave one.
//
// The event's doer is the person whose import shared the project, by: the
// one who brought it, or its owner when that account is gone. The person
// let in didn't give themselves the project.
func (f *finishing) share(project *models.Project, u *user.User, by int64) (bool, error) {
	if project.OwnerID == u.ID {
		return false, nil
	}
	exists, err := f.s.Where("project_id = ? AND user_id = ?", project.ID, u.ID).Exist(&models.ProjectUser{})
	if err != nil || exists {
		return false, err
	}
	if _, err := f.s.Insert(&models.ProjectUser{ProjectID: project.ID, UserID: u.ID, Permission: models.PermissionWrite}); err != nil {
		return false, err
	}
	// Read as it is: an account that is disabled or locked since still
	// shared the project.
	doer := &user.User{}
	for _, id := range []int64{by, project.OwnerID} {
		found, err := f.s.ID(id).Get(doer)
		if err != nil {
			return false, fmt.Errorf("reading user %d, who shared the project: %w", id, err)
		}
		if found {
			by = id
			break
		}
		doer = &user.User{}
	}
	f.res.Shares++
	events.DispatchOnCommit(f.s, &models.ProjectSharedWithUserEvent{Project: project, User: u, Doer: doer})
	// Who got which project: ids only, so that it can be traced.
	log.Infof("[Cria import] %s: user %d was let into project %d of user %d, which the import of user %d shared with them", f.Source, u.ID, project.ID, project.OwnerID, by)
	return true, nil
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
		return fmt.Errorf("the project: %w", err)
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
		return fmt.Errorf("who it was shared with: %w", err)
	}

	// The tasks are new: nothing has read them yet, so nothing is marked
	// as changed.
	return f.keep(p.Local.ID, p.Tasks, func(t *Task) *models.Task { return t.Local })
}

// keep remembers where the tasks this import created in a project came
// from, and assigns the importing person the ones that were theirs. local
// is the task created for each; one that has none, or none with an id,
// was not created.
func (f *finishing) keep(projectID int64, tasks []*Task, local func(*Task) *models.Task) error {
	origins := make([]*Origin, 0, len(tasks))
	var mine []int64
	for _, t := range tasks {
		created := local(t)
		if created == nil || created.ID == 0 {
			continue
		}
		origins = append(origins, &Origin{ForeignID: t.ID, ProjectID: projectID, TaskID: created.ID})
		if f.Me != "" && t.Responsible == f.Me {
			mine = append(mine, created.ID)
		}
	}
	if err := f.remember(kindTask, origins); err != nil {
		return fmt.Errorf("its tasks: %w", err)
	}
	if _, err := f.assign(projectID, mine); err != nil {
		return fmt.Errorf("assigning the person's tasks: %w", err)
	}
	return nil
}

// onlyUnder finds the tasks that only the new ones lead to. Upstream's
// conversion takes a subtask out of its own list and leaves it to its
// parent, and upstream's import doesn't create a parent that goes into a
// project that was here: its subtask of another project would be created
// by nobody. It comes with its parent, into the parent's project, and so
// does what is under it. Not one an import brought before, nor what is
// under that one.
func (f *finishing) onlyUnder(news []*models.Task, isNew map[*models.Task]bool) ([]*models.Task, error) {
	follow := func(not map[*models.Task]bool) []*models.Task {
		var found []*models.Task
		seen := map[*models.Task]bool{}
		from := append([]*models.Task(nil), news...)
		for n := 0; n < len(from); n++ {
			for _, related := range from[n].RelatedTasks {
				for _, other := range related {
					if other == nil || isNew[other] || seen[other] || not[other] || other.ID != 0 || other.Title == "" {
						continue
					}
					seen[other] = true
					found = append(found, other)
					from = append(from, other)
				}
			}
		}
		return found
	}
	all := follow(nil)
	if len(all) == 0 {
		return nil, nil
	}
	// What the service calls each, where the import says so.
	if f.named == nil {
		f.named = map[*models.Task]*Task{}
		for _, projects := range [][]*Project{f.New, f.Here} {
			for _, p := range projects {
				for _, t := range p.Tasks {
					if t.New != nil {
						f.named[t.New] = t
					} else if t.Local != nil {
						f.named[t.Local] = t
					}
				}
			}
		}
	}
	var ids []string
	for _, other := range all {
		if named := f.named[other]; named != nil {
			ids = append(ids, named.ID)
		}
	}
	brought, err := TasksBrought(f.s, f.Source, ids)
	if err != nil {
		return nil, err
	}
	if len(brought) == 0 {
		return all, nil
	}
	not := map[*models.Task]bool{}
	for _, other := range all {
		if named := f.named[other]; named != nil && brought[named.ID] {
			not[other] = true
		}
	}
	return follow(not), nil
}

// toCreate tells whether the task is one to create in a project that was
// here already: converted, with a title (one without is none, as in
// upstream's import), and without an id. One that has its id is created
// already: upstream's import creates the subtask of a task of another
// list with that task.
func (t *Task) toCreate() bool {
	return t.New != nil && t.New.ID == 0 && t.New.Title != ""
}

// alreadyHere adds this person's side to a project someone imported before.
func (f *finishing) alreadyHere(p *Project) error {
	// SharedProjectsFor said the project is here for this person. If it no longer is,
	// what the import left out of its own lists would be lost: nothing is
	// saved, and the next try gives the person a copy of their own.
	st := f.standings[p.ID]
	if st == nil || st.access.Project.ID != p.LocalID || !st.mayJoin() {
		return ErrChanged
	}
	project := st.access.Project
	joined, shared, err := f.letIn(st)
	if err != nil {
		return fmt.Errorf("letting the person in: %w", err)
	}
	if !joined {
		return ErrChanged
	}
	if project.IsArchived {
		// The person can see the archive now. Nothing is written to it: an
		// archived project takes no writing, an import's neither. The
		// importer gives the tasks no import brought to a list of the
		// person's own when it knows the project is archived. One archived
		// since it looked has such tasks with nowhere to go: nothing is
		// saved, and the next try gives them that list.
		for _, t := range p.Tasks {
			if t.toCreate() {
				return ErrChanged
			}
		}
		f.res.LeftOut += len(p.Tasks)
		if shared {
			return f.changed(project.ID, nil)
		}
		return nil
	}
	here, known, err := f.tasksHere(project.ID, p.Tasks)
	if err != nil {
		return fmt.Errorf("finding its tasks: %w", err)
	}
	created, err := f.createMissing(project.ID, p.Tasks, here)
	if err != nil {
		return fmt.Errorf("creating the tasks no import brought: %w", err)
	}
	state, err := f.readTaskState(known)
	if err != nil {
		return fmt.Errorf("reading what its tasks have: %w", err)
	}

	adding := &additions{}
	for _, t := range p.Tasks {
		taskID, isHere := here[t.ID]
		if !isHere {
			// Neither one createMissing created just now, nor one that was created elsewhere.
			if t.New == nil || t.New.ID == 0 {
				f.res.LeftOut++
			}
			continue
		}
		if err := f.addTo(adding, state, taskID, t); err != nil {
			return fmt.Errorf("task %d: %w", taskID, err)
		}
	}

	for _, chunk := range models.CriaChunks(adding.labels) {
		if _, err := f.s.Insert(&chunk); err != nil {
			return fmt.Errorf("adding labels: %w", err)
		}
	}
	for _, chunk := range models.CriaChunks(adding.reminders) {
		if _, err := f.s.Insert(&chunk); err != nil {
			return fmt.Errorf("adding reminders: %w", err)
		}
	}
	f.res.Labels += len(adding.labels)
	f.res.Reminders += len(adding.reminders)
	assigned, err := f.assign(project.ID, adding.assign)
	if err != nil {
		return fmt.Errorf("assigning the person's tasks: %w", err)
	}
	// Once for the project, whatever was written.
	touched := make([]int64, 0, len(adding.changed)+len(assigned))
	touched = append(append(touched, adding.changed...), assigned...)
	if len(touched) > 0 || shared || created > 0 {
		return f.changed(project.ID, touched)
	}
	return nil
}

// createMissing creates, in a project that was here already, the tasks of
// it that no import brought: one that was added where it came from after
// the first import, or a finished one that the service tells only the
// person who finished it. here are the tasks that are in the project. A
// task an import brought that is no longer there (moved, or deleted here)
// is not created again.
//
// The tasks are created as upstream's import creates those of a new
// project, by the importing person, with their labels and the relations
// among them, and are remembered like those of the first import. The
// person is assigned the ones that were theirs. Their schedules and
// comments follow in saveOwn. Nobody is told. It returns how many it
// created.
func (f *finishing) createMissing(projectID int64, tasks []*Task, here map[string]int64) (int, error) {
	// To be created, unless an import brought it.
	wanted := func(t *Task) bool {
		_, isHere := here[t.ID]
		return !isHere && t.toCreate()
	}
	var ids []string
	for _, t := range tasks {
		if wanted(t) {
			ids = append(ids, t.ID)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	brought, err := TasksBrought(f.s, f.Source, ids)
	if err != nil {
		return 0, err
	}
	var made []*Task
	var news []*models.Task
	isNew := map[*models.Task]bool{}
	for _, t := range tasks {
		// Not one an import brought, wherever it is now. Nor a second time
		// what the service names twice: it counts as brought from here on.
		if !wanted(t) || brought[t.ID] {
			continue
		}
		brought[t.ID] = true
		isNew[t.New] = true
		made = append(made, t)
		news = append(news, t.New)
	}
	if len(news) == 0 {
		return 0, nil
	}
	under, err := f.onlyUnder(news, isNew)
	if err != nil {
		return 0, err
	}
	for _, other := range under {
		isNew[other] = true
		news = append(news, other)
		if named := f.named[other]; named != nil {
			made = append(made, named)
		}
	}
	// Related to each other, and to what this import created in a project
	// that was here before this one: a subtask of another shared list,
	// whose list came first, has its id by now.
	relatedAmong(news, func(other *models.Task) bool { return isNew[other] || f.made[other] })
	if err := models.CriaCreateTasksQuietly(f.s, projectID, news, f.importer); err != nil {
		return 0, err
	}
	// Upstream relates the tasks of one batch. The earlier ones are in it
	// by their ids alone: what they are related to is saved.
	batch := append([]*models.Task(nil), news...)
	earlier := map[*models.Task]bool{}
	for _, task := range news {
		for _, related := range task.RelatedTasks {
			for _, other := range related {
				if f.made[other] && !earlier[other] {
					earlier[other] = true
					batch = append(batch, &models.Task{ID: other.ID})
				}
			}
		}
	}
	if err := models.CreateTaskRelationsForImport(f.s, batch, f.importer); err != nil {
		return 0, fmt.Errorf("relating them: %w", err)
	}
	if f.made == nil {
		f.made = map[*models.Task]bool{}
	}
	for _, task := range news {
		f.made[task] = true
	}
	if err := f.labelNew(news); err != nil {
		return 0, fmt.Errorf("their labels: %w", err)
	}
	err = f.keep(projectID, made, func(t *Task) *models.Task {
		if t.New != nil {
			return t.New
		}
		// One that came with its parent from a project this import created.
		return t.Local
	})
	if err != nil {
		return 0, err
	}
	f.res.Created += len(news)
	return len(news), nil
}

// changed marks tasks of a project as changed, and the project with them;
// the project alone when there are none.
func (f *finishing) changed(projectID int64, taskIDs []int64) error {
	var err error
	if len(taskIDs) > 0 {
		err = models.CriaTasksChanged(f.s, projectID, taskIDs)
	} else {
		err = models.CriaProjectChanged(f.s, projectID)
	}
	if err != nil {
		return fmt.Errorf("marking as changed: %w", err)
	}
	return nil
}

// letIn lets the importing person into a project that is here, if they are
// not in it yet: the first import remembered them among those the project
// was shared with, within LetInFor. Both sides then say so: that import saw
// them, and the service now gave the project to them. joined is false when
// another import used the record meanwhile; shared tells whether this gave
// a share.
func (f *finishing) letIn(st *standing) (joined, shared bool, err error) {
	if st.access.Has {
		return true, false, nil
	}
	// The record is used once, and by one import: someone whose share is
	// taken away here since doesn't get it back by importing again. Deleted
	// by its id, and counted: of two imports at once, one uses it.
	used, err := f.s.ID(st.record.ID).Delete(&Origin{})
	if err != nil || used == 0 {
		return false, false, err
	}
	// Once for a project the service names twice.
	st.access.Permission, st.access.Has = models.PermissionWrite, true
	shared, err = f.share(st.access.Project, f.importer, st.record.UserID)
	return true, shared, err
}

// relatedAmong leaves each task related only to those of the others that
// keep says are created with it: another one has no id to relate to.
func relatedAmong(tasks []*models.Task, keep func(*models.Task) bool) {
	for _, task := range tasks {
		for kind, related := range task.RelatedTasks {
			kept := related[:0:0]
			for _, other := range related {
				if other != nil && other != task && keep(other) {
					kept = append(kept, other)
				}
			}
			task.RelatedTasks[kind] = kept
		}
	}
}

// labelNew gives tasks that were just created the labels they name, each
// once, as the importing person's own labels.
func (f *finishing) labelNew(tasks []*models.Task) error {
	var labels []*models.LabelTask
	for _, task := range tasks {
		named := map[int64]bool{}
		for _, l := range task.Labels {
			if l == nil || sameTitle(l.Title) == "" {
				continue
			}
			label, err := f.label(Label{Title: l.Title, HexColor: l.HexColor})
			if err != nil {
				return err
			}
			if !named[label.ID] {
				named[label.ID] = true
				labels = append(labels, &models.LabelTask{LabelID: label.ID, TaskID: task.ID})
			}
		}
	}
	for _, chunk := range models.CriaChunks(labels) {
		if _, err := f.s.Insert(&chunk); err != nil {
			return err
		}
	}
	return nil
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
	for _, chunk := range models.CriaChunks(ids) {
		var rows []*Origin
		err := f.s.Where(builder.And(
			builder.Eq{"source": f.Source, "kind": kindTask},
			builder.In("foreign_id", chunk),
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
func (f *finishing) addTo(adding *additions, state *onTasks, taskID int64, t *Task) error {
	before := len(adding.labels) + len(adding.reminders)

	for _, l := range t.Labels {
		key := sameTitle(l.Title)
		if key == "" || state.labels[taskID][key] {
			continue
		}
		label, err := f.label(l)
		if err != nil {
			return err
		}
		state.label(taskID, key)
		adding.labels = append(adding.labels, &models.LabelTask{LabelID: label.ID, TaskID: taskID})
	}

	assignees := state.assignees[taskID]
	theirs := false
	for _, id := range assignees {
		theirs = theirs || id == f.importer.ID
	}
	// Whoever was assigned here since the first import stays.
	if len(assignees) == 0 && f.Me != "" && t.Responsible == f.Me {
		adding.assign = append(adding.assign, taskID)
		// Also for the task named a second time.
		state.assignees[taskID] = []int64{f.importer.ID}
		theirs = true
	}

	// A reminder here is the task's, not one person's: everyone who follows
	// the task gets it. So this person's reminders are only added to a task
	// that is theirs or nobody's.
	if theirs || len(assignees) == 0 {
		for _, r := range t.Reminders {
			// So long before the task as it is due here: it may have been
			// moved since it came. Before a task that isn't due any more,
			// it is no reminder.
			if r.Relative {
				due := state.due[taskID]
				if due.IsZero() {
					continue
				}
				r.At = due.Add(-time.Duration(r.Before) * time.Second)
			}
			if r.At.IsZero() || state.reminders[taskID][r.At.Unix()] {
				continue
			}
			state.reminder(taskID, r.At.Unix())
			adding.reminders = append(adding.reminders, r.Of(taskID))
		}
	}
	if len(adding.labels)+len(adding.reminders) > before {
		adding.changed = append(adding.changed, taskID)
	}
	return nil
}

// onTasks is what tasks here have already: who is assigned, which label
// titles in small letters, and at which moments a reminder.
type onTasks struct {
	assignees map[int64][]int64
	labels    map[int64]map[string]bool
	reminders map[int64]map[int64]bool
	// When each is due, for those that are.
	due map[int64]time.Time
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

// readTaskState reads what tasks have, a few statements for all of them.
func (f *finishing) readTaskState(taskIDs []int64) (*onTasks, error) {
	state := &onTasks{assignees: map[int64][]int64{}, labels: map[int64]map[string]bool{}, reminders: map[int64]map[int64]bool{}, due: map[int64]time.Time{}}
	for _, chunk := range models.CriaChunks(taskIDs) {
		var dues []*models.Task
		if err := f.s.In("id", chunk).Cols("id", "due_date").Find(&dues); err != nil {
			return nil, err
		}
		for _, task := range dues {
			if !task.DueDate.IsZero() {
				state.due[task.ID] = task.DueDate
			}
		}

		var assigned []*models.TaskAssginee
		if err := f.s.In("task_id", chunk).Find(&assigned); err != nil {
			return nil, err
		}
		for _, a := range assigned {
			state.assignees[a.TaskID] = append(state.assignees[a.TaskID], a.UserID)
		}

		var titles []struct {
			TaskID int64  `xorm:"task_id"`
			Title  string `xorm:"title"`
		}
		err := f.s.Table("label_tasks").Join("INNER", "labels", "labels.id = label_tasks.label_id").
			In("label_tasks.task_id", chunk).Cols("label_tasks.task_id", "labels.title").Find(&titles)
		if err != nil {
			return nil, err
		}
		for _, row := range titles {
			state.label(row.TaskID, sameTitle(row.Title))
		}

		var reminders []*models.TaskReminder
		if err := f.s.In("task_id", chunk).Find(&reminders); err != nil {
			return nil, err
		}
		for _, r := range reminders {
			state.reminder(r.TaskID, r.Reminder.Unix())
		}
	}
	return state, nil
}

// sameTitle is what two label titles that count as the same have in common:
// the letters, whatever their size, without the space around them.
func sameTitle(title string) string {
	return strings.ToLower(strings.TrimSpace(title))
}

// label finds the importing person's label, or creates it, by the rule of
// upstream's import (insertFromStructure), which brings the labels of a
// project this import creates: the same title and the same colour. So a
// label is the same one whichever way a project comes. The oldest counts.
func (f *finishing) label(l Label) (*models.Label, error) {
	if f.labels == nil {
		var mine []*models.Label
		if err := f.s.Where("created_by_id = ?", f.importer.ID).OrderBy("id").Find(&mine); err != nil {
			return nil, err
		}
		f.labels = make(map[string]*models.Label, len(mine))
		for _, label := range mine {
			if key := labelKey(label.Title, label.HexColor); f.labels[key] == nil {
				f.labels[key] = label
			}
		}
	}
	key := labelKey(l.Title, l.HexColor)
	if label, mine := f.labels[key]; mine {
		return label, nil
	}
	label := &models.Label{Title: l.Title, HexColor: l.HexColor}
	if err := label.Create(f.s, f.importer); err != nil {
		return nil, err
	}
	f.labels[key] = label
	return label, nil
}

// labelKey is what upstream's import tells labels apart by.
func labelKey(title, hexColor string) string {
	return title + utils.NormalizeHex(hexColor)
}
