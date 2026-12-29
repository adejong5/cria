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
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/imported"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/xorm"
)

// Cria's part of the Todoist import: a household's shared projects come
// over shared, with their assignees, and once however many people import.
// The work is in pkg/cria/imported; this file reads what it needs from
// Todoist's answer and tells it which of the created projects and tasks is
// which. The hooks in todoist.go are marked // cria: and listed in CRIA.md.

// criaSource is what Cria's records call this importer.
const criaSource = "todoist"

// criaSync is the part of Todoist's sync answer that upstream doesn't read.
// It is embedded in sync, so it is filled by the same decoding.
type criaSync struct {
	// The account that imports.
	User *struct {
		ID string `json:"id"`
		// The zone the account's times without a zone are in.
		TzInfo *struct {
			Timezone string `json:"timezone"`
		} `json:"tz_info"`
		// When the account began: no task was completed before.
		JoinedAt time.Time `json:"joined_at"`
	} `json:"user"`
	// The people the account shares projects with, for their names.
	Collaborators []*criaCollaborator `json:"collaborators"`
	// Who is in which shared project. Todoist's documentation names the key
	// both ways, the first in its example and the second in its table.
	CollaboratorStates  []*criaCollaboratorState `json:"collaborator_states"`
	CollaboratorsStates []*criaCollaboratorState `json:"collaborators_states"`

	// What Cria does with this import. Nil when it does nothing, as in
	// upstream's own tests.
	cria *criaImport
	// How many completed tasks were read (criaCompleted).
	completed int
	// How long the import has waited for Todoist to take requests again (criaGetJSON).
	waited time.Duration
	// The completed tasks that came from Todoist's lists of them, by id.
	fromLists map[string]bool
}

// criaCollaborator is someone the account shares a project with.
type criaCollaborator struct {
	ID       string `json:"id"`
	FullName string `json:"full_name"`
}

type criaCollaboratorState struct {
	ProjectID string `json:"project_id"`
	UserID    string `json:"user_id"`
	// "active" for someone who is in the project; "invited" for someone
	// who hasn't answered.
	State     string `json:"state"`
	IsDeleted bool   `json:"is_deleted"`
}

// criaImport collects, while upstream converts, which shared project and
// task of Todoist became which of Cria's.
type criaImport struct {
	plan *imported.Import
	// The shared projects this import creates, by Todoist's id.
	created map[string]*imported.Project
	// Who is in which project, by Todoist's ids.
	members map[string][]string
	// Shared projects that are here, but not for this person: someone
	// imported them when this person wasn't in them yet. They get a copy of
	// their own, as of a project that isn't shared.
	apart map[string]bool

	// When tasks are due, and their comments: cria_dates.go.
	// The zone of the account's times that have none.
	zone *time.Location
	// The zones due dates name, each looked up once.
	zones schedule.Zones
	// The person's own reminders, by the task's Todoist id.
	reminders map[string][]imported.Reminder
	// Every task upstream converts, by Todoist's id.
	all map[string]*models.TaskWithComments
	// The shared projects that are here already, by Todoist's id. A task
	// of one that upstream still converts is one no import brought.
	here map[string]*imported.Project
	// Every project upstream converts, by Todoist's id, and in the order
	// it converts them: for where each goes (cria_top.go).
	lists map[string]*models.ProjectWithTasksAndBuckets
	order []*project
	// Of those, the ones that are archived here. An archived project takes
	// no writing: the tasks of it that no import brought go to a project
	// of the person's own, archived too, which upstream creates like any
	// other.
	own map[string]bool
	// What people are called, by Todoist's id.
	names  map[string]string
	counts criaCounts
}

// criaMerge takes over who an archived project is shared with. Todoist
// answers for each archived project on its own, and the answer for the
// account may leave their people out.
func (s *sync) criaMerge(archived *sync) {
	s.CollaboratorStates = append(s.CollaboratorStates, archived.CollaboratorStates...)
	s.CollaboratorsStates = append(s.CollaboratorsStates, archived.CollaboratorsStates...)
	s.Collaborators = append(s.Collaborators, archived.Collaborators...)
}

