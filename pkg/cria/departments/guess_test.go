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
	"testing"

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
		require.Len(t, asked.Messages, 2)
		assert.Contains(t, asked.Messages[0].Content, "The departments: Produce; Dairy; Bakery.")
		assert.Equal(t, ai.Message{Role: "user", Content: "Oat milk"}, asked.Messages[1])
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
