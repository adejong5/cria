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

package taskevents_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/cria/google/googletest"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/cria/taskevents"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) { criatest.Main(m) }

// Users from the fixtures: the first owns project 1.
var (
	creator  = &user.User{ID: 1}
	assignee = &user.User{ID: 2}
)

const assigneeEmail = "assignee@example.com"

var ctx = context.Background()

// start loads the fixtures and a stand-in Google, links the creator and
// lets the assignee into project 1.
func start(t *testing.T) *googletest.Fake {
	t.Helper()
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	require.Equal(t, google.OutcomeLinked, f.Link(t, creator.ID))
	s := db.NewSession()
	defer s.Close()
	_, err := s.Insert(&models.ProjectUser{UserID: assignee.ID, ProjectID: 1, Permission: models.PermissionWrite})
	require.NoError(t, err)
	// Linked a while ago: times are stored to the second, and the tests'
	// tasks change after the link.
	_, err = s.Where("user_id = ?", creator.ID).Cols("created").NoAutoTime().Update(&google.Account{Created: time.Now().Add(-time.Minute)})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	return f
}

// linkAssignee links the assignee to a second Google account.
func linkAssignee(t *testing.T, f *googletest.Fake) {
	t.Helper()
	f.Set(func(f *googletest.Fake) { f.Subject, f.Email, f.Code = "1002", assigneeEmail, "code-assignee" })
	require.Equal(t, google.OutcomeLinked, f.Link(t, assignee.ID))
	hearOfLink(t, assignee)
}

// hearOfLink runs the listener for a new link, which the queue runs
// outside tests.
func hearOfLink(t *testing.T, u *user.User) {
	t.Helper()
	event := &google.LinkedEvent{UserID: u.ID}
	events.TestListener(t, event, &taskevents.Listener{On: event.Name()})
}

func in(d time.Duration) time.Time { return time.Now().Add(d).Truncate(time.Second) }

// newTask makes a task of the creator's in project 1, due with a time.
func newTask(t *testing.T, title string, due time.Time) int64 {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	task := &models.Task{Title: title, ProjectID: 1, DueDate: due}
	require.NoError(t, task.Create(s, creator))
	require.NoError(t, schedule.Save(s, creator, &schedule.Schedule{TaskID: task.ID, HasTime: true, Timezone: "Europe/Berlin"}))
	require.NoError(t, s.Commit())
	return task.ID
}

// change saves the task the way a client does: read it, change it, save it
// all.
func change(t *testing.T, taskID int64, how func(task *models.Task)) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	task := &models.Task{ID: taskID}
	require.NoError(t, task.ReadOne(s, creator))
	how(task)
	require.NoError(t, task.Update(s, creator))
	require.NoError(t, s.Commit())
}

func sync(t *testing.T, taskID int64) {
	t.Helper()
	require.NoError(t, taskevents.Sync(ctx, taskID))
}

// own is the stand-in's events for the task, by Cria's property.
func own(f *googletest.Fake, taskID int64) (found []map[string]any) {
	f.Set(func(f *googletest.Fake) {
		for _, event := range f.Own {
			properties, _ := event["extendedProperties"].(map[string]any)
			private, _ := properties["private"].(map[string]any)
			if private[google.TaskProperty] == strconv.FormatInt(taskID, 10) {
				found = append(found, event)
			}
		}
	})
	return found
}

func writes(f *googletest.Fake) (n int) {
	f.Set(func(f *googletest.Fake) { n = len(f.Writes) })
	return n
}

func guests(event map[string]any) (emails []string) {
	list, _ := event["attendees"].([]any)
	for _, guest := range list {
		emails = append(emails, guest.(map[string]any)["email"].(string))
	}
	return emails
}

func startOf(t *testing.T, event map[string]any, key string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, event[key].(map[string]any)["dateTime"].(string))
	require.NoError(t, err)
	return at
}

func status(t *testing.T, taskID int64, reader *user.User) *taskevents.Status {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	task, err := models.GetTaskByIDSimple(s, taskID)
	require.NoError(t, err)
	st, err := taskevents.StatusOf(s, &task, reader.ID)
	require.NoError(t, err)
	return st
}

