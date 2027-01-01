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

package duration_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/background"
	"code.vikunja.io/api/pkg/cria/duration"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

// model is the stand-in model of a test, with what it was asked.
type model struct {
	*aitest.Fake
	asked []duration.Task
}

// start gives the test upstream's fixtures, an empty queue and a stand-in
// model nobody has asked, which says every task takes so many minutes.
func start(t *testing.T, minutes int) *model {
	t.Helper()
	db.LoadAndAssertFixtures(t)
	m := &model{Fake: aitest.Start(t)}
	aitest.Quiet(t)
	duration.FillAgain()
	on(t)
	said, err := json.Marshal(map[string]any{"kind": "do", "minutes": minutes})
	require.NoError(t, err)
	m.Set(func(f *aitest.Fake) {
		f.Answer = func(asked aitest.Asked) ai.Message {
			var task duration.Task
			if assert.Len(t, asked.Messages, 2) {
				assert.NoError(t, json.Unmarshal([]byte(asked.Messages[1].Content), &task))
			}
			m.asked = append(m.asked, task)
			return aitest.Text(string(said))
		}
	})
	return m
}

// on has the server be set to estimate tasks, for the test.
func on(t *testing.T) {
	t.Helper()
	key := config.Key("cria.ai.estimates.enabled")
	key.Set(true)
	t.Cleanup(func() { key.Set(false) })
}

func write(t *testing.T, change func(s *xorm.Session) error) {
	t.Helper()
	require.NoError(t, cria.InWriteSession(change))
}

// queued are the ids of the tasks the queue has a job about.
func queued(t *testing.T) []int64 {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	var ids []int64
	require.NoError(t, s.Table(&background.Job{}).Where("kind = ?", duration.Kind).Asc("subject").Cols("subject").Find(&ids))
	return ids
}

// saved is the estimate that is kept for a task, whoever it is given out to.
// usersQueued are the ids of the people whose tasks a job is to look up.
func usersQueued(t *testing.T) []int64 {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	var ids []int64
	require.NoError(t, s.Table(&background.Job{}).Where("kind = ?", duration.KindUser).Asc("subject").Cols("subject").Find(&ids))
	return ids
}

func saved(t *testing.T, taskID int64) (duration.Estimate, bool) {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	row := &duration.Saved{}
	has, err := s.Where("task_id = ?", taskID).Get(row)
	require.NoError(t, err)
	return duration.Estimate{Minutes: row.Minutes, None: row.None}, has
}

// task is a task as it is stored.
func task(t *testing.T, id int64) *models.Task {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	found := &models.Task{}
	has, err := s.Where("id = ?", id).Get(found)
	require.NoError(t, err)
	require.True(t, has)
	return found
}

func created(t *testing.T, id int64) {
	t.Helper()
	events.TestListener(t, &models.TaskCreatedEvent{Task: task(t, id)}, &duration.Listener{On: "task.created"})
}

func updated(t *testing.T, id int64) {
	t.Helper()
	events.TestListener(t, &models.TaskUpdatedEvent{Task: task(t, id)}, &duration.Listener{On: "task.updated"})
}