// criaProjectsHere tells which shared projects an earlier import brought:
// those that are here for this person too, and those that are here apart
// from them. A variable so that a test can answer without a database.
var criaProjectsHere = func(todoistIDs []string, u *user.User, me string) (here map[string]int64, apart map[string]bool, err error) {
	s := db.NewReadSession()
	defer s.Close()
	return imported.SharedProjectsFor(s, criaSource, todoistIDs, u.ID, me)
}

// criaKeyAgain is the setting that lets a Todoist account that was
// imported before be imported again. Without upstream's project above
// them, the lists of an import are among the person's others: a second
// import of the same account would bring every one of them again, with
// no one list to delete to be rid of them.
const criaKeyAgain = config.Key("cria.todoist.again")

// criaAccountBrought tells whether that Todoist account was imported
// before. A variable so that a test can answer without a database.
var criaAccountBrought = func(todoistUser string) (bool, error) {
	s := db.NewReadSession()
	defer s.Close()
	return imported.AccountBrought(s, criaSource, todoistUser)
}

// criaProjectsOnce leaves one of each project in what is converted: the
// first, where Todoist names one twice. Upstream's conversion creates a
// project for each time, and gives the tasks, sections and whatever else
// goes by the project's id to the last; what Cria knows of a project (its
// place, that it is the inbox, who it is shared with) would be of another
// one than has the tasks.
func (s *sync) criaProjectsOnce() {
	seen := make(map[string]bool, len(s.Projects))
	once := s.Projects[:0:0]
	for _, p := range s.Projects {
		if p != nil && seen[p.ID] {
			continue
		}
		if p != nil {
			seen[p.ID] = true
		}
		once = append(once, p)
	}
	s.Projects = once
}

// criaOnce ends the import of an account that was imported before, unless
// the server allows it again. It runs as soon as Todoist said whose
// account it is, before anything more is asked of it: reading an
// account's completed tasks takes many requests, and the imports of
// other people wait meanwhile. The saving asks once more, when the import
// has its turn (imported.Import.Finish).
func (s *sync) criaOnce() error {
	if s.User == nil || s.User.ID == "" || criaKeyAgain.GetBool() {
		return nil
	}
	brought, err := criaAccountBrought(s.User.ID)
	if err != nil {
		return fmt.Errorf("looking up whether the account was imported before: %w", err)
	}
	if brought {
		return criaSayAgain(imported.ErrAgain)
	}
	return nil
}

// criaSayAgain adds to the error of an account imported before what
// allows it again here: the person reads it as why their import failed.
func criaSayAgain(err error) error {
	if errors.Is(err, imported.ErrAgain) {
		return fmt.Errorf("%w (the server's setting %s allows it again)", err, criaKeyAgain)
	}
	return err
}

// criaTasksBrought tells which of Todoist's tasks an earlier import
// brought, of those named. A variable so that a test can answer without a
// database.
var criaTasksBrought = func(todoistIDs []string) (map[string]bool, error) {
	if len(todoistIDs) == 0 {
		return nil, nil
	}
	s := db.NewReadSession()
	defer s.Close()
	return imported.TasksBrought(s, criaSource, todoistIDs)
}

// criaArchivedHere tells which of the projects here are archived. A
// variable so that a test can answer without a database.
var criaArchivedHere = func(projectIDs []int64) (map[int64]bool, error) {
	s := db.NewReadSession()
	defer s.Close()
	return imported.Archived(s, projectIDs)
}