func TestATimedTaskHasAnEvent(t *testing.T) {
	f := start(t)
	due := in(48 * time.Hour)
	id := newTask(t, "Dentist", due)
	assert.Equal(t, taskevents.StatePending, status(t, id, creator).State, "before the server got to it")
	sync(t, id)

	made := own(f, id)
	require.Len(t, made, 1)
	event := made[0]
	assert.Equal(t, "Dentist", event["summary"])
	assert.True(t, due.Equal(startOf(t, event, "start")))
	assert.True(t, due.Add(taskevents.DefaultLength).Equal(startOf(t, event, "end")), "half an hour without an end date")
	assert.Equal(t, "Europe/Berlin", event["start"].(map[string]any)["timeZone"])
	assert.Equal(t, googletest.PublicURL+"tasks/"+strconv.FormatInt(id, 10), event["description"], "a link back to the task")
	assert.Empty(t, guests(event))

	st := status(t, id, creator)
	assert.Equal(t, taskevents.StateSynced, st.State)
	assert.Equal(t, creator.ID, st.UserID)
	assert.NotEmpty(t, st.Link)
	assert.False(t, st.Synced.IsZero())
	assert.Empty(t, status(t, id, assignee).Link, "the link is the creator's alone")

	t.Run("nothing is written for a task that didn't change", func(t *testing.T) {
		before := writes(f)
		sync(t, id)
		assert.Equal(t, before, writes(f))
	})

	t.Run("a new time, title and description move the event", func(t *testing.T) {
		later := due.Add(3 * time.Hour)
		change(t, id, func(task *models.Task) {
			task.Title, task.Description = "Dentist, again", "<p>Bring the <b>card</b> &lt;a href=x&gt;</p>"
			task.DueDate, task.EndDate = later, later.Add(2*time.Hour)
		})
		sync(t, id)
		made := own(f, id)
		require.Len(t, made, 1, "the same event")
		assert.Equal(t, "Dentist, again", made[0]["summary"])
		assert.True(t, later.Equal(startOf(t, made[0], "start")))
		assert.True(t, later.Add(2*time.Hour).Equal(startOf(t, made[0], "end")), "the task's end date")
		assert.Contains(t, made[0]["description"], "Bring the card &lt;a href=x&gt;\n\n", "text, also to Google, which reads HTML")
	})

	t.Run("assignees with a Google account are invited", func(t *testing.T) {
		linkAssignee(t, f)
		s := db.NewSession()
		require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: assignee.ID}).Create(s, creator))
		require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: creator.ID}).Create(s, creator))
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, id)
		assert.Equal(t, []string{assigneeEmail}, guests(own(f, id)[0]), "not the creator: it is their event")

		// A guest added at Google, and an answer, stay.
		f.Set(func(f *googletest.Fake) {
			for _, event := range f.Own {
				list := event["attendees"].([]any)
				list[0].(map[string]any)["responseStatus"] = "accepted"
				event["attendees"] = append(list, map[string]any{"email": "guest@example.com"})
			}
		})
		change(t, id, func(task *models.Task) { task.Title = "Dentist, moved" })
		sync(t, id)
		event := own(f, id)[0]
		assert.Equal(t, []string{assigneeEmail, "guest@example.com"}, guests(event))
		assert.Equal(t, "accepted", event["attendees"].([]any)[0].(map[string]any)["responseStatus"])

		s = db.NewSession()
		require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: assignee.ID}).Delete(s, creator))
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, id)
		assert.Equal(t, []string{"guest@example.com"}, guests(own(f, id)[0]), "only who Cria invited leaves")

		// Setting all assignees at once, which may only remove some.
		s = db.NewSession()
		require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: assignee.ID}).Create(s, creator))
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, id)
		require.Contains(t, guests(own(f, id)[0]), assigneeEmail)
		events.ClearDispatchedEvents()
		s = db.NewSession()
		require.NoError(t, (&models.BulkAssignees{TaskID: id, Assignees: []*user.User{}}).Create(s, creator))
		require.NoError(t, s.Commit())
		events.DispatchPending(ctx, s)
		s.Close()
		events.AssertDispatched(t, &taskevents.AssigneesSetEvent{})
		events.TestListener(t, &taskevents.AssigneesSetEvent{TaskID: id}, &taskevents.Listener{On: (&taskevents.AssigneesSetEvent{}).Name()})
		assert.Equal(t, []string{"guest@example.com"}, guests(own(f, id)[0]))

		// An assignee who can't read the task is not told of it.
		s = db.NewSession()
		require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: assignee.ID}).Create(s, creator))
		_, err := s.Where("user_id = ? AND project_id = ?", assignee.ID, 1).Delete(&models.ProjectUser{})
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, id)
		assert.Equal(t, []string{"guest@example.com"}, guests(own(f, id)[0]))
	})

	t.Run("a done task's event is marked, and unmarked when it is open again", func(t *testing.T) {
		change(t, id, func(task *models.Task) { task.Done = true })
		sync(t, id)
		assert.Equal(t, taskevents.DoneMark+"Dentist, moved", own(f, id)[0]["summary"])
		f.Set(func(f *googletest.Fake) {
			assert.Contains(t, f.Writes[len(f.Writes)-1], " none", "the guests are not mailed about the mark alone")
		})
		change(t, id, func(task *models.Task) { task.Done = false })
		sync(t, id)
		made := own(f, id)
		require.Len(t, made, 1)
		assert.Equal(t, "Dentist, moved", made[0]["summary"])
	})

	t.Run("without a time there is no event", func(t *testing.T) {
		s := db.NewSession()
		require.NoError(t, schedule.Save(s, creator, &schedule.Schedule{TaskID: id, HasTime: false}))
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, id)
		assert.Empty(t, own(f, id))
		assert.Equal(t, taskevents.StateNone, status(t, id, creator).State)
		rows, err := taskevents.EventsOf(id)
		require.NoError(t, err)
		assert.Empty(t, rows)
		f.Set(func(f *googletest.Fake) { assert.Contains(t, f.Writes[len(f.Writes)-1], "DELETE ") })
	})

	t.Run("a deleted task's event goes, and comes back with the task", func(t *testing.T) {
		id := newTask(t, "Call", in(72*time.Hour))
		sync(t, id)
		require.Len(t, own(f, id), 1)
		s := db.NewSession()
		require.NoError(t, (&models.Task{ID: id}).Delete(s, creator))
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, id)
		assert.Empty(t, own(f, id))
	})
}

