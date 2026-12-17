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

package push

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/i18n"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/ThreeDotsLabs/watermill/message"
	"xorm.io/builder"
)

// TypeOverdue is the type of the overdue reminder: one task, or the day's
// summary. Upstream has the name for its mails, and stores no notification
// for it, so the notification listener never sees one.
const TypeOverdue = "task.undone.overdue"

const (
	// overdueInEvent is how many of a user's overdue tasks an event names:
	// more than a push shows.
	overdueInEvent = 50
	// overdueShown is how many task titles the summary lists.
	overdueShown = 5
	// overdueUsersAtOnce is how many users one query asks about.
	overdueUsersAtOnce = 500
)

// OverdueEvent says a user is due their overdue reminder. The job
// dispatches it, and the listener pushes, so no push service is waited on
// in the job.
type OverdueEvent struct {
	UserID int64 `json:"user_id"`
	// The tasks overdue longest, at most overdueInEvent.
	TaskIDs []int64 `json:"task_ids"`
	// How many tasks are overdue in all.
	Total int `json:"total"`
}

// Name defines the name for OverdueEvent
func (*OverdueEvent) Name() string { return "cria.push.overdue" }

func init() {
	events.RegisterListener((&OverdueEvent{}).Name(), &OverdueListener{})
	// Every minute, as upstream's job that mails them: each user has a
	// time of day of their own.
	models.AddCriaCron("* * * * *", func() {
		if err := Overdue(context.Background(), time.Now()); err != nil {
			log.Errorf("[Cria push] Overdue reminders: %s", err)
		}
	})
}

var overdueRunning sync.Mutex

// Overdue dispatches an OverdueEvent for each user who is due their overdue
// reminder in the minute of now and has a subscription. Who is due, and
// which tasks, is upstream's to say (models.CriaOverdueTasks): the same
// people its job mails, at the same time, whether or not a mailer is set
// up. It reports how many events it dispatched.
func Overdue(ctx context.Context, now time.Time) error {
	_, err := overdue(ctx, now)
	return err
}

func overdue(ctx context.Context, now time.Time) (dispatched int, err error) {
	if !Enabled() {
		return 0, nil
	}
	// One run at a time: a slow one is not joined by the next minute's.
	if !overdueRunning.TryLock() {
		return 0, nil
	}
	defer overdueRunning.Unlock()

	s := db.NewReadSession()
	defer s.Close()
	// The cheap question first: without a subscription there is no one to
	// push to, and the tasks needn't be read.
	subscribed, err := s.Exist(&Subscription{})
	if err != nil || !subscribed {
		return 0, err
	}
	due, err := models.CriaOverdueTasks(s, now)
	if err != nil {
		return 0, fmt.Errorf("read the overdue tasks: %w", err)
	}
	for len(due) > 0 {
		part := due[:min(len(due), overdueUsersAtOnce)]
		due = due[len(part):]
		userIDs := make([]int64, 0, len(part))
		for _, one := range part {
			userIDs = append(userIDs, one.UserID)
		}
		var with []int64
		err := s.Table(&Subscription{}).Where(builder.In("user_id", userIDs)).Distinct("user_id").Find(&with)
		if err != nil {
			return dispatched, fmt.Errorf("read who has a subscription: %w", err)
		}
		has := make(map[int64]bool, len(with))
		for _, userID := range with {
			has[userID] = true
		}
		for _, one := range part {
			if !has[one.UserID] {
				continue
			}
			event := &OverdueEvent{UserID: one.UserID, Total: len(one.TaskIDs)}
			event.TaskIDs = one.TaskIDs[:min(len(one.TaskIDs), overdueInEvent)]
			if err := events.DispatchWithContext(ctx, event); err != nil {
				return dispatched, fmt.Errorf("dispatch for user %d: %w", one.UserID, err)
			}
			dispatched++
		}
	}
	return dispatched, nil
}

// OverdueListener pushes a user's overdue reminder to their subscriptions.
type OverdueListener struct{}

// Name defines the name for the listener
func (*OverdueListener) Name() string { return "cria.push.overdue" }

// Handle is executed when a user is due their overdue reminder. As for a
// notification, a push that failed is no error: the queue would push again
// to the subscriptions that worked.
func (*OverdueListener) Handle(msg *message.Message) error {
	if !Enabled() {
		return nil
	}
	var event OverdueEvent
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return err
	}
	subs, m, err := prepareOverdue(&event)
	if err != nil {
		log.Errorf("[Cria push] Overdue reminder for user %d: %s", event.UserID, err)
		return nil
	}
	if len(subs) == 0 {
		return nil
	}
	outcomes, err := deliver(subs, m)
	if err != nil {
		log.Errorf("[Cria push] Overdue reminder for user %d: %s", event.UserID, err)
		return nil
	}
	if _, err := record(outcomes); err != nil {
		log.Errorf("[Cria push] Overdue reminder for user %d: store the outcome: %s", event.UserID, err)
	}
	return nil
}

