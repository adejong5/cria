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
	if len(foreignIDs) == 0 {
		return here, nil
	}
	var rows []*Origin
	err := s.Where(builder.And(
		builder.Eq{"source": source, "kind": kindProject},
		builder.In("foreign_id", foreignIDs),
		builder.In("project_id", builder.Select("id").From("projects").Where(builder.IsNull{"deleted_at"})),
	)).Find(&rows)
	for _, row := range rows {
		here[row.ForeignID] = row.ProjectID
	}
	return here, err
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
	res    *Result
}

// person finds who someone the service named is here. The person who
// imports is themselves. Anyone else is found by their email address, and
// only where an address says who someone is: on a server that confirms
// addresses, which one with the mailer does, at sign-up and at every change.
// Without it anyone can put any address on their account, and would be
// given another person's lists. There, people get their lists by importing
// themselves (alreadyHere).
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
			builder.Eq{"discoverable_by_email": true, "status": user.StatusActive},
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

// remember writes where things came from, in place of what was written for
// them before: a project deleted since may have left its rows.
func (f *finishing) remember(kind string, rows []*Origin) error {
	const some = 200
	for len(rows) > 0 {
		n := min(some, len(rows))
		batch := rows[:n]
		rows = rows[n:]
		ids := make([]string, 0, n)
		for _, o := range batch {
			o.Source, o.Kind, o.UserID = f.Source, kind, f.importer.ID
			ids = append(ids, o.ForeignID)
		}
		if _, err := f.s.Where("source = ? AND kind = ?", f.Source, kind).In("foreign_id", ids).Delete(&Origin{}); err != nil {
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
	can, err := project.CanWrite(f.s, f.importer)
	if err != nil {
		return err
	}
	if !can && f.Me != "" {
		// Both sides say so: the first import saw this person among those
		// the project was shared with, and the service now gave the
		// project to them.
		seen, err := f.s.Where("source = ? AND kind = ? AND foreign_id = ? AND project_id = ?",
			f.Source, kindMember, p.ID+"/"+f.Me, project.ID).Exist(&Origin{})
		if err != nil {
			return err
		}
		if seen {
			// Once: someone whose share is taken away here since doesn't
			// get it back by importing again.
			if _, err := f.s.Where("source = ? AND kind = ? AND foreign_id = ?", f.Source, kindMember, p.ID+"/"+f.Me).Delete(&Origin{}); err != nil {
				return err
			}
			if err := f.share(project, f.importer); err != nil {
				return err
			}
			can, err = project.CanWrite(f.s, f.importer)
			if err != nil {
				return err
			}
		}
	}
	if !can {
		f.res.LeftOut += len(p.Tasks)
		return nil
	}

	ids := make([]string, 0, len(p.Tasks))
	for _, t := range p.Tasks {
		ids = append(ids, t.ID)
	}
	var rows []*Origin
	if len(ids) > 0 {
		// Only tasks that still are in the project, and not in the trash:
		// one moved since to where this person may not write is left alone.
		err = f.s.Where(builder.And(
			builder.Eq{"source": f.Source, "kind": kindTask},
			builder.In("foreign_id", ids),
			builder.In("task_id", builder.Select("id").From("tasks").Where(builder.Eq{"project_id": project.ID}.And(builder.IsNull{"deleted_at"}))),
		)).Find(&rows)
		if err != nil {
			return err
		}
	}
	here := make(map[string]int64, len(rows))
	for _, row := range rows {
		here[row.ForeignID] = row.TaskID
	}
	var changed []int64
	for _, t := range p.Tasks {
		taskID, known := here[t.ID]
		if !known {
			f.res.LeftOut++
			continue
		}
		added, err := f.addTo(project.ID, taskID, t)
		if err != nil {
			return err
		}
		if added {
			changed = append(changed, taskID)
		}
	}
	return models.CriaTasksChanged(f.s, project.ID, changed)
}

// addTo adds this person's side of a task to the task that is here.
func (f *finishing) addTo(projectID, taskID int64, t *Task) (changed bool, err error) {
	changed, err = f.addLabels(taskID, t.Labels)
	if err != nil {
		return false, err
	}

	var assignees []int64
	if err := f.s.Table("task_assignees").Where("task_id = ?", taskID).Cols("user_id").Find(&assignees); err != nil {
		return false, err
	}
	theirs := false
	for _, id := range assignees {
		theirs = theirs || id == f.importer.ID
	}
	// Whoever was assigned here since the first import stays.
	if len(assignees) == 0 && f.Me != "" && t.Responsible == f.Me {
		if err := f.assign(projectID, f.importer, []int64{taskID}); err != nil {
			return false, err
		}
		theirs = true
	}

	// A reminder here is the task's, not one person's: everyone who follows
	// the task gets it. So this person's reminders are only added to a task
	// that is theirs or nobody's.
	if theirs || len(assignees) == 0 {
		added, err := f.addReminders(taskID, t.Reminders)
		if err != nil {
			return false, err
		}
		changed = changed || added
	}
	return changed, nil
}

// addLabels puts on a task the labels it has no label of the same title
// for, as labels of the person who imports.
func (f *finishing) addLabels(taskID int64, labels []Label) (changed bool, err error) {
	if len(labels) == 0 {
		return false, nil
	}
	var has []string
	err = f.s.Table("labels").
		Join("INNER", "label_tasks", "label_tasks.label_id = labels.id").
		Where("label_tasks.task_id = ?", taskID).
		Cols("labels.title").Find(&has)
	if err != nil {
		return false, err
	}
	on := make(map[string]bool, len(has))
	for _, title := range has {
		on[strings.ToLower(title)] = true
	}
	for _, l := range labels {
		key := strings.ToLower(strings.TrimSpace(l.Title))
		if key == "" || on[key] {
			continue
		}
		on[key] = true
		label, err := f.label(l)
		if err != nil {
			return false, err
		}
		if _, err := f.s.Insert(&models.LabelTask{LabelID: label.ID, TaskID: taskID}); err != nil {
			return false, err
		}
		f.res.Labels++
		changed = true
	}
	return changed, nil
}

// label finds the importing person's label of a title, or creates it.
func (f *finishing) label(l Label) (*models.Label, error) {
	title := strings.TrimSpace(l.Title)
	var mine []*models.Label
	if err := f.s.Where("created_by_id = ?", f.importer.ID).And(builder.Expr("LOWER(title) = ?", strings.ToLower(title))).Limit(1).Find(&mine); err != nil {
		return nil, err
	}
	if len(mine) > 0 {
		return mine[0], nil
	}
	label := &models.Label{Title: title, HexColor: l.HexColor}
	return label, label.Create(f.s, f.importer)
}

// addReminders adds the reminders a task has none at the same moment for.
func (f *finishing) addReminders(taskID int64, at []time.Time) (changed bool, err error) {
	if len(at) == 0 {
		return false, nil
	}
	var has []*models.TaskReminder
	if err := f.s.Where("task_id = ?", taskID).Find(&has); err != nil {
		return false, err
	}
	set := make(map[int64]bool, len(has))
	for _, r := range has {
		set[r.Reminder.Unix()] = true
	}
	for _, moment := range at {
		if moment.IsZero() || set[moment.Unix()] {
			continue
		}
		set[moment.Unix()] = true
		if _, err := f.s.Insert(&models.TaskReminder{TaskID: taskID, Reminder: moment}); err != nil {
			return false, err
		}
		f.res.Reminders++
		changed = true
	}
	return changed, nil
}