func TestACreatorWhoCanNoLongerReadTheTask(t *testing.T) {
	f := start(t)
	id := newTask(t, "Dentist", in(48*time.Hour))
	sync(t, id)
	require.Len(t, own(f, id), 1)

	// Project 2 (fixtures) is another user's, and not shared with the
	// creator.
	s := db.NewSession()
	_, err := s.ID(id).Cols("project_id", "title").Update(&models.Task{ProjectID: 2, Title: "Not for the creator"})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()
	sync(t, id)
	assert.Empty(t, own(f, id), "the event goes, and the new title was never written")
	f.Set(func(f *googletest.Fake) { assert.Contains(t, f.Writes[len(f.Writes)-1], "DELETE ") })
	assert.Equal(t, taskevents.StateNone, status(t, id, creator).State)

	t.Run("nor does a new link bring it back", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Code = "code-again" })
		require.Equal(t, google.OutcomeLinked, f.Link(t, creator.ID))
		hearOfLink(t, creator)
		taskevents.Work()
		assert.Empty(t, own(f, id))
		rows, err := taskevents.EventsOf(id)
		require.NoError(t, err)
		assert.Empty(t, rows)
	})
}

func TestARepeatingTaskHasAnEventForEachOccurrence(t *testing.T) {
	f := start(t)
	due := in(24 * time.Hour)
	id := newTask(t, "Water the plants", due)
	s := db.NewSession()
	require.NoError(t, schedule.Save(s, creator, &schedule.Schedule{TaskID: id, HasTime: true, Rule: "FREQ=DAILY", Timezone: "UTC"}))
	require.NoError(t, s.Commit())
	s.Close()
	sync(t, id)
	require.Len(t, own(f, id), 1)

	change(t, id, func(task *models.Task) { task.Done = true })
	sync(t, id)
	made := own(f, id)
	require.Len(t, made, 2, "the finished occurrence's event stays, and the next has its own")
	titles := map[string]time.Time{}
	for _, event := range made {
		titles[event["summary"].(string)] = startOf(t, event, "start")
	}
	assert.True(t, due.Equal(titles[taskevents.DoneMark+"Water the plants"]), "what was done, where it was")
	assert.True(t, due.Add(24*time.Hour).Equal(titles["Water the plants"]), "the next occurrence")
	rows, err := taskevents.EventsOf(id)
	require.NoError(t, err)
	assert.Len(t, rows, 1, "Cria keeps only the event that follows the task")
}

