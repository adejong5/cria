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
	guess := func(project int64, title string) string {
		t.Helper()
		got, err := departments.GuessOnce(ctx, project, all, title)
		require.NoError(t, err)
		if got == nil {
			return ""
		}
		return got.Title
	}

	t.Run("an item is asked about once, however it is written and whoever asks", func(t *testing.T) {
		says("Dairy")
		assert.Equal(t, "Dairy", guess(store, "Oat milk"))
		says("Bakery")
		assert.Equal(t, "Dairy", guess(store, " oat MILK. "))
		assert.Equal(t, 1, f.Questions())
		// Another store has its own departments, and its own answer.
		assert.Equal(t, "Bakery", guess(otherProject, "oat milk"))
		assert.Equal(t, 2, f.Questions())
	})

	t.Run("that the model named none is kept too", func(t *testing.T) {
		says("")
		before := f.Questions()
		assert.Empty(t, guess(store, "call the plumber"))
		assert.Empty(t, guess(store, "call the plumber"))
		assert.Equal(t, before+1, f.Questions())
	})

	t.Run("the same item asked about at once is one question", func(t *testing.T) {
		before := f.Questions()
		release := holds("Produce")
		var wait sync.WaitGroup
		for range 5 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				got, err := departments.GuessOnce(ctx, store, all, "bananas")
				assert.NoError(t, err)
				if assert.NotNil(t, got) {
					assert.Equal(t, "Produce", got.Title)
				}
			}()
		}
		time.Sleep(50 * time.Millisecond)
		release()
		wait.Wait()
		assert.Equal(t, before+1, f.Questions())
	})

	t.Run("a department that is gone since is none", func(t *testing.T) {
		got, err := departments.GuessOnce(ctx, store, shelves("Produce"), "oat milk")
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("an answer that didn't come is not kept, and who asked first can leave", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		_, err := departments.GuessOnce(ctx, store, all, "rye bread")
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		f.Set(func(f *aitest.Fake) { f.Status = 0 })

		release := holds("Bakery")
		gone, hangUp := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() {
			_, err := departments.GuessOnce(gone, store, all, "rye bread")
			done <- err
		}()
		time.Sleep(50 * time.Millisecond)
		hangUp()
		require.ErrorIs(t, <-done, context.Canceled)
		release()
		// The question went on, and its answer is there for the next one.
		assert.Eventually(t, func() bool { return guess(store, "rye bread") == "Bakery" }, 5*time.Second, 10*time.Millisecond)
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
