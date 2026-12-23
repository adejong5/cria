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
	"fmt"
	"slices"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/user"

	"golang.org/x/sync/errgroup"
	"xorm.io/xorm"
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
	// With are the usernames of others the time is to be free for too.
	// Only those who share their time with who asks are looked at (see
	// Hours.SharedWith): the rest are said in Free.NotShared.
	With []string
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
	// CalendarsMissing are the usernames of the others whose Google
	// calendars couldn't be looked at. Their planned tasks and hours count.
	CalendarsMissing []string
	// NotShared are the names of the others of whom nothing was looked at,
	// as they were asked for: they don't share their time with who asks,
	// or are nobody's name. Which of the two is not said.
	NotShared []string
}

// Check fills in what was left out (the length, the place, the day's end)
// and says whether there is such a time: it fails with ErrInvalidLength
// for a length no task is planned for, and for one that doesn't fit in
// the hours of the day that are asked for, and with ErrTooManyPeople for
// more people than calendars are read of. FreeOf checks too: this is for
// who wants to know before anything is counted or read.
func (asked *FreeAsked) Check() error {
	if len(asked.With) >= MaxPeople {
		return &ErrTooManyPeople{}
	}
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

// FreeOf is when a person is free: by their own calendars, the tasks
// they have planned and the hours they keep free of tasks. With others,
// it is when all of them are: the same is looked at for each of them who
// shares their time with who asks, and nothing of anyone else. It counts
// as having a time found (ErrTooOften): each asking reads calendars, and
// asking again and again would map out what someone's days are like.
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
	out := &Free{Stretches: []Stretch{}, From: from, To: to, Minutes: asked.Minutes, CalendarSeen: true, CalendarsMissing: []string{}, NotShared: []string{}}
	if to.Sub(from) < length {
		return out, nil
	}
	if tooOften(asked.User.ID, asked.Now) {
		return nil, &ErrTooOften{}
	}

	s := db.NewReadSession()
	hours, err := HoursOf(s, asked.User.ID)
	var others *company
	if err == nil {
		others, err = companyOf(s, asked)
	}
	var planned []span
	if err == nil {
		planned, err = plannedTasks(s, append([]int64{asked.User.ID}, others.ids()...), 0, from, to)
	}
	s.Close()
	if err != nil {
		return nil, err
	}
	for _, owner := range others.met {
		// Tied when it can be: one that couldn't be is tied the next time its person asks.
		if err := bind(owner, others.asker); err != nil {
			log.Errorf("[Cria AI] A name couldn't be tied to its account: %s", err)
		}
	}
	out.NotShared = others.notShared

	// Who asks first, then the others: a few people's calendars at a time, each a call to Google.
	people := append([]*user.User{asked.User}, others.people...)
	read := make([][]span, len(people))
	seen := make([]bool, len(people))
	reads, readCtx := errgroup.WithContext(ctx)
	reads.SetLimit(atOnce)
	for i, person := range people {
		reads.Go(func() (err error) {
			read[i], seen[i], err = calendar(readCtx, person, 0, from, to)
			return err
		})
	}
	if err = reads.Wait(); err != nil {
		return nil, err
	}
	out.CalendarSeen = seen[0]
	taken := planned
	for i, person := range people {
		taken = append(taken, read[i]...)
		if i > 0 && !seen[i] {
			out.CalendarsMissing = append(out.CalendarsMissing, person.Username)
		}
	}
	taken = append(taken, hours.taken(from, to, asked.Zone)...)
	for _, theirs := range others.hours {
		taken = append(taken, theirs.taken(from, to, asked.Zone)...)
	}
	taken = append(taken, outside(asked.Earliest, asked.Latest, from, to, asked.Zone)...)
	for _, each := range gaps(taken, from, to, length) {
		out.Stretches = append(out.Stretches, Stretch{Start: each.start, End: each.end})
	}
	return out, nil
}

// company are the others a time is to be free for.
type company struct {
	// people are those who share their time with who asks, and hours the
	// hours of everyone asked for: of the rest, the hours most people keep.
	people []*user.User
	hours  []*Hours
	// notShared are the names, as asked for, of those nothing is looked at of.
	notShared []string
	// asker is who asks, as the database has them, and met those who share
	// their time with the asker's name and are asked for the first time by
	// someone with it (see bind).
	asker *user.User
	met   []int64
}

// ids are the ids of those whose time is looked at.
func (c *company) ids() []int64 {
	out := make([]int64, 0, len(c.people))
	for _, person := range c.people {
		out = append(out, person.ID)
	}
	return out
}

// companyOf reads who else a time is asked for, and which of them share
// their time with who asks. A name is a username as it is written, or in
// small letters: the way a model writes one that begins a sentence. Someone
// who doesn't share, and a name that is nobody's, are told apart by
// nothing: both sleep when most people do, and that is all.
func companyOf(s *xorm.Session, asked FreeAsked) (*company, error) {
	out := &company{notShared: []string{}}
	var names, tried []string
	for _, name := range asked.With {
		name = strings.TrimSpace(name)
		if name == "" || name == asked.User.Username || slices.Contains(names, name) {
			continue
		}
		names = append(names, name)
		tried = append(tried, name, strings.ToLower(name))
	}
	if len(names) == 0 {
		return out, nil
	}
	asker, err := user.GetUserByID(s, asked.User.ID)
	if err != nil {
		return nil, fmt.Errorf("user %d: %w", asked.User.ID, err)
	}
	out.asker = asker
	found, err := user.GetUsersByUsername(s, tried, false)
	if err != nil {
		return nil, fmt.Errorf("the people a time is asked for with: %w", err)
	}
	named := make(map[string]*user.User, len(found))
	ids := make([]int64, 0, len(found))
	for _, person := range found {
		named[person.Username] = person
		ids = append(ids, person.ID)
	}
	saved, err := hoursOfAll(s, ids)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		person := named[name]
		if person == nil {
			person = named[strings.ToLower(name)]
		}
		// Who asks, and someone named twice, are there already.
		if person != nil && (person.ID == asker.ID || slices.Contains(out.people, person)) {
			continue
		}
		var hours *Hours
		shares, first := false, false
		if person != nil {
			if hours = saved[person.ID]; hours != nil {
				shares, first = hours.sharesWith(asker)
			}
		}
		if first {
			out.met = append(out.met, person.ID)
		}
		if !shares {
			out.notShared = append(out.notShared, name)
			hours = DefaultHours()
		} else {
			out.people = append(out.people, person)
		}
		out.hours = append(out.hours, hours)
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