func TestAGoogleOutageLeavesTheTaskAndTriesAgain(t *testing.T) {
	f := start(t)
	f.Set(func(f *googletest.Fake) { f.WriteStatus = http.StatusInternalServerError })
	id := newTask(t, "Dentist", in(48*time.Hour))
	require.NoError(t, taskevents.Sync(ctx, id), "not an error: the task is saved, the event waits")
	assert.Empty(t, own(f, id))
	assert.Equal(t, taskevents.StateFailed, status(t, id, creator).State)
	assert.Equal(t, taskevents.StatePending, status(t, id, assignee).State, "how Google takes the creator's writes is theirs to know")
	rows, err := taskevents.EventsOf(id)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.True(t, rows[0].Pending)
	assert.Equal(t, 1, rows[0].Tries)
	assert.Equal(t, taskevents.FailureUnreachable, rows[0].LastError)
	assert.True(t, rows[0].NextTry.After(time.Now()))

	t.Run("not before its time", func(t *testing.T) {
		before := writes(f)
		taskevents.Work()
		assert.Equal(t, before, writes(f))
	})

	t.Run("then again, until it works", func(t *testing.T) {
		require.NoError(t, taskevents.MakeDue())
		taskevents.Work()
		rows, err := taskevents.EventsOf(id)
		require.NoError(t, err)
		assert.Equal(t, 2, rows[0].Tries)

		f.Set(func(f *googletest.Fake) { f.WriteStatus = 0 })
		require.NoError(t, taskevents.MakeDue())
		taskevents.Work()
		require.Len(t, own(f, id), 1)
		assert.Equal(t, taskevents.StateSynced, status(t, id, creator).State)
		rows, err = taskevents.EventsOf(id)
		require.NoError(t, err)
		assert.False(t, rows[0].Pending)
		assert.Zero(t, rows[0].Tries)
	})

	t.Run("an event made by a try whose answer was lost is not made twice", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.WriteStatus = http.StatusBadGateway })
		id := newTask(t, "Call", in(72*time.Hour))
		sync(t, id)
		rows, err := taskevents.EventsOf(id)
		require.NoError(t, err)
		f.Set(func(f *googletest.Fake) {
			f.WriteStatus = 0
			f.Own[rows[0].EventID] = map[string]any{"summary": "made, but the answer never came"}
		})
		sync(t, id)
		made := own(f, id)
		require.Len(t, made, 1)
		assert.Equal(t, "Call", made[0]["summary"])
		f.Set(func(f *googletest.Fake) { assert.Len(t, f.Own, 2, "this one and the first task's") })
	})

	t.Run("nor left behind when the task goes before the answer is known", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.WriteStatus = http.StatusBadGateway })
		id := newTask(t, "Lunch", in(96*time.Hour))
		sync(t, id)
		rows, err := taskevents.EventsOf(id)
		require.NoError(t, err)
		eventID := rows[0].EventID
		f.Set(func(f *googletest.Fake) {
			f.WriteStatus = 0
			f.Own[eventID] = map[string]any{"summary": "made, but the answer never came"}
		})
		s := db.NewSession()
		require.NoError(t, (&models.Task{ID: id}).Delete(s, creator))
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, id)
		f.Set(func(f *googletest.Fake) { assert.NotContains(t, f.Own, eventID) })
	})

	t.Run("an event deleted at Google is made again at the next change", func(t *testing.T) {
		rows, err := taskevents.EventsOf(id)
		require.NoError(t, err)
		f.Set(func(f *googletest.Fake) {
			delete(f.Own, rows[0].EventID)
			f.Gone[rows[0].EventID] = true
		})
		change(t, id, func(task *models.Task) { task.Title = "Dentist!" })
		sync(t, id)
		made := own(f, id)
		require.Len(t, made, 1)
		assert.Equal(t, "Dentist!", made[0]["summary"])

		before := writes(f)
		sync(t, id)
		assert.Equal(t, before, writes(f), "and then left alone")
	})
}

