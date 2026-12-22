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

package google

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime/debug"
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

// MaxEventRangeWeeks is the longest stretch of time events are read for, in
// weeks: a week view with room, not a year.
const MaxEventRangeWeeks = 6

// MaxEventRange is MaxEventRangeWeeks as a duration.
const MaxEventRange = MaxEventRangeWeeks * 7 * 24 * time.Hour

// How long one read of a range may take at Google, all calendars together.
// What isn't read by then is reported as failed.
const eventsReadTime = 45 * time.Second

// How many reads of events one user may have running at Google at once. A
// week view asks for a few ranges; more than that waits its turn at the
// client.
const maxReadsPerUser = 4

// MaxReadsPerMinute is how many reads of events one user may start at
// Google in a minute. Answers from memory don't count. A week view asks for
// a few ranges and moves a week at a time; someone asking for range after
// range would use up the quota at Google that all users share.
const MaxReadsPerMinute = 30

// readsPerMinute is MaxReadsPerMinute; a variable for tests.
var readsPerMinute = MaxReadsPerMinute

// MaxKeptBudgets is how many users' read budgets are kept in memory at
// once: those of users who read in about the last minute. A budget is a few
// dozen bytes. When it is reached and none can go, a user without one is
// refused until one can.
const MaxKeptBudgets = 100000

// MaxKeptLists is how many users' calendar lists are kept in memory at
// once. When it is reached and none has run out, a new one is not kept.
const MaxKeptLists = 1024

// maxKeptBudgets and maxKeptLists are the limits above; variables for
// tests.
var (
	maxKeptBudgets = MaxKeptBudgets
	maxKeptLists   = MaxKeptLists
)

// How long at least between two looks through all budgets, or all lists,
// for ones that can go: a full map is not looked through for every request.
const sweepEvery = time.Second

// readEventsFn is readEvents; a variable for tests.
var readEventsFn = readEvents

// The longest calendar list that is kept in memory between reads.
const maxCachedListCalendars = 250

// How many of a user's calendars are read at Google at once.
const calendarsAtOnce = 4

// How many ranges are kept in memory for one user.
const maxCachedRangesPerUser = 24

// MaxEvents is how many events one answer holds, over all calendars. The
// latest ones beyond it are left out, and their calendars reported.
const MaxEvents = 10000

// maxEvents is MaxEvents; a variable for tests.
var maxEvents = MaxEvents

// How much of an event's texts is kept, in bytes. Google allows far more;
// a week view shows less, and answers stay in memory.
const (
	maxEventText = 1000
	maxEventID   = 255
	maxEventLink = 512
)

// How much memory answers may take, by their rough size (see sizeOf): one
// answer to be kept at all, one user's answers, and everyone's.
const (
	maxCachedAnswerBytes = 1 << 20
	maxCachedUserBytes   = 4 << 20
	maxCachedBytes       = 128 << 20
)

// EventsCacheTime is how long a read of events is kept in memory, so that a
// client moving back and forth between weeks doesn't ask Google each time.
const EventsCacheTime = time.Minute

// MaxEventsPerCalendar is how many events of one calendar are read for one
// range.
const MaxEventsPerCalendar = 2500

// TaskProperty is the private extended property of an event that holds the
// id of the Cria task the event was made for.
const TaskProperty = "criaTask"

// Event is one event of a shown Google calendar.
type Event struct {
	ID         string    `json:"id" doc:"Google's id of the event. Unique within its calendar; an instance of a repeating event has its own."`
	CalendarID string    `json:"calendar_id" doc:"The calendar the event is on, one of the response's calendars."`
	Title      string    `json:"title" doc:"The event's title. Empty when it has none, or when you may only see that the time is taken. A very long one is cut, ending in \"…\"."`
	Start      time.Time `json:"start" doc:"When the event starts. For an all-day event, midnight UTC of its first day: read the date only."`
	End        time.Time `json:"end" doc:"When the event ends. For an all-day event, midnight UTC of the day after its last day, as Google has it: read the date only."`
	AllDay     bool      `json:"all_day" doc:"Whether the event is for whole days, without times."`
	TimeZone   string    `json:"time_zone" doc:"The time zone the event was made in, as an IANA name, if Google names one. The start and end are right without it; it tells where the event's wall clock is."`
	Location   string    `json:"location" doc:"Where the event is, as free text. Empty if not given. A very long one is cut, ending in \"…\"."`
	Link       string    `json:"link" doc:"The event in Google Calendar's web UI."`
	TaskID     int64     `json:"task_id" doc:"The id of the Cria task this event was made for; 0 for any other event. Whoever may edit the calendar can set this, so it says where to look, not that you may see the task."`
}

