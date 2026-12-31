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
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/duration"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGuess(t *testing.T) {
	f := aitest.Start(t)
	ctx := context.Background()
	says := func(content string) {
		f.Set(func(f *aitest.Fake) { f.Answer = func(aitest.Asked) ai.Message { return aitest.Text(content) } })
	}

	for name, each := range map[string]struct {
		says string
		want duration.Estimate
	}{
		"a length":                      {`{"kind":"do","minutes":45}`, duration.Estimate{Minutes: 45}},
		"a length between two":          {`{"kind":"do","minutes":20}`, duration.Estimate{Minutes: 15}},
		"as near to two: the shorter":   {`{"kind":"do","minutes":75}`, duration.Estimate{Minutes: 60}},
		"longer than any":               {`{"kind":"do","minutes":600}`, duration.Estimate{Minutes: 240}},
		"a thing to buy":                {`{"kind":"buy","minutes":15}`, duration.Estimate{None: true}},
		"it can't tell":                 {`{"kind":"unclear","minutes":15}`, duration.Estimate{}},
		"no length at all":              {`{"kind":"do","minutes":0}`, duration.Estimate{}},
		"more than a day":               {`{"kind":"do","minutes":100000}`, duration.Estimate{}},
		"a kind that isn't a choice":    {`{"kind":"chore","minutes":45}`, duration.Estimate{}},
		"a length without a kind":       {`{"minutes":45}`, duration.Estimate{}},
		"something else than was asked": {`about an hour`, duration.Estimate{}},
	} {
		t.Run(name, func(t *testing.T) {
			says(each.says)
			got, err := duration.Guess(ctx, 1, duration.Task{Title: "Mow the lawn"})
			require.NoError(t, err)
			assert.Equal(t, each.want, got)
		})
	}

	t.Run("the task is told as data, cut to size, apart from the instructions", func(t *testing.T) {
		says(`{"kind":"do","minutes":60}`)
		_, err := duration.Guess(ctx, 1, duration.Task{
			Title: " Mow the lawn ", Notes: strings.Repeat("n", 5000), List: "House", Labels: append([]string{"", "  "}, slices.Repeat([]string{" outside "}, 40)...),
		})
		require.NoError(t, err)
		var asked aitest.Asked
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		require.Len(t, asked.Messages, 2)
		assert.NotContains(t, asked.Messages[0].Content, "Mow the lawn")
		var told duration.Task
		require.NoError(t, json.Unmarshal([]byte(asked.Messages[1].Content), &told))
		assert.Equal(t, "Mow the lawn", told.Title)
		assert.Equal(t, "House", told.List)
		assert.Len(t, told.Notes, 800)
		assert.Equal(t, slices.Repeat([]string{"outside"}, 10), told.Labels, "none that is empty, and ten at the most")
		assert.Contains(t, string(asked.Format), `"buy","do","unclear"`)
		assert.Contains(t, string(asked.Format), `"minutes":{"type":"integer"}`)
	})

	t.Run("a task without a title is not asked about", func(t *testing.T) {
		before := f.Questions()
		got, err := duration.Guess(ctx, 1, duration.Task{Title: "  "})
		require.NoError(t, err)
		assert.Equal(t, duration.Estimate{}, got)
		assert.Equal(t, before, f.Questions())
	})

	t.Run("a model that fails is an error, not an estimate", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) { f.Status = 500 })
		_, err := duration.Guess(ctx, 1, duration.Task{Title: "Mow the lawn"})
		var unavailable *ai.ErrUnavailable
		require.ErrorAs(t, err, &unavailable)
	})
}
