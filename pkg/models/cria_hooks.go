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

package models

import (
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cron"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/utils"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/builder"
	"xorm.io/xorm"
)

// Cria's hooks into the task lifecycle. pkg/cria registers them, so upstream's
// code never imports Cria's; each call site in an upstream file is one line
// marked // cria: and listed in CRIA.md.

// CriaOccurrence is the next occurrence of a task repeated by a Cria rule.
type CriaOccurrence struct {
	// The task's new due date.
	Next time.Time
	// The time that moves to Next: the old due date, or the completion time
	// for a task without one. Start, end and reminders move by the same amount.
	From time.Time
}

// CriaTaskHooks are functions pkg/cria runs at points in a task's life. Any may be nil.
type CriaTaskHooks struct {
	// NextOccurrence runs, in the update's transaction, when an open task is
	// marked done. hasRule is false when the task has no Cria recurrence.
	// With a rule, a nil next means the rule has run out: the task completes.
	NextOccurrence func(s *xorm.Session, task *Task, now time.Time) (hasRule bool, next *CriaOccurrence, err error)
	// Duplicated runs after tasks are duplicated: old task id to new task id.
	Duplicated func(s *xorm.Session, newTaskIDs map[int64]int64) error
	// Purged runs when a task is deleted for good, before its row goes.
	Purged func(s *xorm.Session, taskID int64) error
	// AssigneesSet runs when a task's assignees were replaced as a whole.
	// Upstream sends no event when that only removes assignees.
	AssigneesSet func(s *xorm.Session, taskID int64) error
}

// CriaTaskSchedule is what a task's stored Cria schedule says about its
// dates, for code that writes a task out from the task alone: CalDAV. Set
// with schedule.Attach, by code that needs it.
type CriaTaskSchedule struct {
	// HasTime is false for an all-day due date.
	HasTime bool
	// Rule is the RFC 5545 recurrence rule, or empty.
	Rule string
	// Location is the time zone the rule and the all-day date are read in.
	Location *time.Location
}

var criaTaskHooks []CriaTaskHooks

// AddCriaTaskHooks registers hooks. Call it only from an init() function.
func AddCriaTaskHooks(h CriaTaskHooks) {
	criaTaskHooks = append(criaTaskHooks, h)
}

var criaTestSetups []func(x *xorm.Engine) error

// AddCriaTestSetup registers a function SetupTests runs once on the test
// database after creating upstream's tables. pkg/migration uses it to add
// Cria's tables, so any test binary that links Cria's code has them. Call it
// only from an init() function.
func AddCriaTestSetup(f func(x *xorm.Engine) error) {
	criaTestSetups = append(criaTestSetups, f)
}

// criaRepeat is set on a task while an update repeats it by a Cria rule.
type criaRepeat struct {
	CriaOccurrence
}

// criaPrepareRepeat runs before an update decides how to treat a done task.
// A Cria rule replaces upstream's repeat_after/repeat_mode, which are cleared.
func criaPrepareRepeat(s *xorm.Session, old, t *Task) error {
	if old.Done || !t.Done {
		return nil
	}
	for _, h := range criaTaskHooks {
		if h.NextOccurrence == nil {
			continue
		}
		hasRule, next, err := h.NextOccurrence(s, old, time.Now())
		if err != nil {
			return err
		}
		if !hasRule {
			continue
		}
		old.RepeatAfter, old.RepeatMode = 0, TaskRepeatModeDefault
		t.RepeatAfter, t.RepeatMode = 0, TaskRepeatModeDefault
		if next != nil {
			r := &criaRepeat{CriaOccurrence: *next}
			old.cria, t.cria = r, r
		}
		return nil
	}
	return nil
}

// criaPrepareRepeatOnDone is criaPrepareRepeat for callers that hold only the
// task itself, already marked done, like a move into a Kanban done bucket.
func criaPrepareRepeatOnDone(s *xorm.Session, t *Task) error {
	old := *t
	old.Done = false
	return criaPrepareRepeat(s, &old, t)
}