// FailedCalendar is a shown calendar whose events could not be read.
type FailedCalendar struct {
	CalendarID string `json:"calendar_id" doc:"The calendar that failed."`
	Reason     string `json:"reason" enum:"not_found,unavailable,truncated" doc:"\"not_found\": the Google account no longer has the calendar. \"unavailable\": Google didn't answer for it, or with an error; trying again later may work. \"truncated\": the calendar has more events in the range than are read, or the response is full; the response has its earliest ones, or none of it if the response was full before it was read."`

	// Google refused to answer for it, and would again right now.
	refused bool
}

// Failure reasons.
const (
	ReasonNotFound    = "not_found"
	ReasonUnavailable = "unavailable"
	ReasonTruncated   = "truncated"
)

// Events is what the shown calendars hold in a range of time. The API's
// form of it, with its descriptions, is the route's (cria_calendar.go).
type Events struct {
	// The events that overlap the range, by start, then end.
	Events []*Event
	// The shown calendars, also ones without an event in the range.
	Calendars []*Calendar
	// Shown calendars whose events are missing, all or in part.
	Failed []*FailedCalendar
}

type eventsKey struct {
	userID   int64
	from, to int64
}

type cachedEvents struct {
	events *Events
	until  time.Time
	bytes  int
}

// readBudget is what a user has left of MaxReadsPerMinute: it fills up
// again evenly over a minute.
type readBudget struct {
	left float64
	at   time.Time
}

// cachedList is the calendar list of a user's account, kept for as long as
// an answer is.
type cachedList struct {
	calendars []Calendar
	until     time.Time
}

// epoch stands for a stretch of time in which a user's link and choice of
// calendars didn't change. A read belongs to the one it began in.
type epoch struct{ n uint64 }

// eventsState is what is in memory of users' events.
var eventsState = struct {
	sync.Mutex
	// cache holds each user's answers, by range.
	cache map[int64]map[eventsKey]cachedEvents
	// bytes is the rough size of all of cache.
	bytes int
	// epochs holds the current epoch of each user who has a read running.
	// A change of the user's link or choice removes it, so that a read
	// that began before neither lands in the cache nor is shared with a
	// request made after. Only users with a read running are in it.
	epochs map[int64]*epoch
	epochN uint64
	// reading counts, for a user, the requests whose read is not done
	// yet, whether they still wait for it or have left; atGoogle the
	// reads of the user that are running at Google, which several
	// requests can share.
	reading  map[int64]int
	atGoogle map[int64]int
	// budgets holds what each user has left of their reads per minute.
	budgets map[int64]*readBudget
	// lists holds each user's calendar list, so that reading another
	// range doesn't ask Google for it again.
	lists map[int64]cachedList
	// When budgets and lists were last looked through for ones to drop.
	budgetsSwept, listsSwept time.Time
}{
	cache: map[int64]map[eventsKey]cachedEvents{}, epochs: map[int64]*epoch{},
	reading: map[int64]int{}, atGoogle: map[int64]int{},
	budgets: map[int64]*readBudget{}, lists: map[int64]cachedList{},
}

var eventsReads singleflight.Group

// forgetEvents drops what is in memory of the user's events: after their
// choice of calendars or their link changed.
func forgetEvents(userID int64) {
	eventsState.Lock()
	defer eventsState.Unlock()
	delete(eventsState.epochs, userID)
	delete(eventsState.lists, userID)
	dropCached(userID)
}