// criaBefore runs when upstream has fetched all it does from Todoist and
// nothing is converted yet. It takes the shared projects that are here
// already out of what upstream will create, with those of their tasks an
// earlier import brought and what belongs to those, and keeps the
// importing person's side of them for criaAfter. The tasks of such a
// project that no import brought stay in what upstream converts, with
// their comments and reminders (see leaveOut): that is relied on. Then
// it reads what Todoist gives for one completed task at a time
// (criaOneByOne), but for the tasks an earlier import brought: headers are what Todoist
// is asked with, and count is the import's count of items. And it gives
// upstream a label for every label name on a task that is not one of the
// person's own: Todoist lists only personal labels, and a task of a shared
// project also carries the names of other people's.
func (s *sync) criaBefore(u *user.User, headers map[string]string, count *int64) error {
	c := &criaImport{
		plan:    &imported.Import{Source: criaSource},
		created: map[string]*imported.Project{},
		members: map[string][]string{},
		zone:    s.criaZone(),
		zones:   schedule.Zones{},
		all:     map[string]*models.TaskWithComments{},
		names:   map[string]string{},
		lists:   map[string]*models.ProjectWithTasksAndBuckets{},
	}
	c.plan.Again = criaKeyAgain.GetBool()
	s.criaProjectsOnce()
	for _, person := range s.Collaborators {
		if person != nil && person.ID != "" {
			c.names[person.ID] = strings.TrimSpace(person.FullName)
		}
	}
	if s.User != nil {
		c.plan.Me = s.User.ID
	}
	for _, state := range append(append([]*criaCollaboratorState{}, s.CollaboratorStates...), s.CollaboratorsStates...) {
		if state == nil || state.IsDeleted || state.State != "active" || state.UserID == "" {
			continue
		}
		// Named once, also when both keys of the answer name them.
		if !slices.Contains(c.members[state.ProjectID], state.UserID) {
			c.members[state.ProjectID] = append(c.members[state.ProjectID], state.UserID)
		}
	}

	// A task once: an archived project's answer may have one that is among
	// the completed tasks too.
	listed := make(map[string]bool, len(s.Items))
	s.Items = criaKeep(s.Items, func(i *item) bool {
		again := listed[i.ID]
		listed[i.ID] = true
		return !again
	})

	var shared []string
	for _, p := range s.Projects {
		if p == nil {
			continue
		}
		// Todoist's documentation names the flag "shared", its answers
		// "is_shared". Whichever it is, and should it be neither one day: a
		// project that two people are in is shared.
		p.Shared = p.Shared || p.CriaIsShared || len(c.members[p.ID]) > 1
		// Once, also when Todoist lists it twice.
		if p.Shared && !p.IsDeleted && !slices.Contains(shared, p.ID) {
			shared = append(shared, p.ID)
		}
	}
	c.counts.shared = len(shared)
	// Nothing is looked up for an import nothing is shared in.
	var here map[string]int64
	if len(shared) > 0 {
		var err error
		if here, c.apart, err = criaProjectsHere(shared, u, c.plan.Me); err != nil {
			return fmt.Errorf("looking up the shared projects an earlier import brought: %w", err)
		}
	}
	if err := c.leaveOut(s, here); err != nil {
		return fmt.Errorf("leaving out the shared projects that are here: %w", err)
	}
	var err error
	if c.counts.unasked, err = s.criaOneByOne(headers, count, listed, here); err != nil {
		return err
	}
	c.ownOnlyWithTasks(s)
	s.criaNoFiles(c)
	s.criaOwnReminders(c.plan.Me)
	if err := c.takeReminders(s); err != nil {
		return fmt.Errorf("reading the reminders: %w", err)
	}
	s.criaNameLabels()
	s.cria = c
	return nil
}

// criaKeep is a list without what is nil and without what keep refuses, in
// a list of its own.
func criaKeep[T any](all []*T, keep func(*T) bool) []*T {
	kept := all[:0:0]
	for _, one := range all {
		if one != nil && keep(one) {
			kept = append(kept, one)
		}
	}
	return kept
}