func TestEventsFollowTheLink(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	soon := newTask(t, "Dentist", in(48*time.Hour))
	past := newTask(t, "Long ago", in(-48*time.Hour))
	sync(t, soon)
	assert.Zero(t, writes(f))
	assert.Equal(t, taskevents.StateUnlinked, status(t, soon, creator).State, "the task says why it has no event")
	assert.Equal(t, taskevents.StateNone, status(t, soon, assignee).State, "to its creator alone")
	rows, err := taskevents.EventsOf(soon)
	require.NoError(t, err)
	assert.Empty(t, rows)

	t.Run("linking makes the events of the tasks to come", func(t *testing.T) {
		require.Equal(t, google.OutcomeLinked, f.Link(t, creator.ID))
		hearOfLink(t, creator)
		taskevents.Work() // the cron
		require.Len(t, own(f, soon), 1)
		assert.Empty(t, own(f, past), "not what is over")
		assert.Equal(t, taskevents.StateNone, status(t, past, creator).State, "and nothing is on its way for it")
	})

	t.Run("after unlinking nothing is written, and the event stays", func(t *testing.T) {
		require.NoError(t, google.Unlink(ctx, creator.ID))
		before := writes(f)
		change(t, soon, func(task *models.Task) { task.Title = "Dentist, moved" })
		sync(t, soon)
		assert.Equal(t, before, writes(f))
		assert.Equal(t, taskevents.StateUnlinked, status(t, soon, creator).State)
		rows, err := taskevents.EventsOf(soon)
		require.NoError(t, err)
		require.Len(t, rows, 1, "kept, for linking again")
		assert.Equal(t, "Dentist", own(f, soon)[0]["summary"])
	})

	t.Run("linking again catches the event up", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Code = "code-again" })
		require.Equal(t, google.OutcomeLinked, f.Link(t, creator.ID))
		hearOfLink(t, creator)
		taskevents.Work()
		require.Len(t, own(f, soon), 1)
		assert.Equal(t, "Dentist, moved", own(f, soon)[0]["summary"])
	})

	t.Run("an assignee who links is invited to the events there are", func(t *testing.T) {
		s := db.NewSession()
		_, err := s.Insert(&models.ProjectUser{UserID: assignee.ID, ProjectID: 1, Permission: models.PermissionWrite})
		require.NoError(t, err)
		require.NoError(t, (&models.TaskAssginee{TaskID: soon, UserID: assignee.ID}).Create(s, creator))
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, soon)
		assert.Empty(t, guests(own(f, soon)[0]))
		linkAssignee(t, f)
		taskevents.Work()
		assert.Equal(t, []string{assigneeEmail}, guests(own(f, soon)[0]))
	})

	t.Run("and no longer once they unlink", func(t *testing.T) {
		require.NoError(t, google.Unlink(ctx, assignee.ID))
		taskevents.Work()
		assert.Empty(t, guests(own(f, soon)[0]))
		rows, err := taskevents.EventsOf(soon)
		require.NoError(t, err)
		assert.Empty(t, rows[0].Invited, "their address is not kept")
	})

	t.Run("a deleted user's events are forgotten", func(t *testing.T) {
		s := db.NewSession()
		defer s.Close()
		require.NoError(t, models.DeleteUser(s, &user.User{ID: creator.ID}))
		require.NoError(t, s.Commit())
		rows, err := taskevents.EventsOf(soon)
		require.NoError(t, err)
		assert.Empty(t, rows)
	})
}

