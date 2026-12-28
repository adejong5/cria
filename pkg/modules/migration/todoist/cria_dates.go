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
	"html"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/imported"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"
)

// What Cria's import does about when a task is due, and about its comments.
// Upstream brings a due date as a moment and no more, reads a time without a
// zone as UTC, keeps only a repeat of so many days, and leaves out a
// reminder that is so long before the task. Here:
//
//   - a time without a zone is read in the zone of the Todoist account, as
//     Todoist means it;
//   - a task says whether it is due at a time or on a day (Cria's schedule);
//   - a repeat becomes a rule of Cria's, and is noted on the task when its
//     words can't be read;
//   - a reminder so long before the task stays one, and moves with the task;
//   - a comment becomes a comment, not more description.

// criaCounts is what the import read of dates, for the log.
type criaCounts struct {
	timed, rules, unread, reminders, lost int
}

// criaZone is the zone the account's times without a zone are in: the one
// Todoist has for the account, or else the importing person's own here.
func (s *sync) criaZone(u *user.User) *time.Location {
	if s.User != nil && s.User.TzInfo != nil && s.User.TzInfo.Timezone != "" {
		if zone, err := time.LoadLocation(s.User.TzInfo.Timezone); err == nil {
			return zone
		}
	}
	if u != nil && u.Timezone != "" {
		if zone, err := time.LoadLocation(u.Timezone); err == nil {
			return zone
		}
	}
	return config.GetTimeZone()
}

// zoneNamed is the zone of that name, or nil. Looked up once for each
// name: an account has thousands of due dates, in a few zones.
func (c *criaImport) zoneNamed(name string) *time.Location {
	zone, known := c.zones[name]
	if !known {
		// Nil for a name that is no zone's.
		zone, _ = time.LoadLocation(name)
		if c.zones == nil {
			c.zones = map[string]*time.Location{}
		}
		c.zones[name] = zone
	}
	return zone
}

// criaTimeLayout reads a time with or without parts of a second.
const criaTimeLayout = "2006-01-02T15:04:05"

// moment reads a due date. Todoist has three kinds: a day ("2026-01-17"),
// which is due all day and is kept as the start of that day in the
// account's zone; a time without a zone ("2026-01-17T16:40:00"), which is
// that time on the account's clock; and a moment in UTC
// ("2026-01-17T21:40:00Z") with the zone it was meant in beside it.
func (c *criaImport) moment(due *dueDate) (at time.Time, timed bool, zone *time.Location, err error) {
	zone = c.zone
	switch {
	case len(due.Date) == len("2006-01-02"):
		at, err = time.ParseInLocation("2006-01-02", due.Date, zone)
	case strings.HasSuffix(due.Date, "Z"):
		timed = true
		at, err = time.Parse(criaTimeLayout+"Z", due.Date)
		if name, named := due.Timezone.(string); named && name != "" {
			if meant := c.zoneNamed(name); meant != nil {
				zone = meant
			}
		}
	default:
		timed = true
		at, err = time.ParseInLocation(criaTimeLayout, due.Date, zone)
	}
	return at.In(config.GetTimeZone()), timed, zone, err
}

// reminderOf reads a reminder of a task that is due as due says. Without
// ok it is one Cria has nothing for: at a place, or so long before a task
// that is due on a day and at no time.
func (c *criaImport) reminderOf(r *reminder, due *dueDate) (read imported.Reminder, ok bool, err error) {
	if r.Type == "relative" && due != nil && r.MinuteOffset >= 0 {
		at, timed, _, err := c.moment(due)
		if err != nil {
			return read, false, fmt.Errorf("the due date of the task of reminder %s: %w", r.ID, err)
		}
		if timed {
			before := time.Duration(r.MinuteOffset) * time.Minute
			return imported.Reminder{At: at.Add(-before), Relative: true, Before: int64(before / time.Second)}, true, nil
		}
	}
	if r.Due == nil {
		return read, false, nil
	}
	at, _, _, err := c.moment(r.Due)
	if err != nil {
		return read, false, fmt.Errorf("the moment of reminder %s: %w", r.ID, err)
	}
	return imported.Reminder{At: at}, true, nil
}

