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

package background_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/background"
	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func TestMain(m *testing.M) { criatest.Main(m) }

const kind = "test"

// start gives the test an empty queue, a stand-in model nobody has asked,
// and a handler for the test's kind.
func start(t *testing.T, handler background.Handler) *aitest.Fake {
	t.Helper()
	db.LoadAndAssertFixtures(t)
	f := aitest.Start(t)
	aitest.Quiet(t)
	background.Register(kind, handler)
	background.ForgetSlow()
	t.Cleanup(func() { background.Forget(kind) })
	return f
}

func add(t *testing.T, subjects ...int64) {
	t.Helper()
	require.NoError(t, cria.InWriteSession(func(s *xorm.Session) error { return background.Add(s, kind, subjects...) }))
}

func jobs(t *testing.T) []*background.Job {
	t.Helper()
	s := db.NewReadSession()
	defer s.Close()
	var all []*background.Job
	require.NoError(t, s.Asc("id").Find(&all))
	return all
}

// due has every job be due now.
func due(t *testing.T) {
	t.Helper()
	require.NoError(t, cria.InWriteSession(func(s *xorm.Session) error {
		_, err := s.Where("id > 0").Cols("next_try").Update(&background.Job{NextTry: time.Now().Add(-time.Minute)})
		return err
	}))
}

// asks is a handler's question to the model, as a job asks it.
func asks(ctx context.Context) error {
	_, err := ai.Chat(ctx, ai.Request{Background: true, Messages: []ai.Message{{Role: "user", Content: "job"}}})
	return err
}

