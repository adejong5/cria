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
package departments_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/departments"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func shelves(titles ...string) []*departments.Department {
	all := make([]*departments.Department, 0, len(titles))
	for i, title := range titles {
		all = append(all, &departments.Department{ID: int64(i + 1), ProjectID: store, Title: title})
	}
	return all
}

func TestGuess(t *testing.T) {
	ctx := context.Background()
	all := shelves("Produce", "Dairy", "Bakery")

	t.Run("without a model there is no guess to ask for", func(t *testing.T) {
		_, err := departments.Guess(ctx, all, "milk")
		require.ErrorAs(t, err, new(*ai.ErrNotConfigured))
	})

	f := aitest.Start(t)
	says := func(department string) {
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, map[string]string{"department": department}) }
		})
	}

	t.Run("the model picks one of the store's departments, and can pick no other", func(t *testing.T) {
		says("Dairy")
		got, err := departments.Guess(ctx, all, " Oat milk ")
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, int64(2), got.ID)

		var asked aitest.Asked
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		// The names are people's words: data in the user's turn, and none of them in the instructions.
		require.Len(t, asked.Messages, 2)
		assert.Equal(t, "system", asked.Messages[0].Role)
		assert.NotContains(t, asked.Messages[0].Content, "Dairy")
		assert.Equal(t, "user", asked.Messages[1].Role)
		assert.JSONEq(t, `{"item":"Oat milk","departments":["Produce","Dairy","Bakery"]}`, asked.Messages[1].Content)
		var schema struct {
			Properties struct {
				Department struct {
					Enum []string `json:"enum"`
				} `json:"department"`
			} `json:"properties"`
		}
		require.NoError(t, json.Unmarshal(asked.Format, &schema))
		assert.Equal(t, []string{"Produce", "Dairy", "Bakery", ""}, schema.Properties.Department.Enum)
	})

	t.Run("no department, one the store doesn't have, and an answer that is none are no guess", func(t *testing.T) {
		for _, answer := range []string{"", "Hardware", "dairy"} {
			says(answer)
			got, err := departments.Guess(ctx, all, "milk")
			require.NoError(t, err)
			assert.Nil(t, got, answer)
		}
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.Text("Dairy, I think") }
		})
		got, err := departments.Guess(ctx, all, "milk")
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("a model that doesn't answer is an error", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		defer f.Set(func(f *aitest.Fake) { f.Status = 0 })
		_, err := departments.Guess(ctx, all, "milk")
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
	})

	t.Run("a store without departments and a title that is no item ask nothing", func(t *testing.T) {
		before := f.Questions()
		for _, title := range []string{"", "   ", strings.Repeat("x", 101)} {
			got, err := departments.Guess(ctx, all, title)
			require.NoError(t, err)
			assert.Nil(t, got)
		}
		got, err := departments.Guess(ctx, nil, "milk")
		require.NoError(t, err)
		assert.Nil(t, got)
		assert.Equal(t, before, f.Questions())
	})
}