func TestEstimates(t *testing.T) {
	t.Run("a new task is asked about when the model has time, and its estimate is kept", func(t *testing.T) {
		m := start(t, 40)
		created(t, 1)
		assert.Equal(t, []int64{1}, queued(t))
		_, has := saved(t, 1)
		assert.False(t, has)

		background.Work()
		assert.Empty(t, queued(t))
		estimate, has := saved(t, 1)
		assert.True(t, has)
		assert.Equal(t, duration.Estimate{Minutes: 45}, estimate)
		// The model is told the task's words, its list and its labels.
		assert.Equal(t, []duration.Task{{Title: "task #1", Notes: "Lorem Ipsum", List: "Test1", Labels: []string{"Label #4 - visible via other task"}}}, m.asked)
	})

	t.Run("a task that is done gets no job", func(t *testing.T) {
		start(t, 30)
		created(t, 2)
		updated(t, 2)
		assert.Empty(t, queued(t))
	})

	t.Run("only a change of a task's words asks again", func(t *testing.T) {
		m := start(t, 30)
		created(t, 1)
		background.Work()
		require.Len(t, m.asked, 1)

		// Another change: its priority.
		write(t, func(s *xorm.Session) error {
			_, err := s.ID(1).Cols("priority").Update(&models.Task{Priority: 3})
			return err
		})
		updated(t, 1)
		assert.Empty(t, queued(t))

		write(t, func(s *xorm.Session) error {
			_, err := s.ID(1).Cols("title").Update(&models.Task{Title: "Paint the fence for 3 hours"})
			return err
		})
		m.Set(func(f *aitest.Fake) {
			answer := f.Answer
			f.Answer = func(asked aitest.Asked) ai.Message {
				answer(asked)
				return aitest.Text(`{"kind":"do","minutes":180}`)
			}
		})
		updated(t, 1)
		assert.Equal(t, []int64{1}, queued(t))
		background.Work()
		require.Len(t, m.asked, 2)
		assert.Equal(t, "Paint the fence for 3 hours", m.asked[1].Title)
		estimate, _ := saved(t, 1)
		assert.Equal(t, duration.Estimate{Minutes: 180}, estimate)

		write(t, func(s *xorm.Session) error {
			_, err := s.ID(1).Cols("description").Update(&models.Task{Description: "<p>Both sides</p>"})
			return err
		})
		updated(t, 1)
		assert.Equal(t, []int64{1}, queued(t))
		background.Work()
		require.Len(t, m.asked, 3)
		assert.Equal(t, "Both sides", m.asked[2].Notes)
	})

	t.Run("a job about a task whose estimate is of its words asks nothing", func(t *testing.T) {
		m := start(t, 30)
		created(t, 1)
		background.Work()
		write(t, func(s *xorm.Session) error { return background.Add(s, duration.Kind, 1) })
		background.Work()
		assert.Empty(t, queued(t))
		assert.Len(t, m.asked, 1)
	})

	t.Run("a thing to buy, and a task the model can't tell of, are kept as such and not asked about again", func(t *testing.T) {
		m := start(t, 30)
		m.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.Text(`{"kind":"buy","minutes":15}`) }
		})
		created(t, 1)
		background.Work()
		estimate, has := saved(t, 1)
		assert.True(t, has)
		assert.Equal(t, duration.Estimate{None: true}, estimate)

		m.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.Text(`{"kind":"unclear","minutes":15}`) }
		})
		created(t, 3)
		background.Work()
		estimate, has = saved(t, 3)
		assert.True(t, has)
		assert.Equal(t, duration.Estimate{}, estimate)
		updated(t, 3)
		assert.Empty(t, queued(t))
	})

	t.Run("a task that is done, in the trash or gone by the time of its job is not asked about", func(t *testing.T) {
		m := start(t, 30)
		write(t, func(s *xorm.Session) error {
			if _, err := s.ID(3).Delete(&models.Task{}); err != nil {
				return err
			}
			return background.Add(s, duration.Kind, 2, 3, 999999)
		})
		background.Work()
		assert.Empty(t, queued(t))
		assert.Empty(t, m.asked)
		for _, id := range []int64{2, 3, 999999} {
			_, has := saved(t, id)
			assert.False(t, has)
		}
	})

	t.Run("a model that fails saves nothing, and the job is tried again", func(t *testing.T) {
		m := start(t, 30)
		m.Set(func(f *aitest.Fake) { f.Status = 500 })
		require.Error(t, duration.DoJob(context.Background(), 1))
		_, has := saved(t, 1)
		assert.False(t, has)

		created(t, 1)
		background.Work()
		assert.Equal(t, []int64{1}, queued(t))
	})

	t.Run("while a person has just asked, nothing is asked", func(t *testing.T) {
		m := start(t, 30)
		asked := 0
		m.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				asked++
				return aitest.Text("hello")
			}
		})
		_, err := ai.Chat(context.Background(), ai.Request{User: 1, Messages: []ai.Message{{Role: "user", Content: "hello"}}})
		require.NoError(t, err)
		require.ErrorIs(t, duration.DoJob(context.Background(), 1), ai.ErrNotQuiet)
		assert.Equal(t, 1, asked)
	})

	t.Run("a task that comes back from the trash is asked about", func(t *testing.T) {
		m := start(t, 30)
		write(t, func(s *xorm.Session) error {
			if _, err := s.ID(1).Delete(&models.Task{}); err != nil {
				return err
			}
			return background.Add(s, duration.Kind, 1)
		})
		background.Work()
		assert.Empty(t, queued(t))
		assert.Empty(t, m.asked)

		write(t, func(s *xorm.Session) error {
			_, err := s.ID(1).Unscoped().Cols("deleted_at").Update(&models.Task{})
			return err
		})
		events.TestListener(t, &models.TaskRestoredEvent{Task: task(t, 1)}, &duration.Listener{On: "task.restored"})
		assert.Equal(t, []int64{1}, queued(t))
		background.Work()
		assert.Len(t, m.asked, 1)
	})

	t.Run("the tasks of a list in the trash are not asked about until the list is back", func(t *testing.T) {
		m := start(t, 30)
		write(t, func(s *xorm.Session) error {
			_, err := s.ID(1).Delete(&models.Project{})
			return err
		})
		// Tasks 1 and 3 are open tasks of list 1.
		write(t, func(s *xorm.Session) error { return background.Add(s, duration.Kind, 1) })
		background.Work()
		assert.Empty(t, queued(t))
		assert.Empty(t, m.asked)
		duration.Fill()
		assert.NotContains(t, queued(t), int64(1))
		assert.NotContains(t, queued(t), int64(3))
		write(t, func(s *xorm.Session) error { return background.Remove(s, duration.Kind, queued(t)...) })

		write(t, func(s *xorm.Session) error {
			_, err := s.ID(1).Unscoped().Cols("deleted_at").Update(&models.Project{})
			return err
		})
		events.TestListener(t, &models.ProjectRestoredEvent{Project: &models.Project{ID: 1}}, &duration.Listener{On: "project.restored"})
		ids := queued(t)
		assert.Contains(t, ids, int64(1))
		assert.Contains(t, ids, int64(3))
		// Only that list's, and no task that is done.
		assert.NotContains(t, ids, int64(2))
		for _, id := range ids {
			assert.Equal(t, int64(1), task(t, id).ProjectID)
		}
	})

	t.Run("without a model nothing is queued", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		duration.FillAgain()
		on(t)
		created(t, 1)
		duration.Fill()
		assert.Empty(t, queued(t))
	})

	t.Run("unless the server is set to, nothing is queued and a job that is there asks nothing", func(t *testing.T) {
		m := start(t, 30)
		config.Key("cria.ai.estimates.enabled").Set(false)
		require.False(t, duration.Enabled())
		created(t, 1)
		duration.Fill()
		assert.Empty(t, queued(t))

		write(t, func(s *xorm.Session) error { return background.Add(s, duration.Kind, 1) })
		background.Work()
		assert.Empty(t, m.asked)
		_, has := saved(t, 1)
		assert.False(t, has)
	})
}