func TestListener(t *testing.T) {
	f := start(t)
	id := newTask(t, "Dentist", in(48*time.Hour))
	for _, event := range []events.Event{
		&models.TaskUpdatedEvent{Task: &models.Task{ID: id}},
		&schedule.ChangedEvent{TaskID: id},
	} {
		events.TestListener(t, event, &taskevents.Listener{On: event.Name()})
	}
	assert.Len(t, own(f, id), 1)
	assert.Equal(t, 1, writes(f))

	// With Google down the listener still succeeds: the queue would
	// otherwise run it again, and Work does that.
	f.Set(func(f *googletest.Fake) { f.Down = true })
	change(t, id, func(task *models.Task) { task.Title = "Dentist, moved" })
	events.TestListener(t, &models.TaskUpdatedEvent{Task: &models.Task{ID: id}}, &taskevents.Listener{On: "task.updated"})
	assert.Equal(t, taskevents.StateFailed, status(t, id, creator).State)
}

func TestARowChangedMeanwhileIsNotOverwritten(t *testing.T) {
	f := start(t)
	id := newTask(t, "Dentist", in(48*time.Hour))
	sync(t, id)
	rows, err := taskevents.EventsOf(id)
	require.NoError(t, err)
	read := rows[0]

	// A new link marks the row while a Sync holds an older reading of it.
	hearOfLink(t, creator)
	read.Sum = "from the older reading"
	require.ErrorIs(t, taskevents.Store(read), taskevents.ErrChanged)
	require.ErrorIs(t, taskevents.Store(read), taskevents.ErrChanged, "nor at a second try with the same reading")
	rows, err = taskevents.EventsOf(id)
	require.NoError(t, err)
	assert.Empty(t, rows[0].Sum, "what the link set stays")
	assert.True(t, rows[0].Pending, "and the row is looked at again")

	taskevents.Work()
	assert.Len(t, own(f, id), 1)
	assert.Equal(t, taskevents.StateSynced, status(t, id, creator).State)
}

func TestInvitedAddressesAreNotStored(t *testing.T) {
	f := start(t)
	linkAssignee(t, f)
	id := newTask(t, "Dentist", in(48*time.Hour))
	s := db.NewSession()
	require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: assignee.ID}).Create(s, creator))
	require.NoError(t, s.Commit())
	s.Close()
	sync(t, id)
	require.Equal(t, []string{assigneeEmail}, guests(own(f, id)[0]))
	rows, err := taskevents.EventsOf(id)
	require.NoError(t, err)
	assert.NotEmpty(t, rows[0].Invited)
	assert.NotContains(t, rows[0].Invited, "@", "a mark of the address, not the address")

	t.Run("a guest who unlinked while the creator's link didn't work goes once it does", func(t *testing.T) {
		// Google drops the links; the creator's is found out at the next
		// write.
		f.EndRefreshTokens()
		f.EndAccessTokens()
		change(t, id, func(task *models.Task) { task.Title = "Dentist, moved" })
		sync(t, id)
		require.Equal(t, taskevents.StateUnlinked, status(t, id, creator).State)
		require.NoError(t, google.Unlink(ctx, assignee.ID))
		taskevents.Work()
		require.Equal(t, []string{assigneeEmail}, guests(own(f, id)[0]), "nothing can be written yet")

		f.Set(func(f *googletest.Fake) { f.Subject, f.Email, f.Code = "1001", "someone@example.com", "code-again" })
		require.Equal(t, google.OutcomeLinked, f.Link(t, creator.ID))
		hearOfLink(t, creator)
		taskevents.Work()
		event := own(f, id)[0]
		assert.Empty(t, guests(event), "no longer told of the task")
		assert.Equal(t, "Dentist, moved", event["summary"])
	})

	t.Run("an event to delete waits for a link that works", func(t *testing.T) {
		f.EndRefreshTokens()
		f.EndAccessTokens()
		change(t, id, func(task *models.Task) { task.Title = "Dentist, moved again" })
		sync(t, id) // finds the link out
		s := db.NewSession()
		require.NoError(t, (&models.Task{ID: id}).Delete(s, creator))
		require.NoError(t, s.Commit())
		s.Close()
		sync(t, id)
		rows, err := taskevents.EventsOf(id)
		require.NoError(t, err)
		require.Len(t, rows, 1, "kept, to delete the event with")
		require.Len(t, own(f, id), 1)

		f.Set(func(f *googletest.Fake) { f.Code = "code-once-more" })
		require.Equal(t, google.OutcomeLinked, f.Link(t, creator.ID))
		hearOfLink(t, creator)
		taskevents.Work()
		assert.Empty(t, own(f, id))
		rows, err = taskevents.EventsOf(id)
		require.NoError(t, err)
		assert.Empty(t, rows)
	})
}