// leaveOut takes the projects that are here already out of what upstream
// converts, with those of their tasks an earlier import brought and what
// belongs to those tasks. The tasks no import brought stay, with their
// comments and reminders: upstream converts a task whose project it
// doesn't have and puts it in no project, and criaImport.task gives it to
// the project that is here, to be created there. A project that is
// archived here stays too, as one of the person's own, for those tasks. A
// reminder whose moment can't be read fails the import, as it does in
// upstream's conversion.
func (c *criaImport) leaveOut(s *sync, here map[string]int64) error {
	if len(here) == 0 {
		return nil
	}
	colors := map[string]string{}
	for _, l := range s.Labels {
		if l != nil {
			colors[l.Name] = todoistColors[l.Color]
		}
	}

	// Which of their tasks an earlier import brought. The others stay in
	// what upstream converts, with their comments and reminders: its
	// conversion puts a task of a project it doesn't have in no project,
	// and criaImport.task gives it to the one that is here.
	var ids []string
	for _, i := range s.Items {
		if _, isHere := here[i.ProjectID]; isHere {
			ids = append(ids, i.ID)
		}
	}
	brought, err := criaTasksBrought(ids)
	if err != nil {
		return err
	}

	localIDs := make([]int64, 0, len(here))
	for _, localID := range here {
		localIDs = append(localIDs, localID)
	}
	archived, err := criaArchivedHere(localIDs)
	if err != nil {
		return err
	}

	kept := map[string]*imported.Project{}
	c.here, c.own = kept, map[string]bool{}
	if c.apart == nil {
		c.apart = map[string]bool{}
	}
	s.Projects = criaKeep(s.Projects, func(p *project) bool {
		localID, isHere := here[p.ID]
		if !isHere {
			return true
		}
		// Named twice by the service: the first one counts.
		if kept[p.ID] != nil {
			return false
		}
		project := &imported.Project{ID: p.ID, LocalID: localID}
		kept[p.ID] = project
		c.plan.Here = append(c.plan.Here, project)
		if !archived[localID] {
			return false
		}
		// Archived here: it stays as a project of the person's own for the
		// tasks no import brought, apart from the one that is here and
		// archived like it (ownOnlyWithTasks drops it when it has none).
		c.own[p.ID], c.apart[p.ID] = true, true
		p.IsArchived = true
		return true
	})

	tasks := map[string]*imported.Task{}
	dues := map[string]*dueDate{}
	s.Items = criaKeep(s.Items, func(i *item) bool {
		project, isHere := kept[i.ProjectID]
		isHere = isHere && brought[i.ID]
		if isHere {
			dues[i.ID] = i.Due
			task := &imported.Task{ID: i.ID, Responsible: i.ResponsibleUID}
			for _, name := range i.Labels {
				task.Labels = append(task.Labels, imported.Label{Title: name, HexColor: colors[name]})
			}
			tasks[i.ID] = task
			project.Tasks = append(project.Tasks, task)
		}
		return !isHere
	})

	var unread error
	s.Reminders = criaKeep(s.Reminders, func(r *reminder) bool {
		task, isHere := tasks[r.ItemID]
		if !isHere {
			return true
		}
		// Only this person's own.
		if !criaOwnReminder(r, c.plan.Me) {
			return false
		}
		read, ok, err := c.reminderOf(r, dues[r.ItemID])
		switch {
		case err != nil:
			unread = errors.Join(unread, err)
		case ok:
			task.Reminders = append(task.Reminders, read)
			c.counts.reminders++
		default:
			c.counts.lost++
		}
		return false
	})
	if unread != nil {
		return unread
	}

	s.Notes = criaKeep(s.Notes, func(n *note) bool { return tasks[n.ItemID] == nil })
	// A project that stays as the person's own keeps its sections and notes.
	s.ProjectNotes = criaKeep(s.ProjectNotes, func(n *projectNote) bool { return kept[n.ProjectID] == nil || c.own[n.ProjectID] })
	s.Sections = criaKeep(s.Sections, func(section *section) bool { return kept[section.ProjectID] == nil || c.own[section.ProjectID] })
	return nil
}

// ownOnlyWithTasks takes the projects that are kept for the tasks of an
// archived project no import brought out again where there is no such
// task, with their sections and notes: nobody gets an empty list.
func (c *criaImport) ownOnlyWithTasks(s *sync) {
	if len(c.own) == 0 {
		return
	}
	has := map[string]bool{}
	for _, i := range s.Items {
		if i != nil {
			has[i.ProjectID] = true
		}
	}
	gone := func(projectID string) bool { return c.own[projectID] && !has[projectID] }
	s.Projects = criaKeep(s.Projects, func(p *project) bool { return !gone(p.ID) })
	// With its sections and notes: upstream's conversion looks up the project of each.
	s.Sections = criaKeep(s.Sections, func(section *section) bool { return !gone(section.ProjectID) })
	s.ProjectNotes = criaKeep(s.ProjectNotes, func(n *projectNote) bool { return !gone(n.ProjectID) })
}

// criaNoFiles takes the attached files off the comments of the tasks that
// are created in a project that is here: a file is not brought there
// (imported.Task.New), and upstream's conversion would download each for
// nothing. Not off those of a subtask whose parent upstream creates in
// another project: upstream creates it there with its parent, files and
// all.
func (s *sync) criaNoFiles(c *criaImport) {
	if len(c.here) == 0 {
		return
	}
	// Created by Cria, in a project that is here and takes writing.
	ours := func(projectID string) bool { return c.here[projectID] != nil && !c.own[projectID] }
	projectOf := make(map[string]string, len(s.Items))
	for _, i := range s.Items {
		if i != nil {
			projectOf[i.ID] = i.ProjectID
		}
	}
	created := map[string]bool{}
	for _, i := range s.Items {
		if i == nil || !ours(i.ProjectID) {
			continue
		}
		if above, converted := projectOf[i.ParentID]; i.ParentID != "" && converted && !ours(above) {
			continue
		}
		created[i.ID] = true
	}
	for _, n := range s.Notes {
		if n != nil && created[n.ItemID] {
			n.FileAttachment = nil
		}
	}
}

