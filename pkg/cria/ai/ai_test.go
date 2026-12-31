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
package ai_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/log"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	log.InitLogger()
	config.InitDefaultConfig()
	os.Exit(m.Run())
}

var ctx = context.Background()

func set(t *testing.T, key config.Key, value any) {
	t.Helper()
	old := key.Get()
	key.Set(value)
	t.Cleanup(func() { key.Set(old) })
}

func TestEnabled(t *testing.T) {
	assert.False(t, ai.Enabled(), "off without an address")
	assert.Equal(t, ai.Status{}, ai.CurrentStatus(ctx))
	_, err := ai.Chat(ctx, ai.Request{})
	require.ErrorAs(t, err, new(*ai.ErrNotConfigured))

	set(t, "cria.ai.url", "ftp://example.com")
	assert.False(t, ai.Enabled(), "off with an address that is no http address")
	set(t, "cria.ai.url", " http://ollama.example.com:11434/ ")
	assert.Equal(t, "http://ollama.example.com:11434", ai.BaseURL())
	assert.False(t, ai.Enabled(), "off without the name of a model: none is asked by default")
	set(t, "cria.ai.model", " other:7b ")
	assert.True(t, ai.Enabled())
	assert.Equal(t, "other:7b", ai.Model())
	assert.Equal(t, 8192, ai.ContextSize(), "a size of its own where none is set")
	set(t, "cria.ai.contextsize", 1000)
	assert.Equal(t, 4096, ai.ContextSize(), "one too small for what the model is told is not taken: the smallest that is")
	assert.Positive(t, ai.Holds())
	set(t, "cria.ai.contextsize", 32768)
	assert.Equal(t, 32768, ai.ContextSize())
	assert.Equal(t, ai.DefaultTimeout, ai.Timeout())
	set(t, "cria.ai.timeout", 20)
	assert.Equal(t, 20*time.Second, ai.Timeout())
}

