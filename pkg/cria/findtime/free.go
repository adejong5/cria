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

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/cria/findtime/internal/often"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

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
	// Only those are looked at who share their time with who asks (see
	// Hours.SharedWith) and whom that person could give a task to: the
	// rest are said in Free.NotShared.
	With []string
}

// Stretch is a time someone is free, from Start up to End.
type Stretch struct {
	Start, End time.Time
}

// Free is when someone is free.
type Free struct {
	// Stretches are the free times of the length asked for or longer, in
	// order. Where someone else's time was looked at they are a few times
	// of that length and no more, and More says that there are others.
	Stretches []Stretch
	More      bool
	// Picked says that someone else's time was looked at, and so that the
	// stretches are those few times.
	Picked bool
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
	// NotShared are the names of the others of whom nothing was looked at:
	// they don't share their time with who asks, have no list with that
	// person that a task could be given to them in, or are nobody's name.
	// Which of those is not said.
	NotShared []string
}

// Check fills in what was left out (the length, the place, the day's end)
// and says whether there is such a time: it fails with ErrInvalidLength
// for a length no task is planned for, and for one that doesn't fit in
// the hours of the day that are asked for, and with ErrTooManyPeople for
// more people than calendars are read of, and with ErrNarrowHours for
// hours of the day named with others. FreeOf checks too: this is for
// who wants to know before anything is counted or read.
func (asked *FreeAsked) Check() error {
	if len(asked.others()) >= MaxPeople {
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
	// With others, who asks doesn't say where in a day the looking starts
	// or ends: moved along a day little by little, the first time that is
	// free would say when someone is not. Whole days, or the hours taken
	// to be light, and days from their beginning to their end. That holds
	// for anyone named, whether their time is looked at or not.
	if len(asked.others()) > 0 {
		whole := asked.Earliest == 0 && asked.Latest == 24*60
		if light := asked.Earliest == LightFrom && asked.Latest == LightTo; !whole && !light {
			return &ErrNarrowHours{}
		}
		if !asked.From.IsZero() {
			from := asked.From.In(asked.Zone)
			asked.From = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, asked.Zone)
		}
		if !asked.To.IsZero() {
			// To the end of the day its last moment is in.
			to := asked.To.Add(-time.Nanosecond).In(asked.Zone)
			asked.To = time.Date(to.Year(), to.Month(), to.Day()+1, 0, 0, 0, 0, asked.Zone)
		}
	}
	return nil
}

// LightFrom and LightTo are the hours of the day taken to be light, as
// minutes after midnight, for something that needs daylight: the server
// knows neither where a person is nor the time of year, and these are
// light in winter in most places people live.
const (
	LightFrom = 9 * 60
	LightTo   = 16 * 60
)

// others are the names of the others a time is asked for with, as they
// were asked for and each once, without the name of who asks. A name in
// other capitals is the same name, by its first spelling, whether it is
// someone's or not: what is said of a name must not tell whether it is.
// Where a database has two accounts that differ in capitals alone, only
// the one that is named first can be asked for.
func (asked *FreeAsked) others() []string {
	var names []string
	for _, name := range asked.With {
		name = strings.TrimSpace(name)
		if name == "" || strings.EqualFold(name, asked.User.Username) || slices.ContainsFunc(names, func(had string) bool { return strings.EqualFold(had, name) }) {
			continue
		}
		names = append(names, name)
	}
	return names
}

// FreeOf is when a person is free: by their own calendars, the tasks
// they have planned and the hours they keep free of tasks. With others,
// it is when all of them are: the same is looked at for each of them who
// shares their time with who asks and could be given a task by that
// person, and nothing of anyone else. It counts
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
	// No time is looked for, and nobody is looked at: From and To say so.
	// Of nobody it is said that they weren't looked at for who they are.
	if to.Sub(from) < length {
		return out, nil
	}
	if often.Asked(asked.User.ID, asked.Now) {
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
		planned, err = plannedTasks(s, append([]int64{asked.User.ID}, idsOf(others.sharing)...), 0, from, to)
	}
	s.Close()
	if err != nil {
		return nil, err
	}
	bindAll(others.met, others.asker)
	out.NotShared = others.notShared

	// Who asks first, then the others.
	taken, missing, err := calendars(ctx, append([]*user.User{asked.User}, others.sharing...), 0, from, to)
	if err != nil {
		return nil, err
	}
	for _, person := range missing {
		if person.ID == asked.User.ID {
			out.CalendarSeen = false
		} else {
			out.CalendarsMissing = append(out.CalendarsMissing, person.Username)
		}
	}
	slices.Sort(out.CalendarsMissing)
	taken = append(taken, planned...)
	taken = append(taken, hours.taken(from, to, asked.Zone)...)
	for _, theirs := range others.hours {
		taken = append(taken, theirs.taken(from, to, asked.Zone)...)
	}
	taken = append(taken, outside(asked.Earliest, asked.Latest, from, to, asked.Zone)...)
	var found []span
	// Someone else's time was looked at: what they agreed to is that a
	// time is found, not that their days are read off. So a few times of
	// the length are given, as for a task, and not every stretch that is
	// free, from which who asks could tell when the others are not.
	if len(others.sharing) > 0 {
		// More: of the times of other mornings, afternoons and evenings, not of the half hours beside these.
		offered := offer(free(taken, from, to, length), asked.Zone)
		found = few(offered, asked.Zone)
		out.More, out.Picked = len(offered) > len(found), true
	} else {
		found = gaps(taken, from, to, length)
	}
	for _, each := range found {
		out.Stretches = append(out.Stretches, Stretch{Start: each.start, End: each.end})
	}
	return out, nil
}