// dropCached removes a user's answers. With eventsState locked.
func dropCached(userID int64) {
	for _, cached := range eventsState.cache[userID] {
		eventsState.bytes -= cached.bytes
	}
	delete(eventsState.cache, userID)
}

func clearEvents() {
	eventsState.Lock()
	defer eventsState.Unlock()
	clear(eventsState.cache)
	clear(eventsState.epochs)
	clear(eventsState.reading)
	clear(eventsState.atGoogle)
	clear(eventsState.budgets)
	clear(eventsState.lists)
	eventsState.budgetsSwept, eventsState.listsSwept = time.Time{}, time.Time{}
	eventsState.bytes = 0
}

// spendRead takes one read from the user's budget for this minute, and is
// false when none is left. With eventsState locked.
//
// A budget in use is never dropped: that would give its user a full one.
// When the map is full, the budgets that have filled up again go; when
// none has, a user without a budget is refused.
func spendRead(userID int64, now time.Time) bool {
	full := float64(readsPerMinute)
	budget := eventsState.budgets[userID]
	if budget == nil {
		if len(eventsState.budgets) >= maxKeptBudgets {
			if now.Sub(eventsState.budgetsSwept) < sweepEvery {
				return false
			}
			eventsState.budgetsSwept = now
			for id, other := range eventsState.budgets {
				if other.left+now.Sub(other.at).Minutes()*full >= full {
					delete(eventsState.budgets, id)
				}
			}
			if len(eventsState.budgets) >= maxKeptBudgets {
				return false
			}
		}
		budget = &readBudget{left: full, at: now}
		eventsState.budgets[userID] = budget
	}
	if passed := now.Sub(budget.at); passed > 0 {
		budget.left = min(full, budget.left+passed.Minutes()*full)
		budget.at = now
	}
	if budget.left < 1 {
		return false
	}
	budget.left--
	return true
}

// holdEpoch counts one more request that needs the user's current epoch, so
// that it stays until releaseEpoch. With eventsState locked.
func holdEpoch(userID int64) { eventsState.reading[userID]++ }

// releaseEpoch ends a holdEpoch. The epoch goes with its last user. It
// locks eventsState itself.
func releaseEpoch(userID int64) {
	eventsState.Lock()
	defer eventsState.Unlock()
	if eventsState.reading[userID]--; eventsState.reading[userID] <= 0 {
		delete(eventsState.reading, userID)
		delete(eventsState.epochs, userID)
	}
}