// apply moves t to the next occurrence and reopens it, as upstream's
// setTaskDates* do for its own repeat modes.
func (r *criaRepeat) apply(old, t *Task) {
	t.DueDate = r.Next
	t.Reminders = old.Reminders
	for _, reminder := range t.Reminders {
		if !reminder.Reminder.IsZero() {
			reminder.Reminder = shiftTime(reminder.Reminder, r.From, r.Next)
		}
	}
	if !old.StartDate.IsZero() {
		t.StartDate = shiftTime(old.StartDate, r.From, r.Next)
	}
	if !old.EndDate.IsZero() {
		t.EndDate = shiftTime(old.EndDate, r.From, r.Next)
	}
	t.Done = false
}

// criaTasksDuplicated runs the Duplicated hooks: old task id to new task id.
func criaTasksDuplicated(s *xorm.Session, newTaskIDs map[int64]int64) error {
	for _, h := range criaTaskHooks {
		if h.Duplicated == nil {
			continue
		}
		if err := h.Duplicated(s, newTaskIDs); err != nil {
			return err
		}
	}
	return nil
}

func criaTaskAssigneesSet(s *xorm.Session, taskID int64) error {
	for _, h := range criaTaskHooks {
		if h.AssigneesSet == nil {
			continue
		}
		if err := h.AssigneesSet(s, taskID); err != nil {
			return err
		}
	}
	return nil
}

func criaTaskPurged(s *xorm.Session, taskID int64) error {
	for _, h := range criaTaskHooks {
		if h.Purged == nil {
			continue
		}
		if err := h.Purged(s, taskID); err != nil {
			return err
		}
	}
	return nil
}

var criaProjectHolds []func(s *xorm.Session, projectID int64) (bool, error)

// AddCriaProjectHolds registers a function that tells whether Cria has
// rows of its own for a project that a person set up there, and that
// would be lost with it. Call it only from an init() function.
func AddCriaProjectHolds(f func(s *xorm.Session, projectID int64) (bool, error)) {
	criaProjectHolds = append(criaProjectHolds, f)
}

// CriaProjectHolds tells whether any of Cria's packages has something of
// its own for the project: one that looks empty by upstream's tables is
// not, then.
func CriaProjectHolds(s *xorm.Session, projectID int64) (bool, error) {
	for _, f := range criaProjectHolds {
		holds, err := f(s, projectID)
		if err != nil || holds {
			return holds, err
		}
	}
	return false, nil
}

var criaProjectDuplicated []func(s *xorm.Session, oldProjectID, newProjectID int64, newTaskIDs map[int64]int64) error

// AddCriaProjectDuplicated registers a function that runs, in the
// duplication's transaction, once a project's tasks are copied: for Cria's
// rows of the project. newTaskIDs is old task id to new task id. Call it
// only from an init() function.
func AddCriaProjectDuplicated(f func(s *xorm.Session, oldProjectID, newProjectID int64, newTaskIDs map[int64]int64) error) {
	criaProjectDuplicated = append(criaProjectDuplicated, f)
}

func criaProjectIsDuplicated(s *xorm.Session, oldProjectID, newProjectID int64, newTaskIDs map[int64]int64) error {
	for _, f := range criaProjectDuplicated {
		if err := f(s, oldProjectID, newProjectID, newTaskIDs); err != nil {
			return err
		}
	}
	return nil
}

type criaCron struct {
	schedule string
	job      func()
}

var criaCrons []criaCron

// AddCriaCron registers a job the server runs on a cron schedule, once its
// cron has started. Call it only from an init() function.
func AddCriaCron(schedule string, job func()) {
	criaCrons = append(criaCrons, criaCron{schedule: schedule, job: job})
}

// RegisterCriaCrons schedules the jobs added with AddCriaCron.
func RegisterCriaCrons() {
	for _, c := range criaCrons {
		if err := cron.Schedule(c.schedule, c.job); err != nil {
			log.Fatalf("Could not register a Cria cron job: %s", err)
		}
	}
}