// takeReminders takes the reminders out of what upstream converts: they
// are read here, with the task they belong to (dates). A reminder that
// can't be read fails the import, as in upstream's conversion.
func (c *criaImport) takeReminders(s *sync) error {
	dues := map[string]*dueDate{}
	for _, i := range s.Items {
		if i != nil {
			dues[i.ID] = i.Due
		}
	}
	c.reminders = map[string][]imported.Reminder{}
	for _, r := range s.Reminders {
		if r == nil {
			continue
		}
		read, ok, err := c.reminderOf(r, dues[r.ItemID])
		if err != nil {
			return err
		}
		if !ok {
			c.counts.lost++
			continue
		}
		c.reminders[r.ItemID] = append(c.reminders[r.ItemID], read)
	}
	s.Reminders = nil
	return nil
}

// dates gives a converted task its due date as Cria has it, its repeat and
// its reminders.
func (c *criaImport) dates(i *item, into *models.TaskWithComments) {
	for _, r := range c.reminders[i.ID] {
		// The task has no id yet.
		into.Reminders = append(into.Reminders, r.Of(0))
		c.counts.reminders++
	}
	if i.Due == nil {
		return
	}
	at, timed, zone, err := c.moment(i.Due)
	if err != nil {
		// Upstream read it; its date stays.
		return
	}
	into.DueDate = at
	sch := &schedule.Schedule{HasTime: timed, Timezone: zone.String()}
	if timed {
		c.counts.timed++
	}
	if i.Due.IsRecurring {
		repeat, ok := criaReadRepeat(i.Due.String, i.Due.Lang, at.In(zone))
		if ok {
			sch.Rule, err = schedule.ParseRule(repeat.Rule, zone, at)
			ok = err == nil
		}
		// Upstream's interval goes either way: a rule repeats the task in
		// its place, and where there is no rule the interval is of words
		// upstream read in part ("every day at 9 until 1 May" as "every
		// day").
		into.RepeatAfter = 0
		if ok {
			c.counts.rules++
			if repeat.FromCompletion {
				sch.RepeatFrom = schedule.RepeatFromCompletion
			}
		} else {
			c.counts.unread++
			sch.Rule = ""
			into.Description += criaParagraph(fmt.Sprintf("Repeated in Todoist: \"%s\". Cria has no rule for that, so the task doesn't repeat here.", i.Due.String))
		}
	}
	c.plan.Dated = append(c.plan.Dated, &imported.Dated{Task: &into.Task, Schedule: sch})
}

// criaParagraph is a line of text as a paragraph of a description or a
// comment, which are HTML.
func criaParagraph(text string) string {
	return "<p>" + strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") + "</p>"
}

// subtasks puts the subtasks back among the tasks upstream looks up notes
// in. Upstream takes them out when it hangs them under their parents, and
// so loses their notes and the files on those.
func (c *criaImport) subtasks(tasks map[string]*models.TaskWithComments) {
	if c == nil {
		return
	}
	for id, task := range c.all {
		if _, has := tasks[id]; !has {
			tasks[id] = task
		}
	}
}

// note makes a comment of a note. Upstream has added the note to the
// task's description by now: before is the description without it.
func (c *criaImport) note(n *note, into *models.TaskWithComments, before string) {
	if c == nil {
		return
	}
	into.Description = before

	var text strings.Builder
	for _, paragraph := range strings.Split(strings.ReplaceAll(n.Content, "\r\n", "\n"), "\n\n") {
		if paragraph = strings.Trim(paragraph, "\n"); strings.TrimSpace(paragraph) != "" {
			text.WriteString(criaParagraph(paragraph))
		}
	}
	// A note that is only a file: the file is on the task.
	if text.Len() == 0 {
		return
	}
	// A comment here is its author's, and the author is who imports.
	// Someone else's says so.
	from := ""
	if n.PostedUID != "" && c.plan.Me != "" && n.PostedUID != c.plan.Me {
		from = criaParagraph("Written by someone else in Todoist:")
		if name := c.names[n.PostedUID]; name != "" {
			from = criaParagraph("Written by " + name + " in Todoist:")
		}
	}
	posted := n.Posted
	if posted.IsZero() {
		posted = time.Now()
	}
	posted = posted.In(config.GetTimeZone())
	c.plan.Comments = append(c.plan.Comments, &imported.Comment{
		Task:    &into.Task,
		Comment: &models.TaskComment{Comment: from + text.String(), Created: posted, Updated: posted},
	})
}