func TestChat(t *testing.T) {
	f := aitest.Start(t)
	schema := map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"type": "integer"}}}

	t.Run("asks without thinking, at temperature 0, with the schema and the tools", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Answer = func(aitest.Asked) ai.Message { return aitest.Text(`{"n":3}`) } })
		answer, err := ai.Chat(ctx, ai.Request{
			Messages: []ai.Message{{Role: "system", Content: "Count."}, {Role: "user", Content: "one two three"}},
			Schema:   schema,
			Tools:    []ai.Tool{{Name: "look", Description: "Looks.", Parameters: schema}},
		})
		require.NoError(t, err)
		assert.Equal(t, `{"n":3}`, answer.Content)

		var asked aitest.Asked
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		assert.Equal(t, aitest.Model, asked.Model)
		assert.Equal(t, []ai.Message{{Role: "system", Content: "Count."}, {Role: "user", Content: "one two three"}}, asked.Messages)
		require.NotNil(t, asked.Think)
		assert.False(t, *asked.Think)
		require.NotNil(t, asked.Stream)
		assert.False(t, *asked.Stream)
		assert.InDelta(t, 0, asked.Options["temperature"], 0)
		assert.InDelta(t, 8192, asked.Options["num_ctx"], 0, "a context is always asked for: what the model server gives by itself may be too small")
		assert.JSONEq(t, `{"type":"object","properties":{"n":{"type":"integer"}}}`, string(asked.Format))
		require.Len(t, asked.Tools, 1)
		assert.JSONEq(t, `{"type":"function","function":{"name":"look","description":"Looks.","parameters":{"type":"object","properties":{"n":{"type":"integer"}}}}}`, string(asked.Tools[0]))
	})

	t.Run("returns the tools the model asks for", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return ai.Message{Role: "assistant", ToolCalls: []ai.ToolCall{{Function: ai.ToolFunction{Name: "look", Arguments: json.RawMessage(`{"n":1}`)}}}}
			}
		})
		answer, err := ai.Chat(ctx, ai.Request{Messages: []ai.Message{{Role: "user", Content: "look"}}})
		require.NoError(t, err)
		require.Len(t, answer.ToolCalls, 1)
		assert.Equal(t, "look", answer.ToolCalls[0].Function.Name)
		assert.JSONEq(t, `{"n":1}`, string(answer.ToolCalls[0].Function.Arguments))
	})

	t.Run("an answer can be no longer than is said, and one that is cut off there is none", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Answer = func(aitest.Asked) ai.Message { return aitest.Text("on and on and") } })
		last := func() (asked aitest.Asked) {
			f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
			return asked
		}
		// Nothing is said of it: the model writes as much as it likes.
		_, err := ai.Chat(ctx, ai.Request{Messages: []ai.Message{{Role: "user", Content: "go"}}})
		require.NoError(t, err)
		assert.NotContains(t, last().Options, "num_predict")

		answer, err := ai.Chat(ctx, ai.Request{Messages: []ai.Message{{Role: "user", Content: "go"}}, Most: 50})
		require.NoError(t, err)
		assert.Equal(t, "on and on and", answer.Content, "the model stopped by itself")
		assert.InDelta(t, 50, last().Options["num_predict"], 0)

		f.Set(func(f *aitest.Fake) { f.Cuts = func(aitest.Asked) bool { return true } })
		defer f.Set(func(f *aitest.Fake) { f.Cuts = nil })
		_, err = ai.Chat(ctx, ai.Request{Messages: []ai.Message{{Role: "user", Content: "go"}}, Most: 50})
		var cut *ai.ErrUnavailable
		require.ErrorAs(t, err, &cut)
		assert.True(t, cut.Cut)
		assert.False(t, cut.Failed)

		// Without a limit of the question's, a model that stopped at one of its own has answered.
		answer, err = ai.Chat(ctx, ai.Request{Messages: []ai.Message{{Role: "user", Content: "go"}}})
		require.NoError(t, err)
		assert.Equal(t, "on and on and", answer.Content)
		assert.NotContains(t, last().Options, "num_predict")
	})

	t.Run("a server that refuses, or answers no JSON, is the model being unavailable", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusInternalServerError })
		_, err := ai.Chat(ctx, ai.Request{})
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		f.Set(func(f *aitest.Fake) { f.Status, f.Raw = 0, "<html>a proxy's page</html>" })
		_, err = ai.Chat(ctx, ai.Request{})
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		f.Set(func(f *aitest.Fake) { f.Raw = "" })
	})

	t.Run("questions go one after another", func(t *testing.T) {
		// Counted where the model is: how many questions it has at once.
		var mu sync.Mutex
		running, most := 0, 0
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				mu.Lock()
				running++
				most = max(most, running)
				mu.Unlock()
				time.Sleep(time.Millisecond)
				mu.Lock()
				running--
				mu.Unlock()
				return aitest.Text("{}")
			}
		})
		var wait sync.WaitGroup
		for range 5 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				_, err := ai.Chat(ctx, ai.Request{})
				assert.NoError(t, err)
			}()
		}
		wait.Wait()
		assert.Equal(t, 1, most)
	})

	// holds makes the model take until it is let go for each question, and
	// says which question it is at by the question's own words.
	holds := func() (at chan string, letGo func()) {
		at = make(chan string, 16)
		wait := make(chan struct{})
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(asked aitest.Asked) ai.Message {
				at <- asked.Messages[0].Content
				<-wait
				return aitest.Text("{}")
			}
		})
		return at, func() { close(wait) }
	}
	ask := func(c context.Context, user int64, says string, more ...func(*ai.Request)) chan error {
		done := make(chan error, 1)
		req := ai.Request{User: user, Messages: []ai.Message{{Role: "user", Content: says}}}
		for _, change := range more {
			change(&req)
		}
		go func() {
			_, err := ai.Chat(c, req)
			done <- err
		}()
		return done
	}

	t.Run("one person's questions go one after another: they have one place in the line", func(t *testing.T) {
		at, letGo := holds()
		first := ask(ctx, 1, "one's first")
		require.Equal(t, "one's first", <-at)
		// Two more of the same person's, then another person's: that one is next.
		second := ask(ctx, 1, "one's second")
		third := ask(ctx, 1, "one's third")
		require.Eventually(t, func() bool { return ai.Waiting(1) == 3 }, time.Second, time.Millisecond)
		other := ask(ctx, 2, "two's")
		// The other person's is through its own line and waits with everyone's. The first
		// person's two can't: they wait behind the one the model has, until its answer is back.
		require.Eventually(t, func() bool { return ai.Waiting(2) == 1 }, time.Second, time.Millisecond)
		letGo()
		for _, done := range []chan error{first, second, third, other} {
			require.NoError(t, <-done)
		}
		assert.Equal(t, "two's", <-at, "not behind everything the first person asked")
		assert.Zero(t, ai.Lines(), "a line is gone with its last question")
	})

	t.Run("a question that waits in its person's line is dropped when they leave", func(t *testing.T) {
		at, letGo := holds()
		first := ask(ctx, 1, "stays")
		require.Equal(t, "stays", <-at)
		gone, hangUp := context.WithCancel(ctx)
		second := ask(gone, 1, "leaves")
		require.Eventually(t, func() bool { return ai.Waiting(1) == 2 }, time.Second, time.Millisecond)
		hangUp()
		require.ErrorIs(t, <-second, context.Canceled)
		letGo()
		require.NoError(t, <-first)
		assert.Empty(t, at, "the model was never asked it")
		assert.Zero(t, ai.Lines())
	})

	t.Run("a question to finish is finished though who asked has left, once the model was asked", func(t *testing.T) {
		at, letGo := holds()
		gone, hangUp := context.WithCancel(ctx)
		finishes := ask(gone, 0, "kept for others", func(r *ai.Request) { r.Finish = true })
		require.Equal(t, "kept for others", <-at)
		hangUp()
		select {
		case err := <-finishes:
			t.Fatalf("given up: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		letGo()
		require.NoError(t, <-finishes)

		// One that is not, is given up.
		at, letGo = holds()
		defer letGo()
		gone, hangUp = context.WithCancel(ctx)
		leaves := ask(gone, 0, "nobody's")
		require.Equal(t, "nobody's", <-at)
		hangUp()
		require.ErrorIs(t, <-leaves, context.Canceled)
	})

	t.Run("the model has no longer than a question gives it", func(t *testing.T) {
		_, letGo := holds()
		defer letGo()
		started := time.Now()
		err := <-ask(ctx, 0, "quick", func(r *ai.Request) { r.Limit = 50 * time.Millisecond })
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		assert.Less(t, time.Since(started), 5*time.Second)
	})

	t.Run("someone who hangs up while waiting gets their own error, not the model's", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Answer = nil })
		release := ai.HoldTurn()
		defer release()
		gone, hangUp := context.WithCancel(ctx)
		hangUp()
		before := f.Questions()
		_, err := ai.Chat(gone, ai.Request{})
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, before, f.Questions())
	})

	t.Run("a question that waits past the time limit fails", func(t *testing.T) {
		set(t, "cria.ai.timeout", 1)
		release := ai.HoldTurn()
		defer release()
		started := time.Now()
		_, err := ai.Chat(ctx, ai.Request{})
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		assert.Less(t, time.Since(started), 5*time.Second)
	})
}

