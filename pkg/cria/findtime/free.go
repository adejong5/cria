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

package findtime

import (
	"context"
	"slices"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"
)

// FreeAsked is whose free time is asked for, when and where, and what
// kind of time is wanted.
type FreeAsked struct {
	User *user.User
	Now  time.Time
	Zone *time.Location
	// From and To are the stretch to look in. A zero From is soon, and a
	// zero To a week after that. Nothing is looked for in what is past, or
	// further ahead than times are found for tasks.
	From, To time.Time
	// Minutes is the least a free time is long, or 0 for DefaultMinutes.
	Minutes int
	// Earliest and Latest are the hours of the day times are wanted in,
	// as minutes after midnight: daylight, say. A Latest of 0 is the
	// day's end, so both 0 is the whole day.
	Earliest, Latest int
}

// Stretch is a time someone is free, from Start up to End.
type Stretch struct {
	Start, End time.Time
}

// Free is when someone is free.
type Free struct {
	// Stretches are the free times of the length asked for or longer, in order.
	Stretches []Stretch
	// From and To are the stretch that was looked in, and Minutes the
	// least a time in it is long.
	From, To time.Time
	Minutes  int
	// CalendarSeen is false when the person's Google calendars couldn't be
	// looked at: none is linked, or Google didn't answer.
	CalendarSeen bool
}

// Check fills in what was left out (the length, the place, the day's end)
// and says whether there is such a time: it fails with ErrInvalidLength
// for a length no task is planned for, and for one that doesn't fit in
// the hours of the day that are asked for. FreeOf checks too: this is for
// who wants to know before anything is counted or read.
func (asked *FreeAsked) Check() error {
	var err error
	if asked.Minutes, asked.Zone, err = filled(asked.Minutes, asked.Zone); err != nil {
		return err
	}
	if asked.Latest == 0 {
		asked.Latest = 24 * 60
	}
	if asked.Earliest < 0 || asked.Latest > 24*60 || asked.Latest-asked.Earliest < asked.Minutes {
		return &ErrInvalidLength{}
	}
	return nil
}

// FreeOf is when a person is free themselves: by their own calendars,
// the tasks they have planned and the hours they keep free of tasks.
// Nothing of anyone else is looked at. It counts as having a time found
// (ErrTooOften): each asking reads the person's calendars.
func FreeOf(ctx context.Context, asked FreeAsked) (*Free, error) {
	if err := asked.Check(); err != nil {
		return nil, err
	}
	length := time.Duration(asked.Minutes) * time.Minute
	from, to, _ := window(asked.Now, asked.Zone, time.Time{}, asked.Zone, false, length)
	latest := from.Add(maxHorizon)
	if asked.From.After(from) {
		// A week from where it starts, as when it starts now.
		from, to = asked.From, asked.From.Add(horizon)
	}
	if !asked.To.IsZero() {
		to = asked.To
	}
	if to.After(latest) {
		to = latest
	}
	// Late in a day, the last day asked for can be over before the first
	// time could start: nothing is looked at, from then to then.
	if to.Before(from) {
		to = from
	}
	out := &Free{Stretches: []Stretch{}, From: from, To: to, Minutes: asked.Minutes, CalendarSeen: true}
	if to.Sub(from) < length {
		return out, nil
	}
	if tooOften(asked.User.ID, asked.Now) {
		return nil, &ErrTooOften{}
	}

	s := db.NewReadSession()
	hours, err := HoursOf(s, asked.User.ID)
	var planned []span
	if err == nil {
		planned, err = plannedTasks(s, []int64{asked.User.ID}, 0, from, to)
	}
	s.Close()
	if err != nil {
		return nil, err
	}
	taken, seen, err := calendar(ctx, asked.User, 0, from, to)
	if err != nil {
		return nil, err
	}
	out.CalendarSeen = seen
	taken = append(taken, planned...)
	taken = append(taken, hours.taken(from, to, asked.Zone)...)
	taken = append(taken, outside(asked.Earliest, asked.Latest, from, to, asked.Zone)...)
	for _, each := range gaps(taken, from, to, length) {
		out.Stretches = append(out.Stretches, Stretch{Start: each.start, End: each.end})
	}
	return out, nil
}

// outside are the stretches between from and to that are not within the
// hours of the day from earliest to latest, in minutes after midnight in
// zone. Nothing is outside the whole day.
func outside(earliest, latest int, from, to time.Time, zone *time.Location) []span {
	if earliest == 0 && latest == 24*60 {
		return nil
	}
	var out []span
	first := from.In(zone)
	for day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, zone); day.Before(to); day = day.AddDate(0, 0, 1) {
		// By the wall clock of the day, as a person's hours are.
		at := func(minutes int) time.Time {
			return time.Date(day.Year(), day.Month(), day.Day(), minutes/60, minutes%60, 0, 0, zone)
		}
		out = append(out, span{day, at(earliest)}, span{at(latest), day.AddDate(0, 0, 1)})
	}
	return out
}

// gaps are the stretches between from and to, of a length or longer,
// that nothing taken reaches into.
func gaps(taken []span, from, to time.Time, length time.Duration) []span {
	slices.SortFunc(taken, func(a, b span) int { return a.start.Compare(b.start) })
	var out []span
	// until is where everything that started so far is over.
	until := from
	for _, each := range taken {
		if !each.start.Before(to) {
			break
		}
		if each.start.Sub(until) >= length {
			out = append(out, span{until, each.start})
		}
		if each.end.After(until) {
			until = each.end
		}
	}
	if to.Sub(until) >= length {
		out = append(out, span{until, to})
	}
	return out
}
