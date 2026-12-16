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
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

// MaxEventRange is the longest stretch of time events are read for: a week
// view with room, not a year.
const MaxEventRange = 6 * 7 * 24 * time.Hour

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
	Title      string    `json:"title" doc:"The event's title. Empty when it has none, or when you may only see that the time is taken."`
	Start      time.Time `json:"start" doc:"When the event starts. For an all-day event, midnight UTC of its first day: read the date only."`
	End        time.Time `json:"end" doc:"When the event ends. For an all-day event, midnight UTC of the day after its last day, as Google has it: read the date only."`
	AllDay     bool      `json:"all_day" doc:"Whether the event is for whole days, without times."`
	TimeZone   string    `json:"time_zone" doc:"The time zone the event was made in, as an IANA name, if Google names one. The start and end are right without it; it tells where the event's wall clock is."`
	Location   string    `json:"location" doc:"Where the event is, as free text. Empty if not given."`
	Link       string    `json:"link" doc:"The event in Google Calendar's web UI."`
	TaskID     int64     `json:"task_id" doc:"The id of the Cria task this event was made for; 0 for any other event. Whoever may edit the calendar can set this, so it says where to look, not that you may see the task."`
}

// FailedCalendar is a shown calendar whose events could not be read.
type FailedCalendar struct {
	CalendarID string `json:"calendar_id" doc:"The calendar that failed."`
	Reason     string `json:"reason" enum:"not_found,unavailable" doc:"\"not_found\": the Google account no longer has the calendar. \"unavailable\": Google didn't answer for it, or with an error; trying again later may work."`
}

// Failure reasons.
const (
	ReasonNotFound    = "not_found"
	ReasonUnavailable = "unavailable"
)

// Events is what the shown calendars hold in a range of time.
type Events struct {
	Events    []*Event          `json:"events" doc:"The events that overlap the range, by start, then end. Cancelled ones are left out; a repeating event comes as its single instances."`
	Calendars []*Calendar       `json:"calendars" doc:"The calendars you chose to show, with their names and colors, including ones that have no event in the range."`
	Failed    []*FailedCalendar `json:"failed" doc:"Shown calendars whose events are missing from this response. Empty when all were read."`
}

type eventsKey struct {
	userID   int64
	from, to int64
}

type cachedEvents struct {
	events *Events
	until  time.Time
}

var (
	eventsMu    sync.Mutex
	eventsCache = map[eventsKey]cachedEvents{}
	eventsReads singleflight.Group
)

// maxCachedRanges bounds the memory of the cache. Reaching it empties the
// cache: entries last a minute anyway.
const maxCachedRanges = 2000

// forgetEvents drops what is in memory of the user's events: after their
// choice of calendars or their link changed.
func forgetEvents(userID int64) {
	eventsMu.Lock()
	defer eventsMu.Unlock()
	for key := range eventsCache {
		if key.userID == userID {
			delete(eventsCache, key)
		}
	}
}

func clearEvents() {
	eventsMu.Lock()
	defer eventsMu.Unlock()
	clear(eventsCache)
}

// EventsBetween reads the events of the user's shown calendars that overlap
// [from, to). A calendar that can't be read is named in Failed, and the
// others are still returned; it fails as a whole only without a usable link
// or when Google can't be asked at all.
func EventsBetween(ctx context.Context, userID int64, from, to time.Time) (*Events, error) {
	switch {
	case from.IsZero() || to.IsZero():
		return nil, &ErrInvalidRange{Reason: "from and to are both needed"}
	case !to.After(from):
		return nil, &ErrInvalidRange{Reason: "to must be after from"}
	case to.Sub(from) > MaxEventRange:
		return nil, &ErrInvalidRange{Reason: "at most " + strconv.Itoa(int(MaxEventRange.Hours()/24/7)) + " weeks"}
	}
	key := eventsKey{userID: userID, from: from.Unix(), to: to.Unix()}
	eventsMu.Lock()
	cached, ok := eventsCache[key]
	eventsMu.Unlock()
	if ok && time.Now().Before(cached.until) {
		return cached.events, nil
	}
	// One read of a range for a user at a time; the others take its answer.
	read, err, _ := eventsReads.Do(fmt.Sprintf("%d %d %d", key.userID, key.from, key.to), func() (any, error) {
		events, err := readEvents(context.WithoutCancel(ctx), userID, from, to)
		if err != nil {
			return nil, err
		}
		// Only a whole answer is kept: a calendar that failed may work at
		// the next try.
		if len(events.Failed) == 0 {
			eventsMu.Lock()
			if len(eventsCache) >= maxCachedRanges {
				clear(eventsCache)
			}
			eventsCache[key] = cachedEvents{events: events, until: time.Now().Add(EventsCacheTime)}
			eventsMu.Unlock()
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
	group.SetLimit(4)
	for _, calendar := range out.Calendars {
		group.Go(func() error {
			events, reason := eventsOf(ctx, userID, calendar.ID, from, to)
			mu.Lock()
			defer mu.Unlock()
			if reason != "" {
				out.Failed = append(out.Failed, &FailedCalendar{CalendarID: calendar.ID, Reason: reason})
				return nil
			}
			out.Events = append(out.Events, events...)
			return nil
		})
	}
	_ = group.Wait() // no function returns an error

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

// eventsOf reads one calendar's events in the range. On failure it returns
// the reason, for FailedCalendar.
func eventsOf(ctx context.Context, userID int64, calendarID string, from, to time.Time) (events []*Event, failed string) {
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
	for pages := 0; pages < MaxEventsPerCalendar/250; pages++ {
		page := &eventsPage{}
		status, err := getStatus(ctx, userID, path, query, page)
		switch {
		case err != nil:
			return nil, ReasonUnavailable
		case status == http.StatusNotFound || status == http.StatusGone:
			return nil, ReasonNotFound
		case status != http.StatusOK:
			log.Errorf("[Cria Google] Reading the events of a calendar for user %d: status %d", userID, status)
			return nil, ReasonUnavailable
		}
		for _, item := range page.Items {
			if item.Status == "cancelled" {
				continue
			}
			event := &Event{
				ID:         item.ID,
				CalendarID: calendarID,
				Title:      item.Summary,
				TimeZone:   item.Start.TimeZone,
				Location:   item.Location,
				Link:       item.HTMLLink,
			}
			var ok bool
			if event.Start, event.End, event.AllDay, ok = eventTimes(item.Start, item.End); !ok {
				continue
			}
			if id, err := strconv.ParseInt(item.ExtendedProperties.Private[TaskProperty], 10, 64); err == nil && id > 0 {
				event.TaskID = id
			}
			events = append(events, event)
		}
		if page.NextPageToken == "" {
			return events, ""
		}
		query.Set("pageToken", page.NextPageToken)
	}
	log.Errorf("[Cria Google] A calendar of user %d has more than %d events in a range; the rest is left out", userID, MaxEventsPerCalendar)
	return events, ""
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