func TestStatus(t *testing.T) {
	f := aitest.Start(t)
	assert.Equal(t, ai.Status{Enabled: true, Ready: true, Model: aitest.Model}, ai.CurrentStatus(ctx))

	t.Run("a server without the model is not ready", func(t *testing.T) {
		defer ai.SetModel("missing:1b")()
		assert.Equal(t, ai.Status{Enabled: true, Ready: false, Model: "missing:1b"}, ai.CurrentStatus(ctx))
	})
	t.Run("a name without a tag is its latest", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Models = []string{"plain:latest"} })
		defer ai.SetModel("plain")()
		assert.True(t, ai.CurrentStatus(ctx).Ready)
	})
	t.Run("what the server said is believed for a while", func(t *testing.T) {
		defer ai.SetModel("kept:1b")()
		f.Set(func(f *aitest.Fake) { f.Models = []string{"kept:1b"} })
		require.True(t, ai.CurrentStatus(ctx).Ready)
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		assert.True(t, ai.CurrentStatus(ctx).Ready, "not asked again so soon")
		f.Set(func(f *aitest.Fake) { f.Status = 0 })
	})
	t.Run("someone who hangs up doesn't make the model look gone to the others", func(t *testing.T) {
		defer ai.SetModel("here:1b")()
		f.Set(func(f *aitest.Fake) { f.Models = []string{"here:1b"} })
		gone, hangUp := context.WithCancel(ctx)
		hangUp()
		ai.CurrentStatus(gone)
		assert.Eventually(t, func() bool { return ai.CurrentStatus(ctx).Ready }, 5*time.Second, 10*time.Millisecond)
		// And it is what was heard that is kept, not what the one who left was told.
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		assert.True(t, ai.CurrentStatus(ctx).Ready)
		f.Set(func(f *aitest.Fake) { f.Status = 0 })
	})
	t.Run("a server that doesn't answer, or answers no JSON, is not ready", func(t *testing.T) {
		defer ai.SetModel("away:1b")()
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		assert.Equal(t, ai.Status{Enabled: true, Ready: false, Model: "away:1b"}, ai.CurrentStatus(ctx))
		defer ai.SetModel("page:1b")()
		f.Set(func(f *aitest.Fake) { f.Status, f.Raw = 0, "<html>a proxy's page</html>" })
		assert.Equal(t, ai.Status{Enabled: true, Ready: false, Model: "page:1b"}, ai.CurrentStatus(ctx))
		f.Set(func(f *aitest.Fake) { f.Raw = "" })
	})
}