func TestGuessOnce(t *testing.T) {
	ctx := context.Background()
	all := shelves("Produce", "Dairy", "Bakery")
	f := aitest.Start(t)
	departments.ForgetGuesses()
	t.Cleanup(departments.ForgetGuesses)
	says := func(department string) {
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, map[string]string{"department": department}) }
		})
	}
	// holds makes the model take until it is let go to say a department.
	holds := func(department string) (letGo func()) {
		wait := make(chan struct{})
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				<-wait
				return aitest.JSON(t, map[string]string{"department": department})
			}
		})
		return func() { close(wait) }
	}
	// asked waits until the model has been asked that many questions.
	asked := func(questions int) {
		t.Helper()
		require.Eventually(t, func() bool { return f.Questions() == questions }, 5*time.Second, time.Millisecond)
	}
	guessIn := func(project int64, all []*departments.Department, title string) string {
		t.Helper()
		got, err := departments.GuessOnce(ctx, 1, project, all, title)
		require.NoError(t, err)
		if got == nil {
			return ""
		}
		return got.Title
	}
	guess := func(project int64, title string) string {
		t.Helper()
		return guessIn(project, all, title)
	}

	t.Run("an item is asked about once, however it is written and whoever asks", func(t *testing.T) {
		says("Dairy")
		assert.Equal(t, "Dairy", guess(store, "Oat milk"))
		says("Bakery")
		assert.Equal(t, "Dairy", guess(store, " oat MILK. "))
		got, err := departments.GuessOnce(ctx, 2, store, all, "oat milk")
		require.NoError(t, err)
		assert.Equal(t, "Dairy", got.Title)
		assert.Equal(t, 1, f.Questions())
		// Another store has its own departments, and its own answer.
		assert.Equal(t, "Bakery", guess(otherProject, "oat milk"))
		assert.Equal(t, 2, f.Questions())
	})

	t.Run("a name that is long only by its spaces and signs is the same item, and one too long is not asked about", func(t *testing.T) {
		says("Produce")
		before := f.Questions()
		// A new item, first asked about with a padded name: asked, and kept under the item's name.
		padded := "Spelt   flour" + strings.Repeat(" ", 120) + "!"
		assert.Equal(t, "Produce", guess(store, padded))
		assert.Equal(t, "Produce", guess(store, "spelt flour"))
		assert.Equal(t, before+1, f.Questions())
		// Too long for an item: not asked about, and nothing is kept for it.
		assert.Empty(t, guess(store, strings.Repeat("spelt flour ", 20)))
		assert.Equal(t, before+1, f.Questions())
	})

	t.Run("that the model named none is kept too", func(t *testing.T) {
		says("")
		before := f.Questions()
		assert.Empty(t, guess(store, "call the plumber"))
		assert.Empty(t, guess(store, "call the plumber"))
		assert.Equal(t, before+1, f.Questions())
	})

	t.Run("a store whose departments have changed is asked anew", func(t *testing.T) {
		says("Produce")
		before := f.Questions()
		assert.Equal(t, "Produce", guess(store, "kiwis"))
		// One more department: what was said before didn't know of it.
		says("Fruit")
		assert.Equal(t, "Fruit", guessIn(store, append(shelves("Produce", "Dairy", "Bakery"), &departments.Department{ID: 4, ProjectID: store, Title: "Fruit"}), "kiwis"))
		// One renamed.
		says("Greens")
		assert.Equal(t, "Greens", guessIn(store, shelves("Greens", "Dairy", "Bakery"), "kiwis"))
		assert.Equal(t, before+3, f.Questions())
		// As they were, the first answer is still there. Also when they are walked in another order.
		assert.Equal(t, "Produce", guess(store, "kiwis"))
		reordered := shelves("Produce", "Dairy", "Bakery")
		reordered[0], reordered[2] = reordered[2], reordered[0]
		assert.Equal(t, "Produce", guessIn(store, reordered, "kiwis"))
		assert.Equal(t, before+3, f.Questions())
	})

	t.Run("the same item asked about at once is one question, in the line of who asked first", func(t *testing.T) {
		before := f.Questions()
		release := holds("Produce")
		var wait sync.WaitGroup
		for range 5 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				got, err := departments.GuessOnce(ctx, 1, store, all, "bananas")
				assert.NoError(t, err)
				if assert.NotNil(t, got) {
					assert.Equal(t, "Produce", got.Title)
				}
			}()
		}
		// One of them is with the model. The others wait for it, or find its answer.
		asked(before + 1)
		var last aitest.Asked
		f.Set(func(f *aitest.Fake) { last = f.Asked[len(f.Asked)-1] })
		assert.JSONEq(t, `{"item":"bananas","departments":["Produce","Dairy","Bakery"]}`, last.Messages[1].Content)
		release()
		wait.Wait()
		assert.Equal(t, before+1, f.Questions())
	})

	t.Run("an answer that didn't come is not kept", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		_, err := departments.GuessOnce(ctx, 1, store, all, "rye bread")
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		f.Set(func(f *aitest.Fake) { f.Status = 0 })
		says("Bakery")
		assert.Equal(t, "Bakery", guess(store, "rye bread"))
	})

	t.Run("a question the model was asked is finished though who asked has left", func(t *testing.T) {
		before := f.Questions()
		release := holds("Bakery")
		gone, hangUp := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() {
			_, err := departments.GuessOnce(gone, 1, store, all, "bagels")
			done <- err
		}()
		asked(before + 1)
		hangUp()
		require.ErrorIs(t, <-done, context.Canceled)
		release()
		// Its answer is there for the next one, who asks the model nothing.
		assert.Equal(t, "Bakery", guess(store, "bagels"))
		assert.Equal(t, before+1, f.Questions())
	})

	t.Run("one that still waits its turn is dropped when who asked leaves, and asked again by who is still there", func(t *testing.T) {
		before := f.Questions()
		// The model is busy with something else of the same person's. What is
		// counted at the end holds however the three fall in time: the waits
		// below only make it likely that the second person joins the question
		// that is dropped, and asks it again as their own.
		release := holds("Dairy")
		busy := make(chan error, 1)
		go func() {
			_, err := departments.GuessOnce(ctx, 1, store, all, "butter")
			busy <- err
		}()
		asked(before + 1)
		gone, hangUp := context.WithCancel(ctx)
		left := make(chan error, 1)
		go func() {
			_, err := departments.GuessOnce(gone, 1, store, all, "cream")
			left <- err
		}()
		stays := make(chan string, 1)
		go func() {
			// Asked a moment later, by another person: it waits for the first one's question.
			time.Sleep(20 * time.Millisecond)
			got, err := departments.GuessOnce(ctx, 2, store, all, "cream")
			assert.NoError(t, err)
			if got == nil {
				stays <- ""
				return
			}
			stays <- got.Title
		}()
		time.Sleep(60 * time.Millisecond)
		hangUp()
		require.ErrorIs(t, <-left, context.Canceled)
		release()
		require.NoError(t, <-busy)
		assert.Equal(t, "Dairy", <-stays)
		// Butter, and cream once: the question that was dropped never reached the model.
		assert.Equal(t, before+2, f.Questions())
	})

	t.Run("when as many are kept as may be, the one kept longest goes, not all of them", func(t *testing.T) {
		departments.ForgetGuesses()
		defer departments.KeepGuesses(3)()
		// Each is kept a minute after the one before, by a clock of the test's.
		at := time.Now()
		defer departments.SetClock(func() time.Time { return at })()
		says("Produce")
		for _, item := range []string{"apples", "pears", "plums"} {
			guess(store, item)
			at = at.Add(time.Minute)
		}
		before := f.Questions()
		guess(store, "grapes")
		guess(store, "pears")
		guess(store, "plums")
		guess(store, "grapes")
		assert.Equal(t, before+1, f.Questions(), "the newer ones are still there")
		guess(store, "apples")
		assert.Equal(t, before+2, f.Questions(), "the oldest was let go for the new one")
	})
}

