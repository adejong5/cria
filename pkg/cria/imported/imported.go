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
	"strings"
	"time"

	"code.vikunja.io/api/pkg/config"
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
	// It is written for someone the import didn't find, and is gone once it
	// let them in.
	kindMember = "member"
)

// Origin says what a project or a task was, where it was imported from.
type Origin struct {
	ID int64 `xorm:"bigint autoincr not null unique pk"`
	// The service it came from, as its importer names itself.
	Source string `xorm:"varchar(20) not null unique(origin)"`
	Kind   string `xorm:"varchar(20) not null unique(origin)"`
	// What the service calls it.
	ForeignID string `xorm:"varchar(190) not null unique(origin)"`
	// The project here: the one a task was imported into, for a task.
	ProjectID int64 `xorm:"bigint not null index"`
	// The task here; zero for the other kinds.
	TaskID int64 `xorm:"bigint not null default 0 index"`
	// Who imported it.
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
		_, err := s.Where("user_id = ?", userID).Delete(&Origin{})
		return err
	})
	name := (&models.ProjectPurgedEvent{}).Name()
	events.RegisterListener(name, &Listener{})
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

// Here tells which of a service's projects are here already: its id there
// to the project's id here. A project that was deleted since is not, nor
// one in the trash: the next import brings it again.
func Here(s *xorm.Session, source string, foreignIDs []string) (map[string]int64, error) {
	here := map[string]int64{}
	for _, some := range models.CriaChunks(foreignIDs) {
		var rows []*Origin
		err := s.Where(builder.And(
			builder.Eq{"source": source, "kind": kindProject},
			builder.In("foreign_id", some),
			builder.In("project_id", liveProjects()),
		)).Find(&rows)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			here[row.ForeignID] = row.ProjectID
		}
	}
	return here, nil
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
	// The email addresses of the people the service named, by what it
	// calls them.
	Emails map[string]string
	// The shared projects this import created.
	New []*Project
	// The shared projects that were here already, which it left alone.
	Here []*Project
}

// Result counts what Finish did. It holds numbers only: it is logged.
type Result struct {
	// Projects shared with someone, counted once for each person.
	Shares int
	// Tasks that got their assignee.
	Assigned int
	// Labels and reminders added to tasks that were here already.
	Labels, Reminders int
	// People the service named who were not found here.
	Unmatched int
	// Tasks of projects here already that the import couldn't add to:
	// they came after the first import, or the person has no access.
	LeftOut int
}

// Finish does the shared part of an import, in the import's own transaction,
// when its projects and tasks are created and have their ids. For a project
// the import created: it remembers where the project and its tasks came
// from, shares it with the people it was shared with, and assigns each task
// to the person it was for. For a project that was here already: it lets
// the person in if the first import saw them among those the project was
// shared with, and adds their side to the tasks. Nobody is told: an import
// is not news.
func (i *Import) Finish(s *xorm.Session, importerID int64) (Result, error) {
	var res Result
	importer, err := user.GetUserByID(s, importerID)
	if err != nil {
		return res, err
	}
	f := &finishing{Import: i, s: s, importer: importer, people: map[string]*user.User{}, res: &res}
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
	log.Infof("[Cria import] %s, user %d: %d shares, %d assigned, %d labels and %d reminders added, %d people not found, %d tasks left out",
		i.Source, importerID, res.Shares, res.Assigned, res.Labels, res.Reminders, res.Unmatched, res.LeftOut)
	return res, nil
}

type finishing struct {
	*Import
	s        *xorm.Session
	importer *user.User
	// Who the people the service named are here. Nil for nobody.
	people map[string]*user.User
	// The importing person's labels by title in small letters, once read.
	labels map[string]*models.Label
	res    *Result
}

// person finds who someone the service named is here. The person who
// imports is themselves. Anyone else is found by their email address, and
// only where an address says who someone is: an account of the server's own
// (not one of a single sign-on or a directory, whose address is whatever
// that says), on a server that confirms addresses, which one with the
// mailer does, at sign-up and at every change. Otherwise anyone could put
// any address on their account, and would be given another person's lists.
// Whoever isn't found gets their lists by importing themselves
// (alreadyHere).
//
// Beyond that it is the rule upstream's user search (user.ListUsers) has
// for an address typed into the share dialog: only an account that lets
// itself be found by email. An import must not find more than its person
// could by hand. It doesn't go through ListUsers, which would also take the
// address for a username: someone could name themselves after another's
// address.
func (f *finishing) person(foreignID string) (*user.User, error) {
	if foreignID == "" {
		return nil, nil
	}
	if foreignID == f.Me {
		return f.importer, nil
	}
	if found, known := f.people[foreignID]; known {
		return found, nil
	}
	var found *user.User
	if email := strings.TrimSpace(f.Emails[foreignID]); email != "" && config.MailerEnabled.GetBool() {
		var matches []*user.User
		err := f.s.Where(builder.And(
			builder.Expr("LOWER(email) = ?", strings.ToLower(email)),
			builder.Eq{"discoverable_by_email": true, "status": user.StatusActive, "issuer": user.IssuerLocal},
		)).Limit(2).Find(&matches)
		if err != nil {
			return nil, err
		}
		// Two accounts with one address: nobody can say which is meant.
		if len(matches) == 1 {
			found = matches[0]
		}
	}
	if found == nil {
		f.res.Unmatched++
	}
	f.people[foreignID] = found
	return found, nil
}