// TestLiveModel asks a real model for what every feature needs of it: an
// answer that follows a schema, and a call of a tool. See aitest.Live.
func TestLiveModel(t *testing.T) {
	aitest.Live(t)
	score := aitest.NewScore(t)
	require.True(t, ai.CurrentStatus(ctx).Ready, "the model server has the model")

	answer, err := ai.Chat(ctx, ai.Request{
		Messages: []ai.Message{
			{Role: "system", Content: "Answer with the number of words in what the user says."},
			{Role: "user", Content: "buy oat milk tomorrow"},
		},
		Schema: map[string]any{"type": "object", "properties": map[string]any{"words": map[string]any{"type": "integer"}}, "required": []string{"words"}},
	})
	require.NoError(t, err)
	var counted struct {
		Words *int `json:"words"`
	}
	require.NoError(t, json.Unmarshal([]byte(answer.Content), &counted), "the answer follows the schema")
	require.NotNil(t, counted.Words)
	score.Check("the words counted", 4, *counted.Words)

	answer, err = ai.Chat(ctx, ai.Request{
		Messages: []ai.Message{
			{Role: "system", Content: "Use the tools to answer."},
			{Role: "user", Content: "How many tasks are in the list House?"},
		},
		Tools: []ai.Tool{{
			Name: "count_tasks", Description: "Counts the tasks in a list.",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{"list": map[string]any{"type": "string"}}, "required": []string{"list"}},
		}},
	})
	require.NoError(t, err)
	require.Len(t, answer.ToolCalls, 1, "the model asks for the tool")
	score.Check("the tool asked for", "count_tasks", answer.ToolCalls[0].Function.Name)
	var args struct {
		List string `json:"list"`
	}
	require.NoError(t, json.Unmarshal(answer.ToolCalls[0].Function.Arguments, &args))
	score.Check("the list asked about", "House", args.List)
}

