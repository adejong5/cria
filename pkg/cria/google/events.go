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
	maxEventLink = 2000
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
	Reason     string `json:"reason" enum:"not_found,unavailable,truncated" doc:"\"not_found\": the Google account no longer has the calendar. \"unavailable\": Google didn't answer for it, or with an error; trying again later may work. \"truncated\": the calendar has more events in the range than are read, or the response is full; its earliest ones are in the response, the rest are missing."`
}

// Failure reasons.
const (
	ReasonNotFound    = "not_found"
	ReasonUnavailable = "unavailable"
	ReasonTruncated   = "truncated"
)

// Events is what the shown calendars hold in a range of time.
type Events struct {
	Events    []*Event          `json:"events" doc:"The events that overlap the range, by start, then end. Cancelled ones are left out; a repeating event comes as its single instances."`
	Calendars []*Calendar       `json:"calendars" doc:"The calendars you chose to show, with their names and colors, including ones that have no event in the range."`
	Failed    []*FailedCalendar `json:"failed" doc:"Shown calendars whose events are missing from this response, all or in part. Empty when all were read."`
}

type eventsKey struct {
	userID   int64
	from, to int64
}

type cachedEvents struct {
	events *Events
	until  time.Time
}

// eventsState is what is in memory of users' events.
var eventsState = struct {
	sync.Mutex
	// cache holds each user's answers, by range.
	cache map[int64]map[eventsKey]cachedEvents
	// generation counts changes of anyone's link or choice. A read that
	// began before a change neither lands in the cache nor is shared with
	// a request made after it. One counter for all users: a change is
	// rare, and a read not kept is only read again.
	generation uint64
	// reading counts a user's reads running at Google.
	reading map[int64]int
}{cache: map[int64]map[eventsKey]cachedEvents{}, reading: map[int64]int{}}

var eventsReads singleflight.Group

// maxCachedUsers bounds the memory of the cache over all users. Reaching it
// empties the cache: entries last a minute anyway.
const maxCachedUsers = 500

// forgetEvents drops what is in memory of the user's events: after their
// choice of calendars or their link changed.
func forgetEvents(userID int64) {
	eventsState.Lock()
	defer eventsState.Unlock()
	eventsState.generation++
	delete(eventsState.cache, userID)
}

func clearEvents() {
	eventsState.Lock()
	defer eventsState.Unlock()
	clear(eventsState.cache)
	clear(eventsState.reading)
}

// keep puts an answer in memory, unless the user's link or choice changed
// since the read began.
func keep(key eventsKey, generation uint64, events *Events) {
	eventsState.Lock()
	defer eventsState.Unlock()
	if eventsState.generation != generation {
		return
	}
	now := time.Now()
	own := eventsState.cache[key.userID]
	if own == nil {
		if len(eventsState.cache) >= maxCachedUsers {
			clear(eventsState.cache)
		}
		own = map[eventsKey]cachedEvents{}
		eventsState.cache[key.userID] = own
	}
	var (
		oldest      eventsKey
		oldestUntil time.Time
	)
	for k, cached := range own {
		switch {
		case !now.Before(cached.until):
			delete(own, k)
		case oldestUntil.IsZero() || cached.until.Before(oldestUntil):
			oldest, oldestUntil = k, cached.until
		}
	}
	if len(own) >= maxCachedRangesPerUser {
		delete(own, oldest)
	}
	own[key] = cachedEvents{events: events, until: now.Add(EventsCacheTime)}
}

// worthKeeping is false for an answer that a new try may improve: one with
// a calendar Google didn't answer for. A calendar that is gone or cut short
// stays so.
func worthKeeping(events *Events) bool {
	for _, failed := range events.Failed {
		if failed.Reason == ReasonUnavailable {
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
	generation := eventsState.generation
	eventsState.Unlock()
	if ok && time.Now().Before(cached.until) {
		return cached.events, nil
	}
	// One read of a range for a user at a time; the others take its answer.
	// Not one that began before the user's link or choice changed.
	flight := fmt.Sprintf("%d %d %d %d", key.userID, generation, key.from, key.to)
	read, err, _ := eventsReads.Do(flight, func() (any, error) {
		eventsState.Lock()
		if eventsState.reading[userID] >= maxReadsPerUser {
			eventsState.Unlock()
			return nil, &ErrTooManyReads{}
		}
		eventsState.reading[userID]++
		eventsState.Unlock()
		defer func() {
			eventsState.Lock()
			if eventsState.reading[userID]--; eventsState.reading[userID] <= 0 {
				delete(eventsState.reading, userID)
			}
			eventsState.Unlock()
		}()

		// Not ended by the first caller leaving: others may wait for the
		// answer, and it is worth keeping. Ended by time.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), eventsReadTime)
		defer cancel()
		events, err := readEvents(readCtx, userID, from, to)
		if err != nil {
			return nil, err
		}
		if worthKeeping(events) {
			keep(key, generation, events)
		}
		return events, nil
	})
	if err != nil {
		return nil, err
	}
	return read.(*Events), nil
}

func readEvents(ctx context.Context, userID int64, from, to time.Time) (*Events, error) {
	out := &Events{Events: []*Event{}, Calendars: []*Calendar{}, Failed: []*FailedCalendar{}}

	s := db.NewReadSession()
	var shown []string
	err := s.Table(&ShownCalendar{}).Where("user_id = ?", userID).Cols("calendar_id").Find(&shown)
	s.Close()
	if err != nil {
		return nil, err
	}
	// The list gives the names and colors, and says whether there is a link
	// that works at all.
	all, err := fetchCalendars(ctx, userID)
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

	var (
		mu    sync.Mutex
		group errgroup.Group
	)
	group.SetLimit(calendarsAtOnce)
	for _, calendar := range out.Calendars {
		group.Go(func() error {
			events, reason, err := eventsOf(ctx, userID, calendar.ID, from, to)
			if err != nil {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			if reason != "" {
				out.Failed = append(out.Failed, &FailedCalendar{CalendarID: calendar.ID, Reason: reason})
			}
			out.Events = append(out.Events, events...)
			return nil
		})
	}
	// An error is about the link, not about one calendar: the whole read
	// fails with it.
	if err := group.Wait(); err != nil {
		return nil, err
	}

	sort.SliceStable(out.Events, func(i, j int) bool {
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
		if ctx.Err() != nil {
			return nil, ReasonUnavailable, nil
		}
		status, err := getStatus(ctx, userID, "events", path, query, page)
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
		case status != http.StatusOK:
			log.Errorf("[Cria Google] Reading events for user %d: status %d", userID, status)
			return nil, ReasonUnavailable, nil
		}
		for _, item := range page.Items {
			if item.Status == "cancelled" {
				continue
			}
			if len(item.ID) > maxEventText || len(item.HTMLLink) > maxEventLink {
				continue // not an event of Google's making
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
