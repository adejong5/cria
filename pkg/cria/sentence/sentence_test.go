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
package sentence_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/ai/aitest"
	"code.vikunja.io/api/pkg/cria/sentence"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// It is Tuesday 2026-12-22, five past two in the afternoon, in Berlin.
func tuesday(t *testing.T) (time.Time, *time.Location) {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	return time.Date(2026, 12, 22, 14, 5, 0, 0, zone), zone
}

// answer is what the stand-in model says: the fields given, and nothing for the others.
func answer(fields map[string]any) map[string]any {
	all := map[string]any{
		"title": "", "notes": "", "list": "", "due_date": "", "due_time": "", "repeat": "",
		"reminders_minutes_before": []int{}, "assignees": []string{}, "priority": "", "labels": []string{},
	}
	for name, value := range fields {
		all[name] = value
	}
	return all
}

func TestRead(t *testing.T) {
	ctx := context.Background()
	now, zone := tuesday(t)
	f := aitest.Start(t)
	// read has the model say the fields for a sentence said in the list House.
	read := func(t *testing.T, says string, fields map[string]any) *sentence.Preview {
		t.Helper()
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, answer(fields)) }
		})
		got, err := sentence.Read(ctx, household(), sentence.Asked{Text: says, List: 2, Now: now, Zone: zone})
		require.NoError(t, err)
		return got
	}

	t.Run("what the model is given: the fields and the days as instructions, the person's words and names as data", func(t *testing.T) {
		read(t, " Take the bins out ", nil)
		var asked aitest.Asked
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		require.Len(t, asked.Messages, 2)
		system := asked.Messages[0].Content
		assert.Contains(t, system, "It is now Tuesday 2026-12-22, 14:05.")
		assert.Contains(t, system, "2026-12-22 Tuesday (today)\n2026-12-23 Wednesday (tomorrow)\n2026-12-24 Thursday\n")
		assert.Contains(t, system, "2027-01-04 Monday\n")
		assert.NotContains(t, system, "2027-01-05")
		for _, name := range []string{"Groceries", "errands", "Sam Lee", "Take the bins"} {
			assert.NotContains(t, system, name)
		}
		assert.JSONEq(t, `{
			"lists": ["Inbox", "House", "Groceries", "Work"],
			"labels": ["errands", "phone", "waiting"],
			"people": [{"username": "alex", "name": "Alex Rivera"}, {"username": "sam", "name": "Sam Lee"}],
			"speaker": "alex",
			"sentence": "Take the bins out"
		}`, asked.Messages[1].Content)

		var schema struct {
			Properties map[string]struct {
				Enum  []string `json:"enum"`
				Items struct {
					Enum []string `json:"enum"`
				} `json:"items"`
			} `json:"properties"`
			Required []string `json:"required"`
		}
		require.NoError(t, json.Unmarshal(asked.Format, &schema))
		assert.Equal(t, []string{"Inbox", "House", "Groceries", "Work", ""}, schema.Properties["list"].Enum)
		assert.Equal(t, []string{"errands", "phone", "waiting"}, schema.Properties["labels"].Items.Enum)
		assert.Equal(t, []string{"alex", "sam"}, schema.Properties["assignees"].Items.Enum)
		assert.Equal(t, []string{"", "p1", "p2", "p3"}, schema.Properties["priority"].Enum)
		assert.Len(t, schema.Required, 10)
	})

	t.Run("very many lists, labels and people of long names leave the model its context", func(t *testing.T) {
		aitest.ContextSize(t, 0)
		many := household()
		many.Lists, many.Labels, many.People = nil, nil, nil
		for i := range 200 {
			many.Lists = append(many.Lists, sentence.List{ID: int64(i + 1), Title: fmt.Sprintf("%03d %s", i, strings.Repeat("a", 240))})
			many.Labels = append(many.Labels, sentence.PreviewLabel{ID: int64(i + 1), Title: fmt.Sprintf("%03d %s", i, strings.Repeat("o", 240))})
		}
		for i := range 60 {
			many.People = append(many.People, sentence.PreviewPerson{ID: int64(i + 1), Username: fmt.Sprintf("user%03d", i), Name: strings.Repeat("n", 200)})
		}
		// The model names the first list and label by their names as it was
		// told them: cut. The person says the list's whole name.
		first := "000 " + strings.Repeat("a", 116)
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return aitest.JSON(t, answer(map[string]any{"title": "X", "list": first, "labels": []string{"000 " + strings.Repeat("o", 116)}}))
			}
		})
		got, err := sentence.Read(ctx, many, sentence.Asked{Text: "x in " + many.Lists[0].Title, Now: now, Zone: zone})
		require.NoError(t, err)
		assert.Equal(t, int64(1), got.ListID, "a list is found by its name as the model was told it, and is said by its whole name")
		require.Len(t, got.Labels, 1)
		assert.Equal(t, many.Labels[0], got.Labels[0], "what is given back has its name whole")
		assert.Empty(t, got.LeftOut)

		var asked aitest.Asked
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		told := len(asked.Messages[0].Content) + len(asked.Messages[1].Content) + len(asked.Format)
		// What a context of the usual size holds, with room for the answer.
		assert.Less(t, told, (8192-1000)*5/2, "all that the model is told fits")
		var given struct {
			Lists  []string `json:"lists"`
			Labels []string `json:"labels"`
			People []any    `json:"people"`
		}
		require.NoError(t, json.Unmarshal([]byte(asked.Messages[1].Content), &given))
		assert.NotEmpty(t, given.Lists)
		assert.Less(t, len(given.Lists), 200, "the first of the lists")
		small := len(given.Lists)
		assert.Equal(t, first, given.Lists[0], "each name no longer than it needs to be")
		assert.NotEmpty(t, given.Labels)
		assert.NotEmpty(t, given.People)
		assert.Len(t, many.Lists, 200, "what the person has is left as it is")
		assert.Len(t, many.Lists[0].Title, 244)

		// The list that is said, and the one the task goes to anyway, are
		// told before the others: the last two of two hundred here.
		_, err = sentence.Read(ctx, many, sentence.Asked{Text: "x in " + many.Lists[199].Title, List: 199, Now: now, Zone: zone})
		require.NoError(t, err)
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		require.NoError(t, json.Unmarshal([]byte(asked.Messages[1].Content), &given))
		assert.Equal(t, []string{"198 " + strings.Repeat("a", 116), "199 " + strings.Repeat("a", 116), first}, given.Lists[:3])

		// A name cut at a space is told without it, and found. Two lists
		// alike as far as they are told: the one that is said whole.
		spaced := household()
		long := strings.Repeat("b", 119) + " "
		spaced.Lists = append(spaced.Lists, sentence.List{ID: 7, Title: long + "one"}, sentence.List{ID: 8, Title: long + "two"})
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return aitest.JSON(t, answer(map[string]any{"title": "X", "list": strings.Repeat("b", 119)}))
			}
		})
		got, err = sentence.Read(ctx, spaced, sentence.Asked{Text: "x in " + long + "two", List: 2, Now: now, Zone: zone})
		require.NoError(t, err)
		assert.Equal(t, int64(8), got.ListID)
		assert.Empty(t, got.LeftOut)
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		require.NoError(t, json.Unmarshal([]byte(asked.Messages[1].Content), &given))
		assert.Contains(t, given.Lists, strings.Repeat("b", 119))
		// Also when the task would go to the other of the two anyway.
		got, err = sentence.Read(ctx, spaced, sentence.Asked{Text: "x in " + long + "two", List: 7, Now: now, Zone: zone})
		require.NoError(t, err)
		assert.Equal(t, int64(8), got.ListID, "the list said whole, before the one the task goes to anyway")
		// Labels alike as far as they are told: the one that is said whole.
		spaced.Labels = append(spaced.Labels, sentence.PreviewLabel{ID: 8, Title: long + "one"}, sentence.PreviewLabel{ID: 9, Title: long + "two"})
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return aitest.JSON(t, answer(map[string]any{"title": "X", "labels": []string{strings.Repeat("b", 119)}}))
			}
		})
		got, err = sentence.Read(ctx, spaced, sentence.Asked{Text: "x, label " + long + "two", List: 2, Now: now, Zone: zone})
		require.NoError(t, err)
		require.Len(t, got.Labels, 1)
		assert.Equal(t, int64(9), got.Labels[0].ID)

		// A label and a person the sentence says are told before the others too.
		last := many.Labels[199].Title
		_, err = sentence.Read(ctx, many, sentence.Asked{Text: "x for user059, label " + last, Now: now, Zone: zone})
		require.NoError(t, err)
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		var saidFirst struct {
			Labels []string `json:"labels"`
			People []struct {
				Username string `json:"username"`
			} `json:"people"`
		}
		require.NoError(t, json.Unmarshal([]byte(asked.Messages[1].Content), &saidFirst))
		assert.Equal(t, "199 "+strings.Repeat("o", 116), saidFirst.Labels[0])
		assert.Equal(t, "user059", saidFirst.People[0].Username)

		// A sentence of signs that JSON writes longer takes its room from the names.
		_, err = sentence.Read(ctx, many, sentence.Asked{Text: strings.Repeat("<", 1000), Now: now, Zone: zone})
		require.NoError(t, err)
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		assert.Less(t, len(asked.Messages[0].Content)+len(asked.Messages[1].Content)+len(asked.Format), (8192-1000)*5/2)

		// Signs that JSON writes longer are counted as they are written.
		signs := household()
		signs.Lists = nil
		for i := range 200 {
			signs.Lists = append(signs.Lists, sentence.List{ID: int64(i + 1), Title: fmt.Sprintf("%03d %s", i, strings.Repeat("<", 110))})
		}
		_, err = sentence.Read(ctx, signs, sentence.Asked{Text: "x", Now: now, Zone: zone})
		require.NoError(t, err)
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		assert.Less(t, len(asked.Messages[0].Content)+len(asked.Messages[1].Content)+len(asked.Format), (8192-1000)*5/2)

		aitest.ContextSize(t, 32000)
		_, err = sentence.Read(ctx, many, sentence.Asked{Text: "x", Now: now, Zone: zone})
		require.NoError(t, err)
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		require.NoError(t, json.Unmarshal([]byte(asked.Messages[1].Content), &given))
		assert.Greater(t, len(given.Lists), small, "a model with more room is told more of them")
	})

	t.Run("a person with no labels and nobody to give tasks to is not asked for them", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, map[string]any{"title": "Alone"}) }
		})
		got, err := sentence.Read(ctx, &sentence.Known{}, sentence.Asked{Text: "alone", Now: now, Zone: zone})
		require.NoError(t, err)
		assert.Equal(t, &sentence.Preview{Title: "Alone", Timezone: "Europe/Berlin", Reminders: []int64{}, Assignees: []sentence.PreviewPerson{}, Labels: []sentence.PreviewLabel{}, LeftOut: []string{}}, got)
		var asked aitest.Asked
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		for _, field := range []string{`"list"`, `"labels"`, `"assignees"`} {
			assert.NotContains(t, string(asked.Format), field)
		}
	})

	t.Run("every field that holds is taken", func(t *testing.T) {
		got := read(t, "take the bins out every tuesday night at 8 in house for sam, urgent, errands, remind me an hour and a day before", map[string]any{
			"title": "  Take the   bins out ", "notes": " The green one this week. ", "list": "House",
			"due_date": "2026-12-22", "due_time": "20:00", "repeat": "rrule:freq=weekly;byday=tu",
			"reminders_minutes_before": []int{60, 1440, 60}, "assignees": []string{"sam", "sam"}, "priority": "P1", "labels": []string{"errands"},
		})
		assert.Equal(t, &sentence.Preview{
			Title: "Take the bins out", Notes: "The green one this week.", ListID: 2,
			DueDate: "2026-12-22", DueTime: "20:00", Timezone: "Europe/Berlin", Repeat: "FREQ=WEEKLY;BYDAY=TU",
			Reminders: []int64{3600, 86400},
			Assignees: []sentence.PreviewPerson{{ID: 2, Username: "sam", Name: "Sam Lee"}},
			Priority:  4,
			Labels:    []sentence.PreviewLabel{{ID: 1, Title: "errands"}},
			LeftOut:   []string{},
		}, got)
	})

	t.Run("the title", func(t *testing.T) {
		got := read(t, "  buy   oat milk ", nil)
		assert.Equal(t, "buy oat milk", got.Title, "without one from the model it is the sentence")
		assert.Equal(t, []string{sentence.FieldTitle}, got.LeftOut)
		got = read(t, "long", map[string]any{"title": strings.Repeat("é", 300)})
		assert.Equal(t, strings.Repeat("é", 250), got.Title)
	})

	t.Run("the list", func(t *testing.T) {
		got := read(t, "eggs in GROCERIES", map[string]any{"title": "Eggs", "list": "groceries"})
		assert.Equal(t, int64(3), got.ListID, "by its name, without minding capitals")
		assert.Empty(t, got.LeftOut)

		got = read(t, "buy oat milk", map[string]any{"title": "Buy oat milk", "list": "Groceries"})
		assert.Zero(t, got.ListID, "a list the sentence doesn't name is a guess")
		assert.Empty(t, got.LeftOut, "and nothing the person said is left out")

		// A name inside a longer word is not said.
		got = read(t, "finish the housework", map[string]any{"title": "Finish the housework", "list": "House"})
		assert.Zero(t, got.ListID, "a list's name inside another word is a guess too")
		assert.Empty(t, got.LeftOut)
		got = read(t, "paint the fence, house list", map[string]any{"title": "Paint the fence", "list": "House"})
		assert.Equal(t, int64(2), got.ListID)

		got = read(t, "eggs in the garage list", map[string]any{"title": "Eggs", "list": "Garage"})
		assert.Zero(t, got.ListID)
		assert.Equal(t, []string{sentence.FieldList}, got.LeftOut)
	})

	t.Run("a list whose name has no letters, and two lists of one name", func(t *testing.T) {
		known := household()
		known.Lists = append(known.Lists, sentence.List{ID: 5, Title: "🛒"}, sentence.List{ID: 6, Title: "groceries"})
		known.PeopleOf[6] = map[int64]bool{1: true}
		readIn := func(list int64, says string, fields map[string]any) *sentence.Preview {
			f.Set(func(f *aitest.Fake) {
				f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, answer(fields)) }
			})
			got, err := sentence.Read(ctx, known, sentence.Asked{Text: says, List: list, Now: now, Zone: zone})
			require.NoError(t, err)
			return got
		}
		// A name of signs is named when the sentence has it as it is, and a guess otherwise.
		assert.Zero(t, readIn(2, "buy oat milk", map[string]any{"title": "Buy oat milk", "list": "🛒"}).ListID)
		assert.Equal(t, int64(5), readIn(2, "oat milk in 🛒", map[string]any{"title": "Oat milk", "list": "🛒"}).ListID)

		// Two lists of one name: the first, unless the task goes to the other anyway.
		assert.Equal(t, int64(3), readIn(2, "eggs in groceries", map[string]any{"title": "Eggs", "list": "Groceries"}).ListID)
		got := readIn(6, "eggs in groceries for sam", map[string]any{"title": "Eggs", "list": "Groceries", "assignees": []string{"sam"}})
		assert.Equal(t, int64(6), got.ListID)
		// And who it can be given to is that list's.
		assert.Empty(t, got.Assignees)
		assert.Equal(t, []string{sentence.FieldAssignees}, got.LeftOut)

		// A list that wasn't asked about beforehand is asked when the task goes there.
		delete(known.PeopleOf, 3)
		var later []int64
		known.Later = func(list int64) (map[int64]bool, error) {
			later = append(later, list)
			return map[int64]bool{2: true}, nil
		}
		got = readIn(2, "eggs in groceries for sam and alex", map[string]any{"title": "Eggs", "list": "Groceries", "assignees": []string{"sam", "alex"}})
		assert.Equal(t, []sentence.PreviewPerson{{ID: 2, Username: "sam", Name: "Sam Lee"}}, got.Assignees)
		assert.Equal(t, []string{sentence.FieldAssignees}, got.LeftOut, "alex is none of that list's")
		assert.Equal(t, []int64{3}, later, "once, and only that list")
		// Nobody to give it to: nothing is asked.
		readIn(2, "eggs in groceries", map[string]any{"title": "Eggs", "list": "Groceries"})
		assert.Len(t, later, 1)

		// The people couldn't be read: that fails, and is no word about who the list is shared with.
		broken := errors.New("the database is away")
		known.Later = func(int64) (map[int64]bool, error) { return nil, broken }
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return aitest.JSON(t, answer(map[string]any{"title": "Eggs", "list": "Groceries", "assignees": []string{"sam"}}))
			}
		})
		_, err := sentence.Read(ctx, known, sentence.Asked{Text: "eggs in groceries for sam", List: 2, Now: now, Zone: zone})
		require.ErrorIs(t, err, broken)
	})

	t.Run("the day and the time", func(t *testing.T) {
		got := read(t, "x", map[string]any{"title": "X", "due_date": "2026-12-25"})
		assert.Equal(t, "2026-12-25", got.DueDate)
		assert.Empty(t, got.DueTime)

		got = read(t, "x", map[string]any{"title": "X", "due_time": "09:30:00"})
		assert.Equal(t, "2026-12-22", got.DueDate, "a time alone is today's")
		assert.Equal(t, "09:30", got.DueTime)

		for _, day := range []string{"2026-02-30", "tomorrow", "22.12.2026", "2015-12-22", "2040-01-01"} {
			got = read(t, "x", map[string]any{"title": "X", "due_date": day, "due_time": "08:00"})
			assert.Empty(t, got.DueDate, day)
			assert.Empty(t, got.DueTime, "not on another day than was said")
			assert.Equal(t, []string{sentence.FieldDueDate, sentence.FieldDueTime}, got.LeftOut, day)
		}
		for _, clock := range []string{"25:00", "8pm", "noon"} {
			got = read(t, "x", map[string]any{"title": "X", "due_date": "2026-12-25", "due_time": clock})
			assert.Equal(t, "2026-12-25", got.DueDate)
			assert.Empty(t, got.DueTime)
			assert.Equal(t, []string{sentence.FieldDueTime}, got.LeftOut, clock)
		}
	})

	t.Run("the repeat", func(t *testing.T) {
		got := read(t, "x", map[string]any{"title": "X", "repeat": "FREQ=WEEKLY;BYDAY=FR"})
		assert.Equal(t, "FREQ=WEEKLY;BYDAY=FR", got.Repeat)
		assert.Equal(t, "2026-12-25", got.DueDate, "without a day it is due on the rule's first day from today")

		got = read(t, "x", map[string]any{"title": "X", "repeat": "FREQ=MONTHLY;BYMONTHDAY=-1", "due_time": "18:00"})
		assert.Equal(t, "2026-12-31", got.DueDate, "a time said without a day is of the rule's first day too")
		assert.Equal(t, "18:00", got.DueTime)

		got = read(t, "x", map[string]any{"title": "X", "repeat": "FREQ=WEEKLY;BYDAY=TU", "due_date": "2026-12-23"})
		assert.Equal(t, "2026-12-29", got.DueDate, "a day that is none of the rule's gives way to the rule's next")
		assert.Equal(t, "FREQ=WEEKLY;BYDAY=TU", got.Repeat)
		assert.Empty(t, got.LeftOut)

		got = read(t, "x", map[string]any{"title": "X", "repeat": "FREQ=WEEKLY;INTERVAL=2", "due_date": "2026-12-23"})
		assert.Equal(t, "2026-12-23", got.DueDate, "a rule that names no day falls on the day said")

		// A rule that falls on no day at all is not asked for one: that would search the calendar to its end.
		begun := time.Now()
		got = read(t, "x", map[string]any{"title": "X", "repeat": "FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30"})
		assert.Empty(t, got.Repeat)
		assert.Empty(t, got.DueDate)
		assert.Equal(t, []string{sentence.FieldRepeat}, got.LeftOut)
		assert.Less(t, time.Since(begun), 5*time.Second)

		got = read(t, "x", map[string]any{"title": "X", "repeat": "FREQ=DAILY"})
		assert.Equal(t, "2026-12-22", got.DueDate)

		for _, rule := range []string{"every week", "FREQ=HOURLY", "FREQ=DAILY;BYHOUR=9", "FREQ=WEEKLY;DTSTART=20261222T000000Z", strings.Repeat("FREQ=DAILY;", 100)} {
			got = read(t, "x", map[string]any{"title": "X", "due_date": "2026-12-25", "repeat": rule})
			assert.Empty(t, got.Repeat, rule)
			assert.Equal(t, "2026-12-25", got.DueDate)
			assert.Equal(t, []string{sentence.FieldRepeat}, got.LeftOut, rule)

			got = read(t, "x", map[string]any{"title": "X", "repeat": rule})
			assert.Empty(t, got.Repeat, rule)
			assert.Empty(t, got.DueDate, rule)
			assert.Equal(t, []string{sentence.FieldRepeat}, got.LeftOut, rule)
		}
	})

	t.Run("the reminders", func(t *testing.T) {
		got := read(t, "x", map[string]any{"title": "X", "reminders_minutes_before": []int{60}})
		assert.Empty(t, got.Reminders, "there is nothing to count from without a day")
		assert.Equal(t, []string{sentence.FieldReminders}, got.LeftOut)

		got = read(t, "x", map[string]any{"title": "X", "due_date": "2026-12-25", "reminders_minutes_before": []int{0, -5, 600000, 10, 20, 30, 40, 50}})
		assert.Equal(t, []int64{0, 600, 1200, 1800, 2400}, got.Reminders, "the first five that hold")
		assert.Equal(t, []string{sentence.FieldReminders}, got.LeftOut)
	})

	t.Run("the people", func(t *testing.T) {
		got := read(t, "x for sam in work", map[string]any{"title": "X", "list": "Work", "assignees": []string{"sam", "alex"}})
		assert.Equal(t, []sentence.PreviewPerson{{ID: 1, Username: "alex", Name: "Alex Rivera"}}, got.Assignees, "only who the tasks of the list named can be given to")
		assert.Equal(t, []string{sentence.FieldAssignees}, got.LeftOut)

		got = read(t, "x for kim", map[string]any{"title": "X", "assignees": []string{"kim", "SAM"}})
		assert.Equal(t, []sentence.PreviewPerson{{ID: 2, Username: "sam", Name: "Sam Lee"}}, got.Assignees, "in the list it would go to")
		assert.Equal(t, []string{sentence.FieldAssignees}, got.LeftOut)

		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return aitest.JSON(t, answer(map[string]any{"title": "X", "assignees": []string{"sam"}}))
			}
		})
		got, err := sentence.Read(ctx, household(), sentence.Asked{Text: "x for sam", Now: now, Zone: zone})
		require.NoError(t, err)
		assert.Empty(t, got.Assignees, "without a list there is nobody it can be given to")
		assert.Equal(t, []string{sentence.FieldAssignees}, got.LeftOut)
	})

	t.Run("the priority and the labels", func(t *testing.T) {
		for said, want := range map[string]int64{"p1": 4, "p2": 3, "p3": 2, "": 0, "p4": 0, "urgent": 0} {
			assert.Equal(t, want, read(t, "x", map[string]any{"title": "X", "priority": said}).Priority, said)
		}
		got := read(t, "x", map[string]any{"title": "X", "labels": []string{"Phone", "phone", "chores"}})
		assert.Equal(t, []sentence.PreviewLabel{{ID: 2, Title: "phone"}}, got.Labels)
		assert.Equal(t, []string{sentence.FieldLabels}, got.LeftOut)
	})

	t.Run("the days are the person's own: where they are it is already tomorrow", func(t *testing.T) {
		auckland, err := time.LoadLocation("Pacific/Auckland")
		require.NoError(t, err)
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message {
				return aitest.JSON(t, answer(map[string]any{"title": "X", "due_time": "07:00"}))
			}
		})
		got, err := sentence.Read(ctx, household(), sentence.Asked{Text: "x at 7", Now: now, Zone: auckland})
		require.NoError(t, err)
		assert.Equal(t, "2026-12-23", got.DueDate)
		assert.Equal(t, "Pacific/Auckland", got.Timezone)
		var asked aitest.Asked
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		assert.Contains(t, asked.Messages[0].Content, "It is now Wednesday 2026-12-23, 02:05.")
	})

	t.Run("nothing to read, and too much", func(t *testing.T) {
		before := f.Questions()
		for _, says := range []string{"", "  \n ", strings.Repeat("x", 1001)} {
			_, err := sentence.Read(ctx, household(), sentence.Asked{Text: says, Now: now, Zone: zone})
			require.ErrorAs(t, err, new(*sentence.ErrNoSentence))
		}
		assert.Equal(t, before, f.Questions())
	})

	t.Run("a model that answers something else, or not at all", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.Text("Sure! Here is your task.") }
		})
		_, err := sentence.Read(ctx, household(), sentence.Asked{Text: "x", Now: now, Zone: zone})
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
		f.Set(func(f *aitest.Fake) { f.Status = http.StatusBadGateway })
		_, err = sentence.Read(ctx, household(), sentence.Asked{Text: "x", Now: now, Zone: zone})
		require.ErrorAs(t, err, new(*ai.ErrUnavailable))
	})
}
