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
		assert.Len(t, schema.Required, 11)
	})

	t.Run("a person with no labels and nobody to give tasks to is not asked for them", func(t *testing.T) {
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, map[string]any{"title": "Alone"}) }
		})
		got, err := sentence.Read(ctx, &sentence.Known{}, sentence.Asked{Text: "alone", Now: now, Zone: zone})
		require.NoError(t, err)
		assert.Equal(t, &sentence.Preview{Title: "Alone", MoreTitles: []string{}, Timezone: "Europe/Berlin", Reminders: []int64{}, Assignees: []sentence.PreviewPerson{}, Labels: []sentence.PreviewLabel{}, LeftOut: []string{}}, got)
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
			Title: "Take the bins out", MoreTitles: []string{}, Notes: "The green one this week.", ListID: 2,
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

	t.Run("the further tasks", func(t *testing.T) {
		got := read(t, "add eggs, flour and kitchen roll to the list", map[string]any{"title": "Eggs", "more_titles": []string{" Flour ", "Kitchen   roll"}})
		assert.Equal(t, "Eggs", got.Title)
		assert.Equal(t, []string{"Flour", "Kitchen roll"}, got.MoreTitles)
		assert.Empty(t, got.LeftOut)

		got = read(t, "eggs eggs flour", map[string]any{"title": "Eggs", "more_titles": []string{"eggs", "", "Flour", "FLOUR", strings.Repeat("é", 300)}})
		assert.Equal(t, []string{"Flour", strings.Repeat("é", 250)}, got.MoreTitles, "each once, none empty, none longer than a title")

		many := make([]string, 30)
		for i := range many {
			many[i] = fmt.Sprintf("Thing %d", i)
		}
		got = read(t, "a lot", map[string]any{"title": "First", "more_titles": many})
		assert.Equal(t, many[:sentence.MaxMore], got.MoreTitles)
		assert.Equal(t, []string{sentence.FieldMoreTitles}, got.LeftOut)

		got = read(t, "no title", map[string]any{"title": "", "more_titles": []string{"Flour"}})
		assert.Equal(t, "no title", got.Title)
		assert.Empty(t, got.MoreTitles, "the sentence is the title, and has them in it")
		assert.Equal(t, []string{sentence.FieldTitle, sentence.FieldMoreTitles}, got.LeftOut)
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

// TestReadFits is of someone with very many lists, labels and people of
// long names: what the model is told of them leaves it its context.
func TestReadFits(t *testing.T) {
	ctx := context.Background()
	now, zone := tuesday(t)
	f := aitest.Start(t)
	aitest.ContextSize(t, 0)
	// What a context of the usual size holds, with room for the answer.
	const holds = (8192 - 1000) * 5 / 2

	type given struct {
		Lists  []string `json:"lists"`
		Labels []string `json:"labels"`
		People []struct {
			Username string `json:"username"`
		} `json:"people"`
	}
	// read has the model say the fields for a sentence, and returns what
	// was read, what the model was given, and how much it was told in all.
	read := func(t *testing.T, known *sentence.Known, list int64, says string, fields map[string]any) (*sentence.Preview, given, int) {
		t.Helper()
		f.Set(func(f *aitest.Fake) {
			f.Answer = func(aitest.Asked) ai.Message { return aitest.JSON(t, answer(fields)) }
		})
		got, err := sentence.Read(ctx, known, sentence.Asked{Text: says, List: list, Now: now, Zone: zone})
		require.NoError(t, err)
		var asked aitest.Asked
		f.Set(func(f *aitest.Fake) { asked = f.Asked[len(f.Asked)-1] })
		var was given
		require.NoError(t, json.Unmarshal([]byte(asked.Messages[1].Content), &was))
		return got, was, len(asked.Messages[0].Content) + len(asked.Messages[1].Content) + len(asked.Format)
	}
	// many has two hundred lists and labels and sixty people.
	many := func() *sentence.Known {
		known := household()
		known.Lists, known.Labels, known.People = nil, nil, nil
		for i := range 200 {
			known.Lists = append(known.Lists, sentence.List{ID: int64(i + 1), Title: fmt.Sprintf("%03d %s", i, strings.Repeat("a", 240))})
			known.Labels = append(known.Labels, sentence.PreviewLabel{ID: int64(i + 1), Title: fmt.Sprintf("%03d %s", i, strings.Repeat("o", 240))})
		}
		for i := range 60 {
			known.People = append(known.People, sentence.PreviewPerson{ID: int64(i + 1), Username: fmt.Sprintf("user%03d", i), Name: strings.Repeat("n", 200)})
		}
		return known
	}
	firstList, firstLabel := "000 "+strings.Repeat("a", 116), "000 "+strings.Repeat("o", 116)
	// alike has two lists and two labels that are the same as far as they are told.
	long := strings.Repeat("b", 119) + " "
	alike := func() *sentence.Known {
		known := household()
		known.Lists = append(known.Lists, sentence.List{ID: 7, Title: long + "one"}, sentence.List{ID: 8, Title: long + "two"})
		known.Labels = append(known.Labels, sentence.PreviewLabel{ID: 8, Title: long + "one"}, sentence.PreviewLabel{ID: 9, Title: long + "two"})
		return known
	}

	t.Run("the first of them are told, cut, and it all fits", func(t *testing.T) {
		known := many()
		_, was, told := read(t, known, 0, "x", nil)
		assert.Less(t, told, holds)
		assert.NotEmpty(t, was.Lists)
		assert.Less(t, len(was.Lists), 200)
		assert.Equal(t, firstList, was.Lists[0])
		assert.NotEmpty(t, was.Labels)
		assert.NotEmpty(t, was.People)
		assert.Len(t, known.Lists, 200, "what the person has is left as it is")
		assert.Len(t, known.Lists[0].Title, 244)
	})

	t.Run("a model with more room is told more of them", func(t *testing.T) {
		_, small, _ := read(t, many(), 0, "x", nil)
		aitest.ContextSize(t, 32000)
		defer aitest.ContextSize(t, 0)
		_, large, _ := read(t, many(), 0, "x", nil)
		assert.Greater(t, len(large.Lists), len(small.Lists))
	})

	t.Run("a list and a label are found by their cut names, and given back whole", func(t *testing.T) {
		known := many()
		got, _, _ := read(t, known, 0, "x in "+known.Lists[0].Title, map[string]any{"title": "X", "list": firstList, "labels": []string{firstLabel}})
		assert.Equal(t, int64(1), got.ListID)
		require.Len(t, got.Labels, 1)
		assert.Equal(t, known.Labels[0], got.Labels[0])
		assert.Empty(t, got.LeftOut)
	})

	t.Run("what the sentence says is told before the rest", func(t *testing.T) {
		known := many()
		_, was, _ := read(t, known, 199, "x in "+known.Lists[199].Title+" for user059, label "+known.Labels[199].Title, nil)
		// The list the task goes to anyway, and the one that is said.
		assert.Equal(t, []string{"198 " + strings.Repeat("a", 116), "199 " + strings.Repeat("a", 116), firstList}, was.Lists[:3])
		assert.Equal(t, "199 "+strings.Repeat("o", 116), was.Labels[0])
		assert.Equal(t, "user059", was.People[0].Username)
	})

	t.Run("a name cut at a space is told without it, and found", func(t *testing.T) {
		got, was, _ := read(t, alike(), 2, "x in "+long+"two", map[string]any{"title": "X", "list": strings.Repeat("b", 119)})
		assert.Contains(t, was.Lists, strings.Repeat("b", 119))
		assert.Equal(t, int64(8), got.ListID)
		assert.Empty(t, got.LeftOut)
	})

	t.Run("of two lists alike as told, the one said whole, also before the one the task goes to", func(t *testing.T) {
		got, _, _ := read(t, alike(), 7, "x in "+long+"two", map[string]any{"title": "X", "list": strings.Repeat("b", 119)})
		assert.Equal(t, int64(8), got.ListID)
	})

	t.Run("of two labels alike as told, the one said whole", func(t *testing.T) {
		got, _, _ := read(t, alike(), 2, "x, label "+long+"two", map[string]any{"title": "X", "labels": []string{strings.Repeat("b", 119)}})
		require.Len(t, got.Labels, 1)
		assert.Equal(t, int64(9), got.Labels[0].ID)
	})

	t.Run("signs that JSON writes longer are counted as written, in names and in the sentence", func(t *testing.T) {
		_, _, told := read(t, many(), 0, strings.Repeat("<", 1000), nil)
		assert.Less(t, told, holds)
		signs := household()
		signs.Lists = nil
		for i := range 200 {
			signs.Lists = append(signs.Lists, sentence.List{ID: int64(i + 1), Title: fmt.Sprintf("%03d %s", i, strings.Repeat("<", 110))})
		}
		_, _, told = read(t, signs, 0, "x", nil)
		assert.Less(t, told, holds)
	})
}