// prepareOverdue reads what to push for an overdue reminder and where to:
// nothing when the user doesn't get it. Everything is read again here, as
// it is now: the event only says whom to look at. Its database session ends
// before anything is sent.
func prepareOverdue(event *OverdueEvent) ([]*Subscription, *Message, error) {
	s := db.NewReadSession()
	defer s.Close()

	subs, err := List(s, event.UserID)
	if err != nil {
		return nil, nil, fmt.Errorf("read the subscriptions: %w", err)
	}
	if len(subs) == 0 || len(event.TaskIDs) == 0 {
		return nil, nil, nil
	}
	wanted, err := wants(s, event.UserID, TypeOverdue)
	if err != nil {
		return nil, nil, fmt.Errorf("read the settings: %w", err)
	}
	if !wanted {
		return nil, nil, nil
	}
	u, err := user.GetUserByID(s, event.UserID)
	if user.IsErrUserDoesNotExist(err) || user.IsErrAccountDisabled(err) || user.IsErrAccountLocked(err) {
		return nil, nil, nil // no push, and nothing to fix
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read the user: %w", err)
	}
	// Their own setting for overdue reminders decides for the push as for
	// the mail.
	if !u.OverdueTasksRemindersEnabled {
		return nil, nil, nil
	}

	// Open tasks only (a task in the trash isn't found), in projects the
	// user can still read.
	var tasks []*models.Task
	if err := s.In("id", event.TaskIDs).Where("done = ?", false).Find(&tasks); err != nil {
		return nil, nil, fmt.Errorf("read the tasks: %w", err)
	}
	projectIDs := make([]int64, 0, len(tasks))
	asked := make(map[int64]bool, len(tasks))
	for _, task := range tasks {
		if !asked[task.ProjectID] {
			asked[task.ProjectID] = true
			projectIDs = append(projectIDs, task.ProjectID)
		}
	}
	readable, err := models.CriaReadableProjects(s, u, projectIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("check access to the tasks: %w", err)
	}
	kept := tasks[:0]
	for _, task := range tasks {
		if readable[task.ProjectID] {
			kept = append(kept, task)
		}
	}
	if len(kept) == 0 {
		return nil, nil, nil
	}
	sort.Slice(kept, func(i, j int) bool {
		if !kept[i].DueDate.Equal(kept[j].DueDate) {
			return kept[i].DueDate.Before(kept[j].DueDate)
		}
		return kept[i].ID < kept[j].ID
	})
	// The tasks the event didn't name are counted as they were.
	total := event.Total - len(event.TaskIDs) + len(kept)
	if total > 1 {
		return subs, overdueSummary(kept, total, u.Lang()), nil
	}
	project, err := models.GetProjectSimpleByID(s, kept[0].ProjectID)
	if err != nil {
		return nil, nil, fmt.Errorf("read the task's project: %w", err)
	}
	return subs, overdueTask(kept[0], project, u.Lang()), nil
}

// overdueTask is the push for one overdue task, titled as its mail.
func overdueTask(task *models.Task, project *models.Project, lang string) *Message {
	m := &Message{
		Type:    TypeOverdue,
		Title:   shorten(i18n.T(lang, "notifications.task.overdue.subject", task.Title, project.Title)),
		URL:     config.ServicePublicURL.GetString(),
		TaskID:  task.ID,
		Actions: []string{"done", "snooze"},
	}
	if m.URL != "" {
		m.URL += "tasks/" + strconv.FormatInt(task.ID, 10)
	}
	return m
}

// overdueSummary is the push for several overdue tasks, titled as their
// mail: the titles of the ones overdue longest, and how many more there are.
func overdueSummary(tasks []*models.Task, total int, lang string) *Message {
	shown := tasks[:min(len(tasks), overdueShown)]
	titles := make([]string, 0, len(shown))
	for _, task := range shown {
		titles = append(titles, task.Title)
	}
	body := strings.Join(titles, ", ")
	if more := total - len(shown); more > 0 {
		body += " +" + strconv.Itoa(more)
	}
	return &Message{
		Type:  TypeOverdue,
		Title: shorten(i18n.T(lang, "notifications.task.overdue.multiple_subject")),
		Body:  shorten(body),
		URL:   config.ServicePublicURL.GetString(),
	}
}