func TestLineHold(t *testing.T) {
	line := ai.NewLine()
	first, err := line.Hold(1)
	require.NoError(t, err)

	// The same person's second is refused at once: while the first only holds its place, and when it is through.
	_, err = line.Hold(1)
	require.ErrorIs(t, err, ai.ErrOneAtATime)
	leave, err := first.Enter(ctx)
	require.NoError(t, err)
	_, err = line.Hold(1)
	require.ErrorIs(t, err, ai.ErrOneAtATime)

	// Another person's holds a place at once, waits its turn, and is dropped when they leave.
	second, err := line.Hold(2)
	require.NoError(t, err)
	gone, cancel := context.WithCancel(ctx)
	cancel()
	_, err = second.Enter(gone)
	require.ErrorIs(t, err, context.Canceled)
	// Having left, they can come again: and wait for the first to be through.
	second, err = line.Hold(2)
	require.NoError(t, err)
	entered := make(chan func(), 1)
	go func() {
		leave, err := second.Enter(ctx)
		assert.NoError(t, err)
		entered <- leave
	}()
	select {
	case <-entered:
		t.Fatal("two were let through at once")
	case <-time.After(20 * time.Millisecond):
	}
	leave()
	(<-entered)()

	// A place that is given up without its turn is free again: given up once, however often.
	third, err := line.Hold(1)
	require.NoError(t, err)
	third.Leave()
	third.Leave()
	third, err = line.Hold(1)
	require.NoError(t, err)
	leave, err = third.Enter(ctx)
	require.NoError(t, err)
	leave()
	// Leaving after the turn is through takes nobody else's place away.
	third.Leave()
	other, err := line.Hold(1)
	require.NoError(t, err)
	third.Leave()
	_, err = line.Hold(1)
	require.ErrorIs(t, err, ai.ErrOneAtATime)
	other.Leave()
}

func TestLineQuiet(t *testing.T) {
	line := ai.NewLine()
	require.False(t, line.Quiet(time.Hour), "a new line counts as just asked")
	// A quiet time short enough to wait for.
	const short = 20 * time.Millisecond
	time.Sleep(short + 10*time.Millisecond)
	require.True(t, line.Quiet(short))

	t.Run("work nobody waits for gets the turn, and nothing else of its kind does meanwhile", func(t *testing.T) {
		quiet, leave, err := line.EnterQuiet(ctx, short)
		require.NoError(t, err)
		require.NoError(t, quiet.Err())
		_, _, err = line.EnterQuiet(ctx, 0)
		require.ErrorIs(t, err, ai.ErrNotQuiet)
		assert.False(t, line.Quiet(0))
		leave()
		leave()
		assert.True(t, line.Quiet(short), "it counts as nobody's asking")
	})

	t.Run("a person who asks ends it, and gets the turn when it lets go", func(t *testing.T) {
		quiet, leave, err := line.EnterQuiet(ctx, short)
		require.NoError(t, err)
		entered := make(chan func(), 1)
		go func() {
			leavePerson, err := line.Enter(ctx, 1)
			assert.NoError(t, err)
			entered <- leavePerson
		}()
		select {
		case <-quiet.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("the work was not told to stop")
		}
		require.ErrorIs(t, context.Cause(quiet), ai.ErrNotQuiet)
		select {
		case <-entered:
			t.Fatal("two had the turn at once")
		case <-time.After(20 * time.Millisecond):
		}
		leave()
		leavePerson := <-entered

		// While a person has the turn, and for the quiet time after, there is none.
		_, _, err = line.EnterQuiet(ctx, 0)
		require.ErrorIs(t, err, ai.ErrNotQuiet)
		leavePerson()
		_, _, err = line.EnterQuiet(ctx, time.Hour)
		require.ErrorIs(t, err, ai.ErrNotQuiet)
		assert.False(t, line.Quiet(time.Hour))
		time.Sleep(30 * time.Millisecond)
		assert.True(t, line.Quiet(20*time.Millisecond))
		_, leave, err = line.EnterQuiet(ctx, 20*time.Millisecond)
		require.NoError(t, err)
		leave()
	})

	t.Run("a person who gives up waiting still counts as having asked", func(t *testing.T) {
		line := ai.NewLine()
		quiet, leave, err := line.EnterQuiet(ctx, 0)
		require.NoError(t, err)
		gone, cancel := context.WithCancel(ctx)
		left := make(chan error, 1)
		go func() {
			_, err := line.Enter(gone, 1)
			left <- err
		}()
		// They are waiting once the work is told to stop.
		<-quiet.Done()
		cancel()
		require.ErrorIs(t, <-left, context.Canceled)
		leave()
		assert.False(t, line.Quiet(time.Hour))
	})
}