func TestWork(t *testing.T) {
	t.Run("the jobs are done one after another, the oldest first, and are gone then", func(t *testing.T) {
		var did []int64
		start(t, func(ctx context.Context, subject int64) error {
			did = append(did, subject)
			return asks(ctx)
		})
		add(t, 3, 1, 2)
		background.Work()
		assert.Equal(t, []int64{3, 1, 2}, did)
		assert.Empty(t, jobs(t))
	})

	t.Run("a job that is added again is done once, and starts anew", func(t *testing.T) {
		calls := 0
		fails := true
		start(t, func(context.Context, int64) error {
			calls++
			if fails {
				return errors.New("no")
			}
			return nil
		})
		add(t, 1)
		background.Work()
		require.Len(t, jobs(t), 1)
		assert.Equal(t, 1, jobs(t)[0].Tries)
		// Added again, twice: it needn't wait for its next try, has all its tries, and is one row still.
		add(t, 1, 1)
		add(t, 1)
		require.Len(t, jobs(t), 1)
		assert.Zero(t, jobs(t)[0].Tries)
		background.Work()
		assert.Equal(t, 2, calls)
		all := jobs(t)
		require.Len(t, all, 1)
		assert.Equal(t, 1, all[0].Tries)
		fails = false
		due(t)
		background.Work()
		assert.Equal(t, 3, calls)
		assert.Empty(t, jobs(t))
	})

	t.Run("nothing is done while a person has asked within the quiet time", func(t *testing.T) {
		calls := 0
		start(t, func(context.Context, int64) error { calls++; return nil })
		add(t, 1)
		_, err := ai.Chat(context.Background(), ai.Request{User: 1})
		require.NoError(t, err)
		background.Work()
		assert.Zero(t, calls)
		assert.Len(t, jobs(t), 1)
	})

	t.Run("a person who asks during a job ends the run, and the job is as it was", func(t *testing.T) {
		calls := 0
		f := start(t, func(ctx context.Context, _ int64) error {
			calls++
			return asks(ctx)
		})
		release := make(chan struct{})
		defer close(release)
		asked := make(chan struct{}, 1)
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(q aitest.Asked) ai.Message {
				if len(q.Messages) > 0 && q.Messages[0].Content == "job" {
					asked <- struct{}{}
					<-release
				}
				return aitest.Text("{}")
			}
		})
		add(t, 1, 2)
		done := make(chan struct{})
		go func() {
			background.Work()
			close(done)
		}()
		<-asked
		_, err := ai.Chat(context.Background(), ai.Request{User: 1, Messages: []ai.Message{{Role: "user", Content: "person"}}})
		require.NoError(t, err)
		<-done
		assert.Equal(t, 1, calls)
		all := jobs(t)
		require.Len(t, all, 2)
		assert.Zero(t, all[0].Tries)
	})

	t.Run("a job that fails is tried again later, three times in all", func(t *testing.T) {
		calls := 0
		start(t, func(context.Context, int64) error { calls++; return errors.New("no") })
		add(t, 1)
		background.Work()
		background.Work()
		assert.Equal(t, 1, calls, "not again before its time")
		all := jobs(t)
		require.Len(t, all, 1)
		assert.Equal(t, 1, all[0].Tries)
		assert.WithinDuration(t, time.Now().Add(5*time.Minute), all[0].NextTry, time.Minute)
		due(t)
		background.Work()
		all = jobs(t)
		require.Len(t, all, 1)
		assert.WithinDuration(t, time.Now().Add(time.Hour), all[0].NextTry, time.Minute)
		due(t)
		background.Work()
		assert.Equal(t, 3, calls)
		assert.Empty(t, jobs(t))
	})

	t.Run("a failed job doesn't hold up the others", func(t *testing.T) {
		var did []int64
		start(t, func(_ context.Context, subject int64) error {
			did = append(did, subject)
			if subject == 1 {
				return errors.New("no")
			}
			return nil
		})
		add(t, 1, 2)
		background.Work()
		assert.Equal(t, []int64{1, 2}, did)
		assert.Len(t, jobs(t), 1)
	})

	t.Run("a model that can't be reached costs no job a try, and is asked again later each time", func(t *testing.T) {
		calls := 0
		f := start(t, func(ctx context.Context, _ int64) error { calls++; return asks(ctx) })
		f.Set(func(f *aitest.Fake) { f.Status = 503 })
		add(t, 1, 2)
		background.Work()
		background.Work()
		assert.Equal(t, 1, calls, "not again a minute later")
		assert.Equal(t, 5*time.Minute, background.AskAgain())
		background.Work()
		assert.Equal(t, 2, calls, "the first job again")
		assert.Equal(t, 10*time.Minute, background.AskAgain())
		all := jobs(t)
		require.Len(t, all, 2)
		assert.Zero(t, all[0].Tries)
		assert.Zero(t, all[1].Tries)
		// Once it is there again, the jobs are done, and the next outage starts with a short wait.
		f.Set(func(f *aitest.Fake) { f.Status = 0 })
		background.Work()
		assert.Empty(t, jobs(t))
		assert.Zero(t, background.AskAgain())
	})

	t.Run("a model that doesn't answer in time costs one job a try, and no job after it", func(t *testing.T) {
		calls := 0
		f := start(t, func(ctx context.Context, _ int64) error { calls++; return asks(ctx) })
		aitest.Timeout(t, 1)
		release := make(chan struct{})
		var answers atomic.Bool
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				if !answers.Load() {
					<-release
				}
				return aitest.Text("{}")
			}
		})
		add(t, 1, 2)
		// The first job is the one that may be too much for the model: it loses a try, and the run ends.
		background.Work()
		assert.Equal(t, 1, calls)
		all := jobs(t)
		require.Len(t, all, 2)
		assert.Equal(t, 1, all[0].Tries)
		assert.Zero(t, all[1].Tries)
		// The next gets none either: that is the server, and costs nothing.
		// It waits all the same, so that it doesn't stay first for good,
		// and so does the queue, as for a server that can't be reached.
		background.Work()
		background.Work()
		assert.Equal(t, 2, calls)
		assert.Equal(t, 5*time.Minute, background.AskAgain())
		all = jobs(t)
		require.Len(t, all, 2)
		assert.Equal(t, 1, all[0].Tries)
		assert.Zero(t, all[1].Tries)
		assert.WithinDuration(t, time.Now().Add(5*time.Minute), all[1].NextTry, time.Minute)
		// Once it answers again, the jobs are done.
		answers.Store(true)
		close(release)
		due(t)
		background.Work()
		assert.Empty(t, jobs(t))
	})

	t.Run("two rows of a kind about a thing are one job: the newest", func(t *testing.T) {
		calls := 0
		start(t, func(context.Context, int64) error { calls++; return nil })
		// As two changes at the very same time leave them.
		require.NoError(t, cria.InWriteSession(func(s *xorm.Session) error {
			_, err := s.Insert(&[]*background.Job{
				{Kind: kind, Subject: 1, Tries: 2, NextTry: time.Now()},
				{Kind: kind, Subject: 1, NextTry: time.Now()},
			})
			return err
		}))
		background.Work()
		assert.Equal(t, 1, calls)
		assert.Empty(t, jobs(t))
	})

	t.Run("a person who asks between two timeouts doesn't make the second one count", func(t *testing.T) {
		f := start(t, func(ctx context.Context, _ int64) error { return asks(ctx) })
		aitest.Timeout(t, 1)
		release := make(chan struct{})
		defer close(release)
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(q aitest.Asked) ai.Message {
				if len(q.Messages) > 0 && q.Messages[0].Content == "job" {
					<-release
				}
				return aitest.Text("{}")
			}
		})
		add(t, 1, 2)
		background.Work()
		// A person asks, and the queue is not worked meanwhile.
		_, err := ai.Chat(context.Background(), ai.Request{User: 1})
		require.NoError(t, err)
		background.Work()
		aitest.Quiet(t)
		background.Work()
		all := jobs(t)
		require.Len(t, all, 2)
		assert.Equal(t, 1, all[0].Tries)
		assert.Zero(t, all[1].Tries)
	})

	t.Run("a model that fails at what a job asks costs that job a try, and the next is done", func(t *testing.T) {
		var did []int64
		f := start(t, func(ctx context.Context, subject int64) error { did = append(did, subject); return asks(ctx) })
		f.Set(func(f *aitest.Fake) { f.Status = 500 })
		add(t, 1, 2)
		background.Work()
		assert.Equal(t, []int64{1, 2}, did)
		all := jobs(t)
		require.Len(t, all, 2)
		assert.Equal(t, 1, all[0].Tries)
		assert.Equal(t, 1, all[1].Tries)
	})

	t.Run("a job that is added again while it is being done is not done with", func(t *testing.T) {
		calls := 0
		start(t, func(context.Context, int64) error {
			calls++
			if calls == 1 {
				add(t, 1)
			}
			return nil
		})
		add(t, 1)
		background.Work()
		assert.Equal(t, 2, calls, "done again, for what changed")
		assert.Empty(t, jobs(t))
	})

	t.Run("a job of a kind nothing does is removed", func(t *testing.T) {
		start(t, func(context.Context, int64) error { return nil })
		require.NoError(t, cria.InWriteSession(func(s *xorm.Session) error { return background.Add(s, "gone", 1) }))
		add(t, 2)
		background.Work()
		assert.Empty(t, jobs(t))
	})

	t.Run("removed jobs are not done", func(t *testing.T) {
		calls := 0
		start(t, func(context.Context, int64) error { calls++; return nil })
		add(t, 1, 2)
		require.NoError(t, cria.InWriteSession(func(s *xorm.Session) error { return background.Remove(s, kind, 1, 2) }))
		background.Work()
		assert.Zero(t, calls)
	})
}

func TestOff(t *testing.T) {
	t.Run("without a model nothing is added", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		require.False(t, background.Enabled())
		add(t, 1)
		assert.Empty(t, jobs(t))
	})

	t.Run("turned off, nothing is added or done", func(t *testing.T) {
		calls := 0
		start(t, func(context.Context, int64) error { calls++; return nil })
		add(t, 1)
		key := config.Key("cria.ai.background.disabled")
		key.Set(true)
		t.Cleanup(func() { key.Set(false) })
		require.False(t, background.Enabled())
		add(t, 2)
		background.Work()
		assert.Zero(t, calls)
		assert.Len(t, jobs(t), 1)
	})
}

func TestAdd(t *testing.T) {
	t.Run("many are added at once", func(t *testing.T) {
		start(t, func(context.Context, int64) error { return nil })
		many := make([]int64, 1200)
		for i := range many {
			many[i] = int64(i + 1)
		}
		add(t, many...)
		s := db.NewReadSession()
		defer s.Close()
		waiting, err := background.Waiting(s, kind)
		require.NoError(t, err)
		assert.EqualValues(t, 1200, waiting)
	})
}