// remember writes where things came from. What was written before for a
// project that is gone, or in the trash, makes room. For one that is still
// here the unique index refuses, and with it the whole import: two imports
// at once that both took a shared project for new don't both keep it.
func (f *finishing) remember(kind string, rows []*Origin) error {
	for _, batch := range models.CriaChunks(rows) {
		ids := make([]string, 0, len(batch))
		for _, o := range batch {
			o.Source, o.Kind, o.UserID = f.Source, kind, f.importer.ID
			ids = append(ids, o.ForeignID)
		}
		_, err := f.s.Where(builder.And(
			builder.Eq{"source": f.Source, "kind": kind},
			builder.In("foreign_id", ids),
			builder.NotIn("project_id", liveProjects()),
		)).Delete(&Origin{})
		if err != nil {
			return err
		}
		if _, err := f.s.Insert(&batch); err != nil {
			return err
		}
	}
	return nil
}

// share lets a user write to a project, unless they own it or have a share
// of their own already. Upstream's ProjectUser.Create does the same and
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
	return models.CriaProjectChanged(f.s, project.ID)
}

func (f *finishing) assign(projectID int64, u *user.User, taskIDs []int64) error {
	added, err := models.CriaAssignQuietly(f.s, projectID, u, taskIDs)
	f.res.Assigned += added
	return err
}

// created finishes a shared project this import created.
func (f *finishing) created(p *Project) error {
	if p.Local == nil || p.Local.ID == 0 {
		return nil
	}
	if err := f.remember(kindProject, []*Origin{{ForeignID: p.ID, ProjectID: p.Local.ID}}); err != nil {
		return err
	}

	// Whoever is found now gets the project. Whoever isn't is remembered
	// as one of those it was shared with, for when they import themselves.
	var later []*Origin
	for _, member := range p.Members {
		if member == "" || member == f.Me {
			continue
		}
		u, err := f.person(member)
		if err != nil {
			return err
		}
		if u == nil {
			later = append(later, &Origin{ForeignID: p.ID + "/" + member, ProjectID: p.Local.ID})
			continue
		}
		if err := f.share(p.Local, u); err != nil {
			return err
		}
	}
	if err := f.remember(kindMember, later); err != nil {
		return err
	}

	origins := make([]*Origin, 0, len(p.Tasks))
	// The tasks of each person, by what the service calls them.
	theirs := map[string][]int64{}
	var order []string
	for _, t := range p.Tasks {
		if t.Local == nil || t.Local.ID == 0 {
			continue
		}
		origins = append(origins, &Origin{ForeignID: t.ID, ProjectID: p.Local.ID, TaskID: t.Local.ID})
		if t.Responsible == "" {
			continue
		}
		if _, seen := theirs[t.Responsible]; !seen {
			order = append(order, t.Responsible)
		}
		theirs[t.Responsible] = append(theirs[t.Responsible], t.Local.ID)
	}
	if err := f.remember(kindTask, origins); err != nil {
		return err
	}
	for _, responsible := range order {
		u, err := f.person(responsible)
		if err != nil {
			return err
		}
		if u == nil {
			continue
		}
		// Someone the project wasn't shared with can't read it, and
		// CriaAssignQuietly then assigns nothing.
		if err := f.assign(p.Local.ID, u, theirs[responsible]); err != nil {
			return err
		}
	}
	return nil
}

// alreadyHere adds this person's side to a project someone imported before.
func (f *finishing) alreadyHere(p *Project) error {
	project, err := models.GetProjectSimpleByID(f.s, p.LocalID)
	if models.IsErrProjectDoesNotExist(err) {
		f.res.LeftOut += len(p.Tasks)
		return nil
	}
	if err != nil {
		return err
	}
	can, err := f.letIn(project, p.ID)
	if err != nil {
		return err
	}
	if !can {
		f.res.LeftOut += len(p.Tasks)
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
	if err := f.assign(project.ID, f.importer, add.assign); err != nil {
		return err
	}
	return models.CriaTasksChanged(f.s, project.ID, add.changed)
}

// letIn tells whether the importing person can write to a project that is
// here, after letting them in if the first import remembered them among
// those the project was shared with. Both sides then say so: that import
// saw them, and the service now gave the project to them.
func (f *finishing) letIn(project *models.Project, foreignID string) (bool, error) {
	can, err := project.CanWrite(f.s, f.importer)
	if err != nil || can || f.Me == "" {
		return can, err
	}
	// The row is used once, and by one import: someone whose share is
	// taken away here since doesn't get it back by importing again.
	used, err := f.s.Where("source = ? AND kind = ? AND foreign_id = ? AND project_id = ?",
		f.Source, kindMember, foreignID+"/"+f.Me, project.ID).Delete(&Origin{})
	if err != nil || used == 0 {
		return false, err
	}
	if err := f.share(project, f.importer); err != nil {
		return false, err
	}
	return project.CanWrite(f.s, f.importer)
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
		key := strings.ToLower(strings.TrimSpace(l.Title))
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
			has.label(row.TaskID, strings.ToLower(row.Title))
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

// label finds the importing person's label of a title, or creates it.
func (f *finishing) label(l Label) (*models.Label, error) {
	if f.labels == nil {
		var mine []*models.Label
		if err := f.s.Where("created_by_id = ?", f.importer.ID).OrderBy("id").Find(&mine); err != nil {
			return nil, err
		}
		f.labels = make(map[string]*models.Label, len(mine))
		for _, label := range mine {
			if key := strings.ToLower(label.Title); f.labels[key] == nil {
				f.labels[key] = label
			}
		}
	}
	title := strings.TrimSpace(l.Title)
	key := strings.ToLower(title)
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