// TestLiveGuess is the test set for filing grocery items: what a model has
// to get right for a store's list to sort itself. See aitest.Live.
func TestLiveGuess(t *testing.T) {
	aitest.Live(t)
	ctx := context.Background()
	score := aitest.NewScore(t)
	all := shelves("Produce", "Bakery", "Deli", "Meat and seafood", "Dairy", "Frozen", "Pantry", "Snacks", "Drinks", "Household", "Health and beauty", "Pets")
	for item, want := range map[string]string{
		"bananas":             "Produce",
		"2 red onions":        "Produce",
		"sourdough loaf":      "Bakery",
		"sliced turkey":       "Deli",
		"chicken thighs":      "Meat and seafood",
		"salmon fillets":      "Meat and seafood",
		"oat milk":            "Dairy",
		"greek yogurt":        "Dairy",
		"frozen peas":         "Frozen",
		"ice cream":           "Frozen",
		"spaghetti":           "Pantry",
		"olive oil":           "Pantry",
		"tortilla chips":      "Snacks",
		"sparkling water":     "Drinks",
		"dish soap":           "Household",
		"paper towels":        "Household",
		"toothpaste":          "Health and beauty",
		"cat litter":          "Pets",
		"call the plumber":    "",
		"renew car insurance": "",
	} {
		got, err := departments.Guess(ctx, all, item)
		require.NoError(t, err)
		said := ""
		if got != nil {
			said = got.Title
		}
		score.Check(item, want, said)
	}
}