// few are the times given of those offered when someone else's time was
// looked at: as many as a task has picked for it, of different days where
// there are that many days, in order.
func few(offered []span, zone *time.Location) []span {
	day := func(of span) string { return of.start.In(zone).Format(time.DateOnly) }
	var out []span
	days := map[string]bool{}
	for _, each := range offered {
		if len(out) < maxPicks && !days[day(each)] {
			days[day(each)] = true
			out = append(out, each)
		}
	}
	for _, each := range offered {
		if len(out) < maxPicks && !slices.Contains(out, each) {
			out = append(out, each)
		}
	}
	slices.SortFunc(out, func(a, b span) int { return a.start.Compare(b.start) })
	return out
}

// company are the others a time is to be free for.
type company struct {
	// Those of them who are someone, by whether their time is looked at.
	sorted
	// notShared are the names, as asked for, of those nothing is looked
	// at of: the private ones, and the names that are nobody's.
	notShared []string
	// asker is who asks, as the database has them.
	asker *user.User
}

// companyOf reads who else a time is asked for, and whose time of them
// is looked at: those who share their time with who asks, and whom that
// person could give a task to. That is what someone agrees to who shares
// their time: a time found for a task that is given to them. A name is a
// username as it is written, or in small letters: the way a model writes
// one that begins a sentence. Someone whose time isn't looked at, and a
// name that is nobody's, are told apart by nothing: both sleep when most
// people do, and that is all.
func companyOf(s *xorm.Session, asked FreeAsked) (*company, error) {
	out := &company{notShared: []string{}}
	names := asked.others()
	if len(names) == 0 {
		return out, nil
	}
	tried := make([]string, 0, 2*len(names))
	for _, name := range names {
		tried = append(tried, name, strings.ToLower(name))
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
	byName := make(map[string]*user.User, len(found))
	for _, person := range found {
		byName[person.Username] = person
	}
	// whose is the account a name is of: as it is written, or else in small letters.
	whose := func(name string) *user.User {
		if person := byName[name]; person != nil {
			return person
		}
		return byName[strings.ToLower(name)]
	}
	// No two names are one account's: they differ in more than capitals
	// (others), and an account has its name as it is written or in small
	// letters. Who asks is there already. Their name is left out before,
	// by the name they signed in with: the account's can be a newer one.
	var people []*user.User
	for _, name := range names {
		if person := whose(name); person != nil && person.ID != asker.ID {
			people = append(people, person)
		}
	}
	// Nobody's hours are asked for when no name is anyone's.
	var saved map[int64]*Hours
	if len(people) > 0 {
		if saved, err = hoursOfAll(s, idsOf(people)); err != nil {
			return nil, err
		}
	}
	of, err := sortPeople(people, saved, asker, givenTasksBy(s, asker))
	if err != nil {
		return nil, err
	}
	out.sharing, out.private, out.met = of.sharing, of.private, of.met
	// By the names as they were asked for, in that order: how an account
	// writes its name is not said of one that nothing is looked at of.
	nobody := false
	for _, name := range names {
		person := whose(name)
		if person == nil {
			nobody = true
		}
		if person == nil || slices.Contains(of.private, person) {
			out.notShared = append(out.notShared, name)
		}
	}
	// A name that is nobody's keeps the hours most people do, as someone private does.
	if nobody {
		out.hours = append(out.hours, DefaultHours())
	}
	out.hours = append(out.hours, of.hours...)
	return out, nil
}

// listsRead is how many of the lists of who asks are read to say whether
// someone could be given a task by them.
const listsRead = 200

// givenTasksBy says of someone whether who asks could give them a task:
// whether that person can see one of the lists who asks can add tasks to.
// That is asked of the one check there is of what a person can see, once
// for each person who shares their time, who are few. Of the lists of who
// asks no more are read than listsRead: who has more may be said no of,
// and nothing of the other's is looked at then.
func givenTasksBy(s *xorm.Session, asker *user.User) func(*user.User) (bool, error) {
	// Read when the first person is asked about: most questions name nobody who shares.
	var writable []int64
	read := false
	return func(person *user.User) (bool, error) {
		if !read {
			lists, _, total, err := cria.ListsToAddTo(s, asker, listsRead)
			if err != nil {
				return false, err
			}
			if total > listsRead {
				log.Debugf("[Cria AI] User %d has %d lists: whether someone can be given a task by them is said by the first %d", asker.ID, total, listsRead)
			}
			writable = idsOfLists(lists)
			read = true
		}
		if len(writable) == 0 {
			return false, nil
		}
		seen, err := models.CriaReadableProjects(s, person, writable)
		if err != nil {
			return false, fmt.Errorf("the lists user %d has with user %d: %w", person.ID, asker.ID, err)
		}
		for _, can := range seen {
			if can {
				return true, nil
			}
		}
		return false, nil
	}
}

// idsOfLists are the ids of lists.
func idsOfLists(lists []*models.Project) []int64 {
	out := make([]int64, 0, len(lists))
	for _, list := range lists {
		out = append(out, list.ID)
	}
	return out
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