var criaUserDeleted []func(s *xorm.Session, userID int64) error

// AddCriaUserDeleted registers a function DeleteUser runs, in its
// transaction, before the user's row goes: for Cria's rows of the user. Call
// it only from an init() function.
func AddCriaUserDeleted(f func(s *xorm.Session, userID int64) error) {
	criaUserDeleted = append(criaUserDeleted, f)
}

func criaUserIsDeleted(s *xorm.Session, userID int64) error {
	for _, f := range criaUserDeleted {
		if err := f(s, userID); err != nil {
			return err
		}
	}
	return nil
}

var criaProjectUnshared []func(s *xorm.Session, projectIDs []int64) error

// AddCriaProjectUnshared registers a function that runs for the projects
// someone's access to is taken away, all at once, in that transaction: a share of the
// project, a person's or a team's, a team that is deleted or that someone
// leaves or is taken out of, or a new owner. It runs from upstream's
// cleanupAfterProjectAccessLossForUsers, which all of those call. Call it
// only from an init() function.
func AddCriaProjectUnshared(f func(s *xorm.Session, projectIDs []int64) error) {
	criaProjectUnshared = append(criaProjectUnshared, f)
}

func criaProjectsAreUnshared(s *xorm.Session, projectIDs []int64) error {
	if len(projectIDs) == 0 {
		return nil
	}
	for _, f := range criaProjectUnshared {
		if err := f(s, projectIDs); err != nil {
			return err
		}
	}
	return nil
}

// CriaProjectTitles are the titles of the projects a user can read that
// aren't archived, in the order the app lists them, limit at the most. It
// asks who may read what the way the project list does, and reads nothing
// but titles: no owners, views, favourites or saved filters.
func CriaProjectTitles(s *xorm.Session, userID int64, limit int) ([]string, error) {
	access, err := getProjectAccessForUser(s, userID)
	if err != nil {
		return nil, err
	}
	if len(access.permissions) == 0 {
		return nil, nil
	}
	var titles []string
	err = s.Table("projects").
		Where(builder.And(access.cond("id", PermissionRead), builder.Eq{"is_archived": false})).
		OrderBy("position, id").
		Limit(limit).
		Cols("title").
		Find(&titles)
	return titles, err
}

// CriaSharedProjects reports which of the given projects are shared with a
// person or a team themselves: not the ones that are only through a parent.
// It reads the two tables of shares and nothing of who they are with.
func CriaSharedProjects(s *xorm.Session, projectIDs []int64) (map[int64]bool, error) {
	shared := make(map[int64]bool, len(projectIDs))
	if len(projectIDs) == 0 {
		return shared, nil
	}
	for _, table := range []any{&ProjectUser{}, &TeamProject{}} {
		var ids []int64
		if err := s.Table(table).Distinct("project_id").In("project_id", projectIDs).Find(&ids); err != nil {
			return nil, err
		}
		for _, id := range ids {
			shared[id] = true
		}
	}
	return shared, nil
}

// CriaReadableProjectsCond is a condition that a column has the id of a
// project a can read, by the check the task and project lists use.
func CriaReadableProjectsCond(s *xorm.Session, a web.Auth, column string) (builder.Cond, error) {
	return accessibleProjectIDsCond(s, a, column)
}

// CriaReadableProjects reports which of the given projects a can read. It is
// the batch form of Project.CanRead and runs the same check, so the two can't
// disagree. A project that doesn't exist, or is in the trash, is not readable.
func CriaReadableProjects(s *xorm.Session, a web.Auth, projectIDs []int64) (map[int64]bool, error) {
	permissions, err := checkReadPermissionsForProjects(s, a, projectIDs)
	if IsErrProjectDoesNotExist(err) {
		// The batch check fails as a whole when one project is gone, so ask
		// for each on its own. Rare: a task normally goes with its project.
		readable := make(map[int64]bool, len(projectIDs))
		for _, id := range projectIDs {
			one, err := checkReadPermissionsForProjects(s, a, []int64{id})
			if IsErrProjectDoesNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			readable[id] = one[id] != nil && one[id].canRead
		}
		return readable, nil
	}
	if err != nil {
		return nil, err
	}
	readable := make(map[int64]bool, len(permissions))
	for id, permission := range permissions {
		readable[id] = permission.canRead
	}
	return readable, nil
}