func TestWanted(t *testing.T) {
	m := start(t, 30)
	// User 1 made task 1.
	created(t, 1)
	background.Work()
	require.Len(t, m.asked, 1)
	_, has := saved(t, 1)
	require.True(t, has)

	t.Run("someone who wants none loses theirs, and their tasks are not asked about", func(t *testing.T) {
		require.NoError(t, duration.SetWanted(1, false))
		s := db.NewReadSession()
		wanted, err := duration.Wanted(s, 1)
		s.Close()
		require.NoError(t, err)
		assert.False(t, wanted)
		_, has := saved(t, 1)
		assert.False(t, has)

		// A job about a task of theirs asks nothing.
		created(t, 1)
		background.Work()
		assert.Empty(t, queued(t))
		assert.Len(t, m.asked, 1)
		_, has = saved(t, 1)
		assert.False(t, has)

		// The backfill leaves their tasks out, and takes other people's.
		duration.Fill()
		ids := queued(t)
		require.NotEmpty(t, ids)
		for _, id := range ids {
			assert.NotEqual(t, int64(1), task(t, id).CreatedByID)
		}
		write(t, func(s *xorm.Session) error { return background.Remove(s, duration.Kind, ids...) })
	})

	t.Run("someone who wants them again gets them, by a job that looks their tasks up", func(t *testing.T) {
		require.NoError(t, duration.SetWanted(1, true))
		// Nothing is looked through while they wait for the answer.
		assert.Empty(t, queued(t))
		assert.Equal(t, []int64{1}, usersQueued(t))
		asked := len(m.asked)
		background.Work()
		assert.Empty(t, usersQueued(t))
		assert.Greater(t, len(m.asked), asked)
		_, has := saved(t, 1)
		assert.True(t, has)
		// Only their own were looked up: the tasks of others are the backfill's.
		s := db.NewReadSession()
		var estimated []int64
		require.NoError(t, s.Table(&duration.Saved{}).Cols("task_id").Find(&estimated))
		s.Close()
		for _, id := range estimated {
			assert.Equal(t, int64(1), task(t, id).CreatedByID)
		}
		// Said twice, it is as said once.
		require.NoError(t, duration.SetWanted(1, true))
		assert.Empty(t, usersQueued(t))
	})

	t.Run("the estimates of tasks, in the order asked", func(t *testing.T) {
		write(t, func(s *xorm.Session) error {
			if _, err := s.Where("task_id > 0").Delete(&duration.Saved{}); err != nil {
				return err
			}
			_, err := s.Insert(&duration.Saved{TaskID: 3, Minutes: 45}, &duration.Saved{TaskID: 4, None: true}, &duration.Saved{TaskID: 5})
			return err
		})
		s := db.NewReadSession()
		defer s.Close()
		got, err := duration.Many(s, []int64{5, 999, 4, 3, 2})
		require.NoError(t, err)
		assert.Equal(t, []*duration.OfTask{{TaskID: 5}, {TaskID: 4, None: true}, {TaskID: 3, Minutes: 45}}, got)
	})

	t.Run("not of a task that is done, nor of one whose maker wants none, whatever is saved", func(t *testing.T) {
		// Task 2 is done. User 1 made task 3.
		write(t, func(s *xorm.Session) error {
			_, err := s.Insert(&duration.Saved{TaskID: 2, Minutes: 30})
			return err
		})
		require.NoError(t, duration.SetWanted(1, false))
		// As a job does that read the task before they said so.
		write(t, func(s *xorm.Session) error {
			_, err := s.Insert(&duration.Saved{TaskID: 3, Minutes: 45})
			return err
		})
		s := db.NewReadSession()
		defer s.Close()
		got, err := duration.Many(s, []int64{2, 3})
		require.NoError(t, err)
		assert.Empty(t, got)
		_, has, err := duration.Get(s, 3)
		require.NoError(t, err)
		assert.False(t, has)
	})

	t.Run("a change of a task whose maker wants none queues nothing", func(t *testing.T) {
		write(t, func(s *xorm.Session) error {
			_, err := s.Where("kind = ?", duration.Kind).Delete(&background.Job{})
			return err
		})
		changed := task(t, 1)
		changed.CreatedBy = &user.User{ID: 1}
		events.TestListener(t, &models.TaskUpdatedEvent{Task: changed}, &duration.Listener{On: "task.updated"})
		assert.Empty(t, queued(t))
	})
}