// calendarsOf is the calendar list of the user's account: from memory when
// it was read within the time an answer is kept, from Google otherwise. A
// list read before the user's link or choice changed is not kept. The
// calendars are the caller's own to change.
func calendarsOf(ctx context.Context, userID int64, began *epoch) ([]*Calendar, error) {
	own := func(list []Calendar) []*Calendar {
		out := make([]*Calendar, 0, len(list))
		for i := range list {
			calendar := list[i]
			out = append(out, &calendar)
		}
		return out
	}
	eventsState.Lock()
	cached, ok := eventsState.lists[userID]
	eventsState.Unlock()
	if ok && time.Now().Before(cached.until) {
		return own(cached.calendars), nil
	}
	fetched, err := fetchCalendars(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(fetched) > maxCachedListCalendars {
		return fetched, nil
	}
	list := make([]Calendar, 0, len(fetched))
	for _, calendar := range fetched {
		list = append(list, *calendar)
	}
	now := time.Now()
	eventsState.Lock()
	defer eventsState.Unlock()
	if eventsState.epochs[userID] != began {
		return fetched, nil
	}
	if _, has := eventsState.lists[userID]; !has && len(eventsState.lists) >= maxKeptLists {
		// Full: the lists whose time is up go. When none is, this one is
		// not kept; the next read asks Google again.
		if now.Sub(eventsState.listsSwept) < sweepEvery {
			return fetched, nil
		}
		eventsState.listsSwept = now
		for id, other := range eventsState.lists {
			if !now.Before(other.until) {
				delete(eventsState.lists, id)
			}
		}
		if len(eventsState.lists) >= maxKeptLists {
			return fetched, nil
		}
	}
	eventsState.lists[userID] = cachedList{calendars: list, until: now.Add(EventsCacheTime)}
	return fetched, nil
}

// sizeOf is roughly how much memory an answer takes.
func sizeOf(events *Events) int {
	size := 0
	for _, e := range events.Events {
		size += 160 + len(e.ID) + len(e.CalendarID) + len(e.Title) + len(e.TimeZone) + len(e.Location) + len(e.Link)
	}
	for _, c := range events.Calendars {
		size += 96 + len(c.ID) + len(c.Name) + len(c.Color) + len(c.AccessRole)
	}
	for _, f := range events.Failed {
		size += 48 + len(f.CalendarID)
	}
	return size
}

// keep puts an answer in memory, unless the user's link or choice changed
// since the read began, or the answer is too big to be worth the memory.
func keep(key eventsKey, began *epoch, events *Events) {
	size := sizeOf(events)
	if size > maxCachedAnswerBytes {
		return
	}
	eventsState.Lock()
	defer eventsState.Unlock()
	if eventsState.epochs[key.userID] != began {
		return
	}
	now := time.Now()
	own := eventsState.cache[key.userID]
	if own == nil {
		own = map[eventsKey]cachedEvents{}
		eventsState.cache[key.userID] = own
	}
	remove := func(k eventsKey) {
		eventsState.bytes -= own[k].bytes
		delete(own, k)
	}
	if _, again := own[key]; again {
		remove(key)
	}
	ownBytes := size
	for k, cached := range own {
		if !now.Before(cached.until) {
			remove(k)
			continue
		}
		ownBytes += cached.bytes
	}
	// Room for the new one, the oldest going first.
	for len(own) > 0 && (len(own) >= maxCachedRangesPerUser || ownBytes > maxCachedUserBytes) {
		var (
			oldest      eventsKey
			oldestUntil time.Time
		)
		for k, cached := range own {
			if oldestUntil.IsZero() || cached.until.Before(oldestUntil) {
				oldest, oldestUntil = k, cached.until
			}
		}
		ownBytes -= own[oldest].bytes
		remove(oldest)
	}
	// Everyone's together: reaching the limit empties the cache. Entries
	// last a minute anyway.
	if eventsState.bytes+size > maxCachedBytes {
		clear(eventsState.cache)
		eventsState.bytes = 0
		own = map[eventsKey]cachedEvents{}
		eventsState.cache[key.userID] = own
	}
	own[key] = cachedEvents{events: events, until: now.Add(EventsCacheTime), bytes: size}
	eventsState.bytes += size
}

// worthKeeping is false for an answer that a new try may improve: one with
// a calendar Google didn't answer for. A calendar that is gone or cut short
// stays so, and one Google refuses (no permission, or the quota is used up)
// is not asked for again until the answer's time is up.
func worthKeeping(events *Events) bool {
	for _, failed := range events.Failed {
		if failed.Reason == ReasonUnavailable && !failed.refused {
			return false
		}
	}
	return true
}

// EventsBetween reads the events of the user's shown calendars that overlap
// [from, to), widened to whole minutes. A calendar that can't be read is
// named in Failed, and the others are still returned; it fails as a whole
// only without a usable link or when Google can't be asked at all.
func EventsBetween(ctx context.Context, userID int64, from, to time.Time) (*Events, error) {
	switch {
	case from.IsZero() || to.IsZero():
		return nil, &ErrInvalidRange{Reason: "from and to are both needed"}
	case !to.After(from):
		return nil, &ErrInvalidRange{Reason: "to must be after from"}
	case to.Sub(from) > MaxEventRange:
		return nil, &ErrInvalidRange{Reason: "at most " + strconv.Itoa(MaxEventRangeWeeks) + " weeks"}
	}
	// Whole minutes: ranges a second apart are one question to Google, and
	// one answer in memory.
	from = from.Truncate(time.Minute)
	if whole := to.Truncate(time.Minute); !whole.Equal(to) {
		to = whole.Add(time.Minute)
	}
	key := eventsKey{userID: userID, from: from.Unix(), to: to.Unix()}

	eventsState.Lock()
	cached, ok := eventsState.cache[userID][key]
	if ok && time.Now().Before(cached.until) {
		eventsState.Unlock()
		return cached.events, nil
	}
	began := eventsState.epochs[userID]
	if began == nil {
		eventsState.epochN++
		began = &epoch{n: eventsState.epochN}
		eventsState.epochs[userID] = began
	}
	// Held from here until the read this request waits for is done, also
	// when the request itself leaves before: the read's answer is kept
	// only in the epoch it began in.
	holdEpoch(userID)
	eventsState.Unlock()
	// One read of a range for a user at a time; the others take its answer.
	// Not one that began before the user's link or choice changed.
	flight := fmt.Sprintf("%d %d %d %d", key.userID, began.n, key.from, key.to)
	// A request whose client has gone leaves; the read goes on for the
	// others and for the cache.
	reading := eventsReads.DoChan(flight, func() (read any, err error) {
		// It runs outside the request, where nothing else would catch a
		// panic: one ends the read, not the server.
		defer func() {
			if failed := recover(); failed != nil {
				log.Errorf("[Cria Google] Reading events for user %d: panic: %v\n%s", userID, failed, debug.Stack())
				read, err = nil, fmt.Errorf("reading events: %v", failed)
			}
		}()
		eventsState.Lock()
		busy := eventsState.atGoogle[userID] >= maxReadsPerUser
		eventsState.Unlock()
		if busy {
			return nil, &ErrTooManyReads{}
		}
		// Only a user with a link has a budget to spend: without one the
		// read ends before Google is asked, and anyone could fill the
		// memory for budgets.
		linked, err := hasLink(userID)
		if err != nil {
			return nil, err
		}
		eventsState.Lock()
		if eventsState.atGoogle[userID] >= maxReadsPerUser || (linked && !spendRead(userID, time.Now())) {
			eventsState.Unlock()
			return nil, &ErrTooManyReads{}
		}
		eventsState.atGoogle[userID]++
		eventsState.Unlock()
		defer func() {
			eventsState.Lock()
			if eventsState.atGoogle[userID]--; eventsState.atGoogle[userID] <= 0 {
				delete(eventsState.atGoogle, userID)
			}
			eventsState.Unlock()
		}()

		// Not ended by the first caller leaving: others may wait for the
		// answer, and it is worth keeping. Ended by time.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), eventsReadTime)
		defer cancel()
		events, err := readEventsFn(readCtx, userID, began, from, to)
		if err != nil {
			return nil, err
		}
		if worthKeeping(events) {
			keep(key, began, events)
		}
		return events, nil
	})
	select {
	case read := <-reading:
		releaseEpoch(userID)
		if read.Err != nil {
			return nil, read.Err
		}
		return read.Val.(*Events), nil
	case <-ctx.Done():
		// The hold is given up when the read is done, which is within
		// eventsReadTime.
		go func() {
			<-reading
			releaseEpoch(userID)
		}()
		return nil, ctx.Err()
	}
}

// hasLink is whether the user has a Google account linked, working or not.
func hasLink(userID int64) (bool, error) {
	s := db.NewReadSession()
	defer s.Close()
	return s.Where("user_id = ?", userID).Exist(&Account{})
}

func readEvents(ctx context.Context, userID int64, began *epoch, from, to time.Time) (*Events, error) {
	out := &Events{Events: []*Event{}, Calendars: []*Calendar{}, Failed: []*FailedCalendar{}}

	s := db.NewReadSession()
	var shown []string
	// No more than can be chosen, whatever the table holds.
	err := s.Table(&ShownCalendar{}).Where("user_id = ?", userID).Cols("calendar_id").
		Asc("calendar_id").Limit(MaxShownCalendars).Find(&shown)
	s.Close()
	if err != nil {
		return nil, err
	}
	// The list gives the names and colors, and says whether there is a link
	// that works at all. From memory when another range was just read: a
	// link that stopped working then shows at the first calendar read.
	all, err := calendarsOf(ctx, userID, began)
	if err != nil {
		return nil, err
	}
	isShown := make(map[string]bool, len(shown))
	for _, id := range shown {
		isShown[id] = true
	}
	for _, calendar := range all {
		if isShown[calendar.ID] {
			calendar.Shown = true
			out.Calendars = append(out.Calendars, calendar)
			delete(isShown, calendar.ID)
		}
	}
	// What is left was chosen once and is gone from the account since.
	for id := range isShown {
		out.Failed = append(out.Failed, &FailedCalendar{CalendarID: id, Reason: ReasonNotFound})
	}

	// A few calendars at a time. Once the answer is full the rest is not
	// read: what is held at once is the answer and one round of reads.
	// Whole rounds, so that the same calendars give the same answer.
	var mu sync.Mutex
	for start := 0; start < len(out.Calendars); start += calendarsAtOnce {
		round := out.Calendars[start:min(start+calendarsAtOnce, len(out.Calendars))]
		if len(out.Events) >= maxEvents {
			for _, calendar := range round {
				out.Failed = append(out.Failed, &FailedCalendar{CalendarID: calendar.ID, Reason: ReasonTruncated})
			}
			continue
		}
		// The first error ends the round's other reads: it is about the
		// link, and the whole read fails with it.
		group, ctx := errgroup.WithContext(ctx)
		for _, calendar := range round {
			group.Go(func() error {
				events, reason, err := eventsOf(ctx, userID, calendar.ID, from, to)
				if err != nil {
					return err
				}
				mu.Lock()
				defer mu.Unlock()
				switch reason {
				case "":
				case reasonRefused:
					out.Failed = append(out.Failed, &FailedCalendar{CalendarID: calendar.ID, Reason: ReasonUnavailable, refused: true})
				default:
					out.Failed = append(out.Failed, &FailedCalendar{CalendarID: calendar.ID, Reason: reason})
				}
				out.Events = append(out.Events, events...)
				return nil
			})
		}
		if err := group.Wait(); err != nil {
			return nil, err
		}
	}

	sort.Slice(out.Events, func(i, j int) bool {
		a, b := out.Events[i], out.Events[j]
		switch {
		case !a.Start.Equal(b.Start):
			return a.Start.Before(b.Start)
		case !a.End.Equal(b.End):
			return a.End.Before(b.End)
		case a.CalendarID != b.CalendarID:
			return a.CalendarID < b.CalendarID
		}
		return a.ID < b.ID
	})
	if len(out.Events) > maxEvents {
		// The latest ones go, and their calendars are named, once each.
		failed := make(map[string]bool, len(out.Failed))
		for _, f := range out.Failed {
			failed[f.CalendarID] = true
		}
		for _, event := range out.Events[maxEvents:] {
			if !failed[event.CalendarID] {
				failed[event.CalendarID] = true
				out.Failed = append(out.Failed, &FailedCalendar{CalendarID: event.CalendarID, Reason: ReasonTruncated})
			}
		}
		out.Events = out.Events[:maxEvents]
	}
	sort.Slice(out.Failed, func(i, j int) bool { return out.Failed[i].CalendarID < out.Failed[j].CalendarID })
	return out, nil
}

type eventTime struct {
	Date     string `json:"date"`
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

type eventsPage struct {
	NextPageToken string `json:"nextPageToken"`
	Items         []struct {
		ID                 string    `json:"id"`
		Status             string    `json:"status"`
		Summary            string    `json:"summary"`
		Location           string    `json:"location"`
		HTMLLink           string    `json:"htmlLink"`
		Start              eventTime `json:"start"`
		End                eventTime `json:"end"`
		ExtendedProperties struct {
			Private map[string]string `json:"private"`
		} `json:"extendedProperties"`
	} `json:"items"`
}

// reasonRefused is eventsOf's ReasonUnavailable for a calendar that Google
// refuses to answer for.
const reasonRefused = "refused"

// eventsOf reads one calendar's events in the range. When the calendar
// can't be read it returns the reason, for FailedCalendar; with
// ReasonTruncated, also the events that were read. It returns an error when
// the user's link is what fails: that is not about this calendar.
func eventsOf(ctx context.Context, userID int64, calendarID string, from, to time.Time) (events []*Event, failed string, err error) {
	path := "/calendars/" + url.PathEscape(calendarID) + "/events"
	query := url.Values{
		"timeMin": {from.UTC().Format(time.RFC3339)},
		"timeMax": {to.UTC().Format(time.RFC3339)},
		// Each instance of a repeating event on its own, in order.
		"singleEvents": {"true"},
		"orderBy":      {"startTime"},
		"maxResults":   {"250"},
		"fields":       {"nextPageToken,items(id,status,summary,location,htmlLink,start,end,extendedProperties/private)"},
	}
	// Events are counted, not pages: a page can come short. The limit on
	// pages is for pages that come empty and still name a next one.
	for pages := 0; pages < 4*MaxEventsPerCalendar/250; pages++ {
		page := &eventsPage{}
		select {
		case <-ctx.Done(): // out of time, or the read has failed elsewhere
			return nil, ReasonUnavailable, nil
		default:
		}
		status, reason, err := getStatus(ctx, userID, "events", path, query, page)
		var unreachable *ErrUnreachable
		switch {
		case errors.As(err, &unreachable):
			return nil, ReasonUnavailable, nil //nolint:nilerr // Google didn't answer for this calendar: reported as a reason, the read goes on.
		case err != nil:
			// No token to ask with: not linked any more, or to be linked
			// again.
			return nil, "", err
		case status == http.StatusNotFound || status == http.StatusGone:
			return nil, ReasonNotFound, nil
		case status == http.StatusForbidden || status == http.StatusTooManyRequests:
			// No permission for the calendar, or the quota is used up
			// (Google answers that with either status).
			log.Errorf("[Cria Google] Reading events for user %d: refused with %s", userID, refusal(status, reason))
			return nil, reasonRefused, nil
		case status != http.StatusOK:
			log.Errorf("[Cria Google] Reading events for user %d: %s", userID, refusal(status, reason))
			return nil, ReasonUnavailable, nil
		}
		for _, item := range page.Items {
			if item.Status == "cancelled" {
				continue
			}
			if len(item.ID) > maxEventID {
				continue // not an id of Google's making
			}
			if len(item.HTMLLink) > maxEventLink {
				item.HTMLLink = "" // nor a link of Google's
			}
			event := &Event{
				ID:         item.ID,
				CalendarID: calendarID,
				Title:      short(item.Summary),
				TimeZone:   short(item.Start.TimeZone),
				Location:   short(item.Location),
				Link:       item.HTMLLink,
			}
			var ok bool
			if event.Start, event.End, event.AllDay, ok = eventTimes(item.Start, item.End); !ok {
				continue
			}
			if id, err := strconv.ParseInt(item.ExtendedProperties.Private[TaskProperty], 10, 64); err == nil && id > 0 {
				event.TaskID = id
			}
			if len(events) == MaxEventsPerCalendar {
				return events, ReasonTruncated, nil
			}
			events = append(events, event)
		}
		if page.NextPageToken == "" {
			return events, "", nil
		}
		query.Set("pageToken", page.NextPageToken)
	}
	return events, ReasonTruncated, nil
}

// short cuts a text to maxEventText bytes, at a whole character, and marks
// the cut.
func short(text string) string {
	if len(text) <= maxEventText {
		return text
	}
	cut := maxEventText
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}

// eventTimes reads an event's start and end. An all-day event has dates
// only, which are given as midnight UTC.
func eventTimes(start, end eventTime) (from, to time.Time, allDay, ok bool) {
	if start.Date != "" && end.Date != "" {
		from, err1 := time.Parse(time.DateOnly, start.Date)
		to, err2 := time.Parse(time.DateOnly, end.Date)
		return from, to, true, err1 == nil && err2 == nil
	}
	from, err1 := time.Parse(time.RFC3339, start.DateTime)
	to, err2 := time.Parse(time.RFC3339, end.DateTime)
	return from, to, false, err1 == nil && err2 == nil
}