func TestChatBackground(t *testing.T) {
	f := aitest.Start(t)
	background := ai.Request{Background: true, Messages: []ai.Message{{Role: "user", Content: "x"}}}

	t.Run("it is asked when nobody has asked for the quiet time", func(t *testing.T) {
		aitest.Quiet(t)
		f.Set(func(f *aitest.Fake) { f.Answer = func(aitest.Asked) ai.Message { return aitest.Text("done") } })
		answer, err := ai.Chat(ctx, background)
		require.NoError(t, err)
		assert.Equal(t, "done", answer.Content)
		assert.True(t, ai.Quiet(), "its own asking is nobody's")
	})

	t.Run("it is not asked after a person has, and doesn't wait", func(t *testing.T) {
		_, err := ai.Chat(ctx, ai.Request{User: 1})
		require.NoError(t, err)
		assert.False(t, ai.Quiet())
		before := f.Questions()
		started := time.Now()
		_, err = ai.Chat(ctx, background)
		require.ErrorIs(t, err, ai.ErrNotQuiet)
		assert.Equal(t, before, f.Questions())
		assert.Less(t, time.Since(started), time.Second)
	})

	t.Run("the quiet time is a setting, in minutes", func(t *testing.T) {
		assert.Equal(t, 10*time.Minute, ai.QuietTime())
		set(t, "cria.ai.background.quiet", 3)
		assert.Equal(t, 3*time.Minute, ai.QuietTime())
	})

	t.Run("a person who asks meanwhile ends it at once and is answered", func(t *testing.T) {
		aitest.Quiet(t)
		asked := make(chan struct{}, 1)
		release := make(chan struct{})
		defer close(release)
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(asked_ aitest.Asked) ai.Message {
				// The background question is held, as by a model that is writing.
				if asked_.Messages[0].Content == "x" {
					asked <- struct{}{}
					<-release
				}
				return aitest.Text("for the person")
			}
		})
		failed := make(chan error, 1)
		go func() {
			_, err := ai.Chat(ctx, background)
			failed <- err
		}()
		<-asked
		started := time.Now()
		answer, err := ai.Chat(ctx, ai.Request{User: 1, Messages: []ai.Message{{Role: "user", Content: "person"}}})
		require.NoError(t, err)
		assert.Equal(t, "for the person", answer.Content)
		assert.Less(t, time.Since(started), 2*time.Second)
		require.ErrorIs(t, <-failed, ai.ErrNotQuiet)
	})
}

func TestChatSlow(t *testing.T) {
	f := aitest.Start(t)
	set(t, "cria.ai.timeout", 1)
	release := make(chan struct{})
	defer close(release)
	f.Set(func(f *aitest.Fake) {
		f.Answer = func(aitest.Asked) ai.Message {
			<-release
			return aitest.Text("{}")
		}
	})
	_, err := ai.Chat(ctx, ai.Request{User: 1})
	var unavailable *ai.ErrUnavailable
	require.ErrorAs(t, err, &unavailable)
	assert.True(t, unavailable.Slow)
	assert.False(t, unavailable.Failed)

	// A server that says no at once is not slow.
	f.Set(func(f *aitest.Fake) { f.Status = 503 })
	_, err = ai.Chat(ctx, ai.Request{User: 1})
	require.ErrorAs(t, err, &unavailable)
	assert.False(t, unavailable.Slow)
}