// criaOwnReminders takes other people's reminders out of what upstream
// converts. A reminder here is the task's and reaches everyone who follows
// it, so only the importing person's own come over.
func (s *sync) criaOwnReminders(me string) {
	s.Reminders = criaKeep(s.Reminders, func(r *reminder) bool {
		return criaOwnReminder(r, me)
	})
}

// criaOwnReminder tells whether a reminder is the importing person's own:
// Todoist names them as the one to notify, or nobody, or didn't say who
// imports.
func criaOwnReminder(r *reminder, me string) bool {
	return r.NotifyUID == "" || me == "" || r.NotifyUID == me
}

// criaNameLabels adds a label for every name a task carries that the
// person has no label of.
func (s *sync) criaNameLabels() {
	named := map[string]bool{}
	for _, l := range s.Labels {
		if l != nil {
			named[l.Name] = true
		}
	}
	for _, i := range s.Items {
		if i == nil {
			continue
		}
		for _, name := range i.Labels {
			if name == "" || named[name] {
				continue
			}
			named[name] = true
			s.Labels = append(s.Labels, &label{Name: name})
		}
	}
}

// project runs for each project upstream converts.
func (c *criaImport) project(p *project, into *models.ProjectWithTasksAndBuckets) {
	if c == nil {
		return
	}
	// Once each: criaProjectsOnce saw to that.
	if c.lists[p.ID] == nil {
		c.lists[p.ID] = into
		c.order = append(c.order, p)
	}
	// The account's inbox becomes the person's inbox here (imported.Import.Inbox).
	if p.CriaInbox && !p.Shared && !p.IsDeleted && !p.IsArchived && c.plan.Inbox == nil {
		c.plan.Inbox = &into.Project
	}
	if !p.Shared || p.IsDeleted || c.apart[p.ID] {
		return
	}
	// Once each, as above.
	if _, twice := c.created[p.ID]; twice {
		return
	}
	created := &imported.Project{ID: p.ID, Members: c.members[p.ID], Local: &into.Project}
	c.created[p.ID] = created
	c.plan.New = append(c.plan.New, created)
}

// task runs for each task upstream converts.
func (c *criaImport) task(i *item, into *models.TaskWithComments) {
	if c == nil {
		return
	}
	c.all[i.ID] = into
	c.dates(i, into)
	// Of a shared project that is here, and still converted: no import
	// brought it, and it is created there.
	if project, isHere := c.here[i.ProjectID]; isHere && !c.own[i.ProjectID] {
		c.counts.created++
		project.Tasks = append(project.Tasks, &imported.Task{ID: i.ID, Responsible: i.ResponsibleUID, New: &into.Task})
		return
	}
	project, shared := c.created[i.ProjectID]
	if !shared {
		return
	}
	project.Tasks = append(project.Tasks, &imported.Task{ID: i.ID, Responsible: i.ResponsibleUID, Local: &into.Task})
}

// criaAfter is what runs in the import's transaction when upstream has
// created what it converted: the projects and tasks have their ids. Nil
// when Cria does nothing with this import.
func (s *sync) criaAfter(u *user.User) func(tx *xorm.Session) error {
	if s.cria == nil {
		return nil
	}
	return func(tx *xorm.Session) error {
		counts := s.cria.counts
		log.Infof("[Cria import] %s, user %d: read %d completed tasks, passed over %d that an earlier import brought to shared projects that are here and has %d tasks for those projects that none seems to have brought, %d shared projects, %d tasks due at a time, %d repeat rules and %d repeats it has no rule for, %d reminders and %d it has nothing for",
			criaSource, u.ID, s.completed, counts.unasked, counts.created, counts.shared, counts.timed, counts.rules, counts.unread, counts.reminders, counts.lost)
		_, err := s.cria.plan.Finish(tx, u.ID)
		return criaSayAgain(err)
	}
}