// The guests are written as a whole: a guest added at Google between the
// reading of the guests and the write must not be written over.
func TestAGuestAddedAtGoogleWhileTheGuestsAreWritten(t *testing.T) {
	f := start(t)
	linkAssignee(t, f)
	id := newTask(t, "Dentist", in(48*time.Hour))
	sync(t, id)
	require.Empty(t, guests(own(f, id)[0]))

	// Right after each of the next reads, so many times, someone adds a
	// guest at Google.
	added := 0
	addGuests := func(times int) {
		f.Set(func(f *googletest.Fake) {
			added = 0
			f.OnGuestRead = func(f *googletest.Fake, eventID string) {
				if added >= times {
					return
				}
				added++
				event := f.Own[eventID]
				list, _ := event["attendees"].([]any)
				event["attendees"] = append(list, map[string]any{"email": "late" + strconv.Itoa(len(list)) + "@example.com"})
				event["etag"] = `"at-google-` + strconv.Itoa(added) + `"`
			}
		})
	}
	refused := func() (n int) {
		f.Set(func(f *googletest.Fake) { n = f.Refused })
		return n
	}

	addGuests(1)
	s := db.NewSession()
	require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: assignee.ID}).Create(s, creator))
	require.NoError(t, s.Commit())
	s.Close()
	sync(t, id)
	assert.Equal(t, 1, refused(), "the write made from the first reading")
	assert.ElementsMatch(t, []string{"late0@example.com", assigneeEmail}, guests(own(f, id)[0]))

	t.Run("an event that keeps changing is tried again later", func(t *testing.T) {
		addGuests(1000)
		s := db.NewSession()
		require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: assignee.ID}).Delete(s, creator))
		require.NoError(t, s.Commit())
		s.Close()
		before := refused()
		sync(t, id)
		assert.Greater(t, refused(), before)
		rows, err := taskevents.EventsOf(id)
		require.NoError(t, err)
		assert.True(t, rows[0].Pending, "noted, for another try")
		assert.Contains(t, guests(own(f, id)[0]), assigneeEmail, "nothing was written")

		f.Set(func(f *googletest.Fake) { f.OnGuestRead = nil })
		sync(t, id)
		event := own(f, id)[0]
		assert.NotContains(t, guests(event), assigneeEmail)
		assert.Contains(t, guests(event), "late0@example.com", "who was added at Google stays")
	})
}

// A deleted user's assignments are gone before their link is: the events
// that invited them are found by the mark of their address alone.
func TestADeletedAssigneeIsNoLongerAGuest(t *testing.T) {
	f := start(t)
	linkAssignee(t, f)
	id := newTask(t, "Dentist", in(48*time.Hour))
	s := db.NewSession()
	require.NoError(t, (&models.TaskAssginee{TaskID: id, UserID: assignee.ID}).Create(s, creator))
	require.NoError(t, s.Commit())
	s.Close()
	sync(t, id)
	require.Equal(t, []string{assigneeEmail}, guests(own(f, id)[0]))

	s = db.NewSession()
	require.NoError(t, models.DeleteUser(s, &user.User{ID: assignee.ID}))
	require.NoError(t, s.Commit())
	s.Close()
	taskevents.Work()
	assert.Empty(t, guests(own(f, id)[0]))
	rows, err := taskevents.EventsOf(id)
	require.NoError(t, err)
	assert.Empty(t, rows[0].Invited, "their address is not kept")
}