func TestFill(t *testing.T) {
	m := start(t, 30)
	created(t, 1)
	background.Work()
	require.Len(t, m.asked, 1)

	// The open tasks that aren't in the trash and have no estimate.
	// Those of a list that is gone or in the trash are not among them.
	s := db.NewReadSession()
	var tasks []*models.Task
	require.NoError(t, s.Where("done = ? AND id <> ?", false, 1).Asc("id").Find(&tasks))
	var open []int64
	for _, each := range tasks {
		there, err := s.Where("id = ?", each.ProjectID).Exist(&models.Project{})
		require.NoError(t, err)
		if there {
			open = append(open, each.ID)
		}
	}
	s.Close()
	require.NotEmpty(t, open)
	require.Less(t, len(open), len(tasks))

	duration.Fill()
	assert.Equal(t, open, queued(t))
	assert.NotContains(t, queued(t), int64(2))

	// Once: the listener keeps up from then on.
	write(t, func(s *xorm.Session) error { return background.Remove(s, duration.Kind, open...) })
	duration.Fill()
	assert.Empty(t, queued(t))

	t.Run("a task that changed while no estimates were made", func(t *testing.T) {
		m := start(t, 30)
		created(t, 1)
		created(t, 3)
		background.Work()
		require.Len(t, m.asked, 2)
		// Both estimates are older than their tasks; only task 1 has new words.
		write(t, func(s *xorm.Session) error {
			old := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)
			if _, err := s.Where("task_id IN (1, 3)").Cols("updated").NoAutoTime().Update(&duration.Saved{Updated: old}); err != nil {
				return err
			}
			_, err := s.ID(1).Cols("title").NoAutoTime().Update(&models.Task{Title: "Other words"})
			return err
		})
		duration.Fill()
		assert.Contains(t, queued(t), int64(1))
		assert.Contains(t, queued(t), int64(3))
		write(t, func(s *xorm.Session) error {
			_, err := s.Where("kind = ? AND subject NOT IN (1, 3)", duration.Kind).Delete(&background.Job{})
			return err
		})
		background.Work()
		require.Len(t, m.asked, 3)
		assert.Equal(t, "Other words", m.asked[2].Title)

		// Task 3 was not asked about, and is not queued again.
		duration.FillAgain()
		duration.Fill()
		assert.NotContains(t, queued(t), int64(1))
		assert.NotContains(t, queued(t), int64(3))
	})

	t.Run("more tasks than one lot", func(t *testing.T) {
		start(t, 30)
		many := make([]*models.Task, 0, duration.FillAtOnce+5)
		for i := range duration.FillAtOnce + 5 {
			many = append(many, &models.Task{Title: "one of many", ProjectID: 2, CreatedByID: 1, Index: int64(1000 + i)})
		}
		write(t, func(s *xorm.Session) error {
			_, err := s.Insert(&many)
			return err
		})
		duration.Fill()
		assert.Len(t, queued(t), len(open)+1+len(many))
	})
}