// CriaOverdue is one user's open overdue tasks.
type CriaOverdue struct {
	UserID int64
	// The tasks' ids, the one overdue longest first.
	TaskIDs []int64
}

// CriaOverdueTasks returns the users whose time of day for overdue reminders
// falls in the minute of now, each with their overdue tasks: who upstream's
// overdue job would mail in that minute, and what about. It runs the job's
// own query (getUndoneOverdueTasks), so the two can't disagree. Only users
// who have the reminders on are included, and of those only the ones users
// matches: a condition on the users table, like builder.In("users.id", ...),
// or nil for all. Sorted by user id.
//
// The job's query reads every open task that is due, whoever it is for. So
// this first asks whether any of the users has their time of day now, and
// in most minutes ends there.
//
// The job's query fails as a whole on a user whose stored time zone doesn't
// load. Those users are left out of it here, so that the others due in the
// same minute are still found; they are never due themselves.
func CriaOverdueTasks(s *xorm.Session, now time.Time, users builder.Cond) ([]*CriaOverdue, error) {
	var cond builder.Cond = builder.Eq{"users.overdue_tasks_reminders_enabled": true}
	if users != nil {
		cond = builder.And(cond, users)
	}
	anyone, unloadable, err := criaOverdueTimeIsNow(s, now, cond)
	if err != nil {
		return nil, fmt.Errorf("read the users' times of day: %w", err)
	}
	if !anyone {
		return nil, nil
	}
	if len(unloadable) > 0 {
		// A user without a time zone has NULL there, which NOT IN alone
		// would leave out too.
		cond = builder.And(cond, builder.Or(
			builder.IsNull{"users.timezone"},
			builder.NotIn("users.timezone", unloadable),
		))
	}
	uts, err := getUndoneOverdueTasks(s, now, cond)
	if err != nil {
		return nil, fmt.Errorf("read the overdue tasks: %w", err)
	}
	out := make([]*CriaOverdue, 0, len(uts))
	for userID, ut := range uts {
		tasks := ut.allTasks()
		sort.Slice(tasks, func(i, j int) bool {
			if !tasks[i].DueDate.Equal(tasks[j].DueDate) {
				return tasks[i].DueDate.Before(tasks[j].DueDate)
			}
			return tasks[i].ID < tasks[j].ID
		})
		overdue := &CriaOverdue{UserID: userID, TaskIDs: make([]int64, 0, len(tasks))}
		for _, task := range tasks {
			overdue.TaskIDs = append(overdue.TaskIDs, task.ID)
		}
		out = append(out, overdue)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	return out, nil
}

// criaOverdueTimeIsNow reports whether any user cond matches may have their
// time of day for overdue reminders in the minute of now. It reads the few
// different times and time zones those users have, and asks
// criaOverdueTimeFallsIn about each. It also returns the time zones among
// them that don't load.
func criaOverdueTimeIsNow(s *xorm.Session, now time.Time, cond builder.Cond) (anyone bool, unloadable []string, err error) {
	var settings []*user.User
	err = s.Where(cond).Distinct("timezone", "overdue_tasks_reminders_time").Find(&settings)
	if err != nil {
		return false, nil, err
	}
	// Each time zone is loaded once for the run, as upstream's query has it:
	// loading reads the zone's file. nil for one that doesn't load.
	zones := make(map[string]*time.Location)
	for _, setting := range settings {
		tz, asked := zones[setting.Timezone]
		if !asked {
			var loads bool
			if tz, loads = criaOverdueZone(setting.Timezone); !loads {
				unloadable = append(unloadable, setting.Timezone)
			}
			zones[setting.Timezone] = tz
		}
		// All of them are looked at, for the zones that don't load; the
		// time is asked about only until someone is due.
		if tz != nil && !anyone {
			anyone = criaOverdueTimeFallsIn(now, tz, setting.OverdueTasksRemindersTime)
		}
	}
	return anyone, unloadable, nil
}

// The time zones already logged as not loading. Once each: the job asks
// every minute.
var criaWarnedTimezones sync.Map

// criaOverdueZone is the time zone a user's overdue reminders are timed in:
// their own, or the server's without one. False when theirs doesn't load.
func criaOverdueZone(timezone string) (*time.Location, bool) {
	if timezone == "" {
		return config.GetTimeZone(), true
	}
	tz, err := time.LoadLocation(timezone)
	if err != nil {
		if _, again := criaWarnedTimezones.LoadOrStore(timezone, true); !again {
			log.Errorf("[Cria] Overdue reminders: the time zone %q of a user does not load; users with it get no overdue push", timezone)
		}
		return nil, false
	}
	return tz, true
}

// criaOverdueTimeFallsIn reports whether a user in this time zone, with this
// time of day for overdue reminders, is due in the minute of now. It is a
// copy of the rule in getUndoneOverdueTasks, which a test compares with the
// original (TestCriaOverdueTimeAgreesWithUpstream), so a sync that changes
// upstream's shows. As there, a time that doesn't parse is never due. A
// user whose time zone doesn't load never gets here: upstream's query fails
// on one, so CriaOverdueTasks keeps them out of it.
func criaOverdueTimeFallsIn(now time.Time, tz *time.Location, at string) bool {
	if at == "" {
		at = config.DefaultSettingsOverdueTaskRemindersTime.GetString()
	}
	if at == "" {
		at = "09:00"
	}
	tm, err := time.Parse("15:04", at)
	if err != nil {
		if tm, err = time.Parse("3:04", at); err != nil {
			return false
		}
	}
	now = utils.GetTimeWithoutSeconds(now)
	nowInTz := now.In(tz)
	due := time.Date(nowInTz.Year(), nowInTz.Month(), nowInTz.Day(), tm.Hour(), tm.Minute(), 0, 0, tz)
	return !due.Before(now) && due.Before(now.Add(time.Minute))
}

// CriaAssignQuietly makes a user an assignee of tasks of one project without
// notifying anyone. For an import, which assigns many tasks at once to
// people who already had them elsewhere. It follows upstream's
// addNewAssigneeByID in what it checks and writes: the user can read the
// project, and gets the rows and the implicit subscriptions. Its event goes
// out for each task when the session commits, marked CriaQuiet: the audit
// log and webhooks get it, SendTaskAssignedNotification skips it. Tasks
// that are not in the project, or that the user is an assignee of already,
// are left alone. It returns the rest; none, without an error, when the
// user can't read the project. It asks that itself, also of a caller that
// knows: it writes assignees, and whoever calls it next may not have asked.
// The event's task is as it was read here, before the caller marks it as
// changed: its "updated" is the earlier one.
// Marking them as changed is the caller's, with CriaTasksChanged, once for
// all it wrote.
func CriaAssignQuietly(s *xorm.Session, projectID int64, u *user.User, taskIDs []int64) (assigned []int64, err error) {
	if len(taskIDs) == 0 {
		return nil, nil
	}
	project, err := GetProjectSimpleByID(s, projectID)
	if err != nil {
		return nil, err
	}
	canRead, _, err := project.CanRead(s, u)
	if err != nil || !canRead {
		return nil, err
	}

	var assign []int64
	// Over all pieces: a task named twice is assigned once.
	already := map[int64]bool{}
	for _, some := range CriaChunks(taskIDs) {
		var inProject []int64
		if err := s.Table("tasks").Where("project_id = ? AND deleted_at IS NULL", projectID).In("id", some).Cols("id").Find(&inProject); err != nil {
			return nil, err
		}
		var has []int64
		if err := s.Table("task_assignees").Where("user_id = ?", u.ID).In("task_id", some).Cols("task_id").Find(&has); err != nil {
			return nil, err
		}
		for _, id := range has {
			already[id] = true
		}
		for _, id := range inProject {
			if !already[id] {
				already[id] = true
				assign = append(assign, id)
			}
		}
	}
	for _, some := range CriaChunks(assign) {
		rows := make([]*TaskAssginee, 0, len(some))
		for _, id := range some {
			rows = append(rows, &TaskAssginee{TaskID: id, UserID: u.ID})
		}
		if _, err := s.Insert(&rows); err != nil {
			return nil, err
		}
		var tasks []*Task
		if err := s.In("id", some).Find(&tasks); err != nil {
			return nil, err
		}
		for _, task := range tasks {
			events.DispatchOnCommit(s, &TaskAssigneeCreatedEvent{Task: task, Assignee: u, Doer: u, CriaQuiet: true})
		}
	}
	if err := criaSubscribeImplicitly(s, u.ID, assign); err != nil {
		return nil, err
	}
	return assign, nil
}

// CriaProjectAccess is what a user may do with a project in their own
// right.
type CriaProjectAccess struct {
	Project *Project
	// What they may do, when Has: false for no access at all.
	Permission Permission
	Has        bool
}

// CriaUserAccess is all a user may do with projects in their own right,
// read once: as the owner, by a share of theirs or of a team of theirs, on
// a project or one above it. Unlike CanRead and CanWrite it knows no
// instance admin, who may do everything without being one of a project's
// people, and it doesn't refuse an archived project: Project.IsArchived
// tells, also for a project below an archived one.
type CriaUserAccess struct {
	userID int64
	access *projectAccess
}

// CriaUserAccessOf reads it, with upstream's getProjectAccessForUser.
func CriaUserAccessOf(s *xorm.Session, userID int64) (*CriaUserAccess, error) {
	access, err := getProjectAccessForUser(s, userID)
	if err != nil {
		return nil, err
	}
	return &CriaUserAccess{userID: userID, access: access}, nil
}

// Projects tells what the user may do with these projects, which it reads.
// A project that is gone, or in the trash, is not in the answer.
func (a *CriaUserAccess) Projects(s *xorm.Session, projectIDs []int64) (map[int64]*CriaProjectAccess, error) {
	accesses := make(map[int64]*CriaProjectAccess, len(projectIDs))
	for _, some := range CriaChunks(projectIDs) {
		var projects []*Project
		if err := s.In("id", some).And(builder.IsNull{"deleted_at"}).Find(&projects); err != nil {
			return nil, err
		}
		for _, project := range projects {
			access := &CriaProjectAccess{Project: project}
			if project.OwnerID == a.userID {
				access.Permission, access.Has = PermissionAdmin, true
			} else {
				access.Permission, access.Has = a.access.permission(project.ID)
			}
			accesses[project.ID] = access
		}
	}
	return accesses, nil
}

// CriaTasksChanged marks tasks of a project, and the project, as changed
// now, as upstream's touchTaskAndProject does for one task. For code that
// wrote rows of the tasks themselves (an assignee, a label, a reminder)
// without an event: what reads by when things changed, like CalDAV, then
// sees it.
func CriaTasksChanged(s *xorm.Session, projectID int64, taskIDs []int64) error {
	if len(taskIDs) == 0 {
		return nil
	}
	for _, some := range CriaChunks(taskIDs) {
		if _, err := s.In("id", some).Cols("updated").Update(&Task{}); err != nil {
			return err
		}
	}
	return CriaProjectChanged(s, projectID)
}

// CriaLockTasksForWrite holds the views of the tasks' lists and then the
// tasks, in the order every write to a task takes them
// (lockViewsAndTasksForWrite), and returns each task as it is then. For
// code that looks at tasks before it changes them through upstream's own
// functions, which take the same locks again: taken in another order, two
// such writes can wait for each other. It fails with ErrTaskDoesNotExist
// when one of the tasks is gone.
func CriaLockTasksForWrite(s *xorm.Session, a web.Auth, taskIDs []int64) (map[int64]Task, error) {
	tasks, _, err := lockViewsAndTasksForWrite(s, a, taskIDs)
	return tasks, err
}

// CriaDeleteTaskQuietly moves a task to the trash as Task.Delete does, with
// its TaskDeletedEvent marked CriaQuiet: the audit log and webhooks get
// it, and nobody who follows the task or its list is notified. For a
// delete of many tasks at once, which would notify each of them of each.
func CriaDeleteTaskQuietly(s *xorm.Session, a web.Auth, taskID int64) error {
	return (&Task{ID: taskID, criaQuiet: true}).Delete(s, a)
}

// CriaCreateTasksQuietly creates tasks in a project that exists, as
// upstream's import creates those of a project it made
// (CreateTasksForImport), with each TaskCreatedEvent marked CriaQuiet: the
// audit log and webhooks get it, and nobody who follows the list, or is
// named in a description, is notified. For an import that adds many tasks
// at once to a list other people are in already. The tasks get their ids.
// Nobody is assigned: that is the caller's, with CriaAssignQuietly. Each
// goes to the project's default bucket.
//
// It asks nothing of who a is, nor whether the project is archived: the
// caller knows that they may write to the project, and that it takes
// writing.
func CriaCreateTasksQuietly(s *xorm.Session, projectID int64, tasks []*Task, a web.Auth) error {
	for _, t := range tasks {
		t.criaQuiet = true
		t.Assignees = nil
		// As upstream's import does before it creates them: an importer's
		// conversion puts ids of its own making here, for buckets it
		// creates itself, and one would be taken for a bucket of the project.
		t.BucketID = 0
	}
	return CreateTasksForImport(s, projectID, tasks, a)
}

// CriaProjectChanged marks a project as changed now, as upstream does when
// it is shared with someone.
func CriaProjectChanged(s *xorm.Session, projectID int64) error {
	return updateProjectLastUpdated(s, &Project{ID: projectID})
}

// criaSubscribeImplicitly is upstream's subscribeUserImplicitly for many
// tasks: a user follows each task they have no subscription of their own
// to, muted or not.
func criaSubscribeImplicitly(s *xorm.Session, userID int64, taskIDs []int64) error {
	for _, some := range CriaChunks(taskIDs) {
		var has []int64
		err := s.Table("subscriptions").Where("entity_type = ? AND user_id = ?", SubscriptionEntityTask, userID).
			In("entity_id", some).Cols("entity_id").Find(&has)
		if err != nil {
			return err
		}
		own := make(map[int64]bool, len(has))
		for _, id := range has {
			own[id] = true
		}
		rows := make([]*Subscription, 0, len(some))
		for _, id := range some {
			if !own[id] {
				rows = append(rows, &Subscription{EntityType: SubscriptionEntityTask, EntityID: id, UserID: userID})
			}
		}
		if len(rows) == 0 {
			continue
		}
		if _, err := s.Insert(&rows); err != nil {
			return err
		}
	}
	return nil
}

// CriaChunks cuts a list into pieces small enough for one statement's
// parameters on every supported database, with room for a few more: the
// one place that says how many that is.
func CriaChunks[T any](all []T) [][]T {
	return slices.Collect(slices.Chunk(all, 500))
}

// CriaLockProject makes whoever creates, moves, trashes or restores a task
// of the project wait until this transaction ends, and waits for one who
// is at it now: upstream takes the same lock for each of those, on the
// project's views (lockProjectViewsForPositionUpdate). For looking
// whether a project has tasks and acting on the answer in one piece.
func CriaLockProject(s *xorm.Session, projectID int64) error {
	_, err := lockProjectViewsForPositionUpdate(s, projectID)
	return err
}
