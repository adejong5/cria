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

// Package schedule holds a task's Cria schedule: whether its due date has a
// time, and an RFC 5545 recurrence rule that replaces upstream's repeat_after.
package schedule

import (
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// Schedule is one task's schedule. A task without a row has the zero
// schedule: an all-day due date and no Cria recurrence.
type Schedule struct {
	TaskID     int64  `xorm:"bigint not null pk" json:"task_id" readOnly:"true" doc:"The task this schedule belongs to."`
	HasTime    bool   `xorm:"bool not null default false" json:"has_time" doc:"Whether the task's due date has a meaningful time of day. False means the task is due on that day, whatever the time stored. Tasks made outside Cria's apps count as all-day until this is set."`
	Rule       string `xorm:"varchar(500) not null default '' 'rrule'" json:"rrule" maxLength:"500" doc:"An RFC 5545 recurrence rule without DTSTART, like \"FREQ=WEEKLY;BYDAY=MO,TH\" or \"FREQ=MONTHLY;BYDAY=2TU\". Empty for no Cria recurrence. Daily or less often; the time of day comes from the due date. Setting a rule clears the task's repeat_after and repeat_mode. COUNT counts down by one each time the task is done."`
	RepeatFrom string `xorm:"varchar(20) not null default 'due'" json:"repeat_from" enum:"due,completion" default:"due" doc:"\"due\": the next occurrence after the old due date, skipping missed ones. \"completion\": counted from when the task was done."`
	Timezone   string `xorm:"varchar(100) not null default ''" json:"timezone" maxLength:"100" doc:"The IANA time zone the rule is evaluated in, so a 9:00 task stays at 9:00 across DST changes. Visible to everyone who can read the task. Defaults to the server's time zone."`
	// Worked out on every read, never stored: it depends on the task's due
	// date and, for a task that repeats from completion, on today's date.
	RuleStalled *bool `xorm:"-" json:"rule_stalled,omitempty" readOnly:"true" doc:"True when the rule no longer produces a date from where it now counts: the due date was moved off the rule, or the task repeats from completion and today is off the rule. Completing the task then ends the repeat. Clients should warn and offer to change the rule or the due date. A rule that has merely run out (COUNT or UNTIL) is not stalled. False without a rule. Left out when the server hasn't worked it out yet: one request spends a limited time on new answers, so ask again for those."`

	Created time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"When the schedule was first saved."`
	Updated time.Time `xorm:"updated not null" json:"updated" readOnly:"true" doc:"When the schedule last changed."`
}

// TableName is the table's name.
func (*Schedule) TableName() string { return "cria_task_schedules" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261215232133",
		Description: "Create cria_task_schedules",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Schedule{}) //nolint:forbidigo // brand-new table
		},
	}})

	db.AddCriaTable(&Schedule{})

	models.AddCriaTaskHooks(models.CriaTaskHooks{
		NextOccurrence: nextOccurrence,
		Duplicated:     duplicate,
		Purged:         purge,
	})
}

// ChangedEvent is dispatched, once the change is committed, when a task's
// schedule was saved with a change or deleted. The caller dispatches the
// session's pending events, as for any of upstream's.
type ChangedEvent struct {
	TaskID int64 `json:"task_id"`
}

// Name defines the name for ChangedEvent
func (*ChangedEvent) Name() string { return "cria.task.schedule.changed" }

// Get returns a task's schedule, or the zero schedule when it has none.
// RuleStalled is not set: see MarkStalled.
// Permissions are the caller's to check.
func Get(s *xorm.Session, taskID int64) (*Schedule, error) {
	sch, _, err := Find(s, taskID)
	return sch, err
}

// Find is Get that also says whether the task has a stored schedule.
func Find(s *xorm.Session, taskID int64) (sch *Schedule, stored bool, err error) {
	sch = &Schedule{}
	stored, err = s.Where("task_id = ?", taskID).Get(sch)
	if err != nil {
		return nil, false, err
	}
	if !stored {
		return &Schedule{TaskID: taskID, RepeatFrom: RepeatFromDue}, false, nil
	}
	return sch, true, nil
}

// Zones loads each time zone once for a batch of schedules or dates: by
// name, with nil for a name that is no zone's. A nil Zones keeps nothing.
type Zones map[string]*time.Location

// Named is the zone of that name, or nil when there is none.
func (z Zones) Named(name string) *time.Location {
	loc, known := z[name]
	if !known {
		// Nil for a name that is no zone's.
		loc, _ = time.LoadLocation(name)
		if z != nil {
			z[name] = loc
		}
	}
	return loc
}

// of is a stored schedule's zone, as location gives it: the server's for
// no name, or a name that no longer loads.
func (z Zones) of(name string) *time.Location {
	if name != "" {
		if loc := z.Named(name); loc != nil {
			return loc
		}
	}
	return config.GetTimeZone()
}

// Attach sets CriaSchedule on tasks: nil without a stored schedule. Only
// code that needs the schedule with the task calls it (CalDAV, which writes
// a task out from the task alone), so other task reads don't pay for the
// query.
func Attach(s *xorm.Session, tasks ...*models.Task) error {
	if len(tasks) == 0 {
		return nil
	}
	byID := make(map[int64]*models.Task, len(tasks))
	ids := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		task.CriaSchedule = nil
		byID[task.ID] = task
		ids = append(ids, task.ID)
	}
	locations := Zones{}
	// In parts: a project's whole task list can hold more IDs than a database
	// takes as parameters of one query.
	for len(ids) > 0 {
		part := ids[:min(len(ids), attachAtOnce)]
		ids = ids[len(part):]
		var found []*Schedule
		if err := s.Where(builder.In("task_id", part)).Find(&found); err != nil {
			return err
		}
		for _, sch := range found {
			byID[sch.TaskID].CriaSchedule = onTask(sch, locations.of(sch.Timezone))
		}
	}
	return nil
}

// attachAtOnce is how many tasks Attach asks for in one query.
const attachAtOnce = 500

// OnTask is a stored schedule in the form tasks carry it (Task.CriaSchedule),
// for a caller that has just read or saved it and needn't load it again.
func OnTask(sch *Schedule) *models.CriaTaskSchedule {
	return onTask(sch, sch.Location())
}

func onTask(sch *Schedule, loc *time.Location) *models.CriaTaskSchedule {
	return &models.CriaTaskSchedule{HasTime: sch.HasTime, Rule: sch.Rule, Location: loc}
}

// touchTask moves the task's updated time, so clients that sync by it
// (CalDAV) fetch the task again after its schedule changed.
func touchTask(s *xorm.Session, taskID int64) (updated time.Time, err error) {
	updated = time.Now().Truncate(time.Second)
	_, err = s.ID(taskID).Cols("updated").NoAutoTime().Update(&models.Task{Updated: updated})
	return updated, err
}

// ZoneNamed is the time zone a person names as where they are. "Local" is
// the server's own, and no place a person is in.
func ZoneNamed(name string) (*time.Location, error) {
	zone, err := time.LoadLocation(name)
	if err != nil || name == "Local" {
		return nil, &ErrInvalidTimezone{Name: name}
	}
	return zone, nil
}

// location is a stored schedule's time zone, or the server's when the name no
// longer loads (the zone database can change under a stored name).
func location(name string) *time.Location {
	if name == "" {
		return config.GetTimeZone() // what a save would store for it
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return config.GetTimeZone()
	}
	return loc
}

// Location is the time zone the schedule's rule and all-day date are read
// in: its own, or the server's for a schedule not stored yet.
func (sch *Schedule) Location() *time.Location {
	return location(sch.Timezone)
}

// maxStalledWork is how long one call of MarkStalled spends working out new
// answers. A stalled rule takes up to about 2 ms and one that works far less,
// so this covers any ordinary list; a read must not be a way to make the
// server do unbounded work.
const maxStalledWork = 40 * time.Millisecond

// MarkStalled sets RuleStalled on schedules. due holds their tasks' due dates
// by task id. Get and GetMany leave the flag unset: only what is sent to a
// client needs it.
//
// Answers are remembered, so this is normally free. Once maxStalledWork has
// gone into new ones, the remaining schedules without a remembered answer
// keep a nil flag, and get their answer on a later call.
func MarkStalled(schedules []*Schedule, due map[int64]time.Time, now time.Time) {
	deadline := time.Now().Add(maxStalledWork)
	locations := Zones{}
	for _, sch := range schedules {
		if sch.Rule == "" {
			sch.RuleStalled = new(bool)
			continue
		}
		if answer, known := stalled(sch.Rule, sch.RepeatFrom, locations.of(sch.Timezone), due[sch.TaskID], now, deadline); known {
			sch.RuleStalled = &answer
		}
	}
}

// GetMany returns the schedules of the given tasks, the zero schedule for
// those without one. Permissions are the caller's to check.
func GetMany(s *xorm.Session, taskIDs []int64) ([]*Schedule, error) {
	found := make([]*Schedule, 0, len(taskIDs))
	if len(taskIDs) == 0 {
		return found, nil
	}
	if err := s.Where(builder.In("task_id", taskIDs)).Find(&found); err != nil {
		return nil, err
	}
	byTask := make(map[int64]*Schedule, len(found))
	for _, sch := range found {
		byTask[sch.TaskID] = sch
	}
	out := make([]*Schedule, 0, len(taskIDs))
	for _, id := range taskIDs {
		if sch, ok := byTask[id]; ok {
			out = append(out, sch)
			continue
		}
		out = append(out, &Schedule{TaskID: id, RepeatFrom: RepeatFromDue})
	}
	return out, nil
}

// Save validates and stores sch for its task. A rule clears the task's
// upstream repeat_after and repeat_mode, so the two never both apply, through
// a normal task update, so events fire as for any other change to the task. An
// empty time zone becomes the server's. sch comes back as stored.
// Permissions are the caller's to check.
func Save(s *xorm.Session, a web.Auth, sch *Schedule) error {
	_, err := SaveTouching(s, a, sch)
	return err
}

// SaveTouching is Save that also returns the task's new updated time, or the
// zero time when the save changed nothing and so left the task alone.
func SaveTouching(s *xorm.Session, a web.Auth, sch *Schedule) (taskUpdated time.Time, err error) {
	err = save(s, a, sch, &taskUpdated)
	return taskUpdated, err
}

// settle fills in what a schedule that is saved may leave out, and checks
// where it repeats from and its time zone, which it returns. loaded keeps
// the zones looked up, for a caller that settles many schedules; nil for
// one that settles one.
func (sch *Schedule) settle(loaded Zones) (*time.Location, error) {
	if sch.RepeatFrom == "" {
		sch.RepeatFrom = RepeatFromDue
	}
	if sch.RepeatFrom != RepeatFromDue && sch.RepeatFrom != RepeatFromCompletion {
		return nil, &ErrInvalidRepeatFrom{Value: sch.RepeatFrom}
	}
	if sch.Timezone == "" {
		// Not the saving user's own setting: the schedule is shared with
		// everyone who can read the task, and a user's time zone is private.
		sch.Timezone = config.GetTimeZone().String()
	}
	loc := loaded.Named(sch.Timezone)
	if loc == nil {
		return nil, &ErrInvalidTimezone{Name: sch.Timezone}
	}
	return loc, nil
}

func save(s *xorm.Session, a web.Auth, sch *Schedule, taskUpdated *time.Time) error {
	loc, err := sch.settle(nil)
	if err != nil {
		return err
	}

	// Locking the task row makes concurrent saves for one task take turns, so
	// two of them can't both insert.
	task, err := cria.LockTask(s, sch.TaskID)
	if err != nil {
		return err
	}

	before, exists, err := Find(s, sch.TaskID)
	if err != nil {
		return err
	}

	// The rule the task already has is not checked again. It may no longer
	// produce a date from where it now counts (rule_stalled says so), and
	// that must not stop a change to the rest of the schedule.
	switch {
	case sch.Rule == "":
	case exists && NormalRule(sch.Rule, loc) == NormalRule(before.Rule, loc):
		sch.Rule = before.Rule // the same rule, however it was written
	default:
		rule, err := ParseRule(sch.Rule, loc, countsFrom(sch.RepeatFrom, loc, task.DueDate, time.Now()))
		if err != nil {
			return err
		}
		sch.Rule = rule
	}
	// A save that changes nothing leaves the task alone: moving its updated
	// time would have every syncing client fetch it again.
	changed := !exists || before.HasTime != sch.HasTime || before.Rule != sch.Rule ||
		before.RepeatFrom != sch.RepeatFrom || before.Timezone != sch.Timezone
	switch {
	case !exists:
		_, err = s.Insert(sch)
	case changed:
		_, err = s.Where("task_id = ?", sch.TaskID).
			Cols("has_time", "rrule", "repeat_from", "timezone").
			Update(sch)
	}
	if err != nil {
		return err
	}
	if sch.Rule != "" && (task.RepeatAfter != 0 || task.RepeatMode != models.TaskRepeatModeDefault) {
		clearRepeat := &models.BulkTask{
			TaskIDs: []int64{sch.TaskID},
			Fields:  []string{"repeat_after", "repeat_mode"},
			Values:  &models.Task{},
		}
		if err := clearRepeat.Update(s, a); err != nil {
			return err
		}
	}
	if changed {
		if *taskUpdated, err = touchTask(s, sch.TaskID); err != nil {
			return err
		}
		events.DispatchOnCommit(s, &ChangedEvent{TaskID: sch.TaskID})
	}
	// Read back, not taken from sch: the database rounds the times it stores,
	// differently per database, and the caller gets the row as stored.
	saved := before
	if changed {
		if saved, err = Get(s, sch.TaskID); err != nil {
			return err
		}
	}
	// Worked out here, whatever the client sent. A rule accepted just now
	// isn't stalled; one the task already had may be.
	*sch = *saved
	MarkStalled([]*Schedule{sch}, map[int64]time.Time{sch.TaskID: task.DueDate}, time.Now())
	return nil
}

// InsertNew stores the schedules of tasks that were created in this
// transaction and have none: an import's. The rules are the caller's to
// check with ParseRule, and so are permissions. No event is sent: the
// tasks' own creation tells of them when the transaction commits, and the
// schedules are there by then.
func InsertNew(s *xorm.Session, schedules []*Schedule) error {
	// A zone is looked up once: an import has thousands of schedules, in
	// a few zones.
	loaded := Zones{}
	for _, sch := range schedules {
		if _, err := sch.settle(loaded); err != nil {
			return err
		}
		if len(sch.Rule) > MaxRuleLength {
			return &ErrInvalidRule{Reason: "the rule is too long"}
		}
	}
	for _, chunk := range models.CriaChunks(schedules) {
		if _, err := s.Insert(chunk); err != nil {
			return err
		}
	}
	return nil
}

// Delete removes a task's schedule. Permissions are the caller's to check.
func Delete(s *xorm.Session, taskID int64) error {
	removed, err := s.Where("task_id = ?", taskID).Delete(&Schedule{})
	if err != nil || removed == 0 {
		return err
	}
	if _, err = touchTask(s, taskID); err != nil {
		return err
	}
	events.DispatchOnCommit(s, &ChangedEvent{TaskID: taskID})
	return nil
}

// purge removes the schedule of a task that is itself being deleted for
// good, so there is no task left to touch.
func purge(s *xorm.Session, taskID int64) error {
	_, err := s.Where("task_id = ?", taskID).Delete(&Schedule{})
	return err
}

func nextOccurrence(s *xorm.Session, task *models.Task, now time.Time) (bool, *models.CriaOccurrence, error) {
	sch, err := Get(s, task.ID)
	if err != nil || sch.Rule == "" {
		return false, nil, err
	}
	occ, err := Next(sch.Rule, sch.RepeatFrom, sch.HasTime, location(sch.Timezone), task.DueDate, now)
	if err != nil {
		return false, nil, err
	}
	if occ.Next.IsZero() {
		return true, nil, nil
	}
	if occ.Rule != sch.Rule {
		sch.Rule = occ.Rule
		if _, err := s.Where("task_id = ?", task.ID).Cols("rrule").Update(sch); err != nil {
			return false, nil, err
		}
	}
	from := task.DueDate
	if from.IsZero() {
		from = now
	}
	return true, &models.CriaOccurrence{Next: occ.Next, From: from}, nil
}

// Copies the schedules of duplicated tasks: old task id to new task id.
func duplicate(s *xorm.Session, newTaskIDs map[int64]int64) error {
	oldIDs := make([]int64, 0, len(newTaskIDs))
	for oldID := range newTaskIDs {
		oldIDs = append(oldIDs, oldID)
	}
	var schedules []*Schedule
	if err := s.Where(builder.In("task_id", oldIDs)).Find(&schedules); err != nil {
		return err
	}
	if len(schedules) == 0 {
		return nil
	}
	for _, sch := range schedules {
		sch.TaskID = newTaskIDs[sch.TaskID]
	}
	_, err := s.Insert(&schedules)
	return err
}