func TestHooks(t *testing.T) {
	m := start(t, 90)
	created(t, 1)
	background.Work()
	require.Len(t, m.asked, 1)

	t.Run("a copy of a task has its estimate, and isn't asked about", func(t *testing.T) {
		write(t, func(s *xorm.Session) error {
			// Task 3 has no estimate: its copy has none either.
			copies := map[int64]int64{1: 4, 3: 5}
			// More tasks than one statement takes, each with an estimate.
			many := 2 * duration.FillAtOnce
			tasks := make([]*models.Task, 0, 2*many)
			estimates := make([]*duration.Saved, 0, many)
			for i := range int64(many) {
				from, to := 2000+i, 12000+i
				tasks = append(tasks,
					&models.Task{ID: from, Title: "one of many", ProjectID: 2, CreatedByID: 2, Index: from},
					&models.Task{ID: to, Title: "one of many", ProjectID: 2, CreatedByID: 2, Index: to})
				estimates = append(estimates, &duration.Saved{TaskID: from, Minutes: 15})
				copies[from] = to
			}
			for part := range slices.Chunk(tasks, 100) {
				if _, err := s.Insert(&part); err != nil {
					return err
				}
			}
			for part := range slices.Chunk(estimates, 100) {
				if _, err := s.Insert(&part); err != nil {
					return err
				}
			}
			return duration.Duplicate(s, copies)
		})
		for _, id := range []int64{12000, 12000 + int64(duration.FillAtOnce), 12000 + 2*int64(duration.FillAtOnce) - 1} {
			estimate, has := saved(t, id)
			assert.True(t, has, id)
			assert.Equal(t, 15, estimate.Minutes)
		}
		estimate, has := saved(t, 4)
		assert.True(t, has)
		assert.Equal(t, duration.Estimate{Minutes: 90}, estimate)
		_, has = saved(t, 5)
		assert.False(t, has)
	})

	t.Run("not for someone who wants no estimates", func(t *testing.T) {
		// User 1 made the tasks 1 and 6.
		require.NoError(t, duration.SetWanted(1, false))
		t.Cleanup(func() { require.NoError(t, duration.SetWanted(1, true)) })
		write(t, func(s *xorm.Session) error {
			_, err := s.Insert(&duration.Saved{TaskID: 1, Minutes: 90})
			if err != nil {
				return err
			}
			return duration.Duplicate(s, map[int64]int64{1: 6})
		})
		_, has := saved(t, 6)
		assert.False(t, has)
	})

	t.Run("a task that is deleted for good leaves nothing", func(t *testing.T) {
		write(t, func(s *xorm.Session) error {
			if err := background.Add(s, duration.Kind, 1); err != nil {
				return err
			}
			return duration.Purge(s, 1)
		})
		_, has := saved(t, 1)
		assert.False(t, has)
		assert.Empty(t, queued(t))
	})
}
