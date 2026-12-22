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

package apiv2

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"code.vikunja.io/api/pkg/cria/google"

	"github.com/danielgtaylor/huma/v2"
)

type criaCalendarEventsInput struct {
	From time.Time `query:"from" required:"true" doc:"The start of the range, as an RFC 3339 time, like 2026-03-02T00:00:00+01:00."`
	To   time.Time `query:"to" required:"true" doc:"The end of the range, not included. After from, and at most 6 weeks after it."`
}

type criaCalendarEvent struct {
	google.Event
}

type criaCalendarFailed struct {
	google.FailedCalendar
}

type criaCalendarEvents struct {
	Events    []criaCalendarEvent  `json:"events" doc:"The events that overlap the range, by start, then end. Cancelled ones are left out; a repeating event comes as its single instances."`
	Calendars []criaGoogleCalendar `json:"calendars" doc:"The calendars you chose to show, with their names and colors, including ones that have no event in the range."`
	Failed    []criaCalendarFailed `json:"failed" doc:"Shown calendars whose events are missing from this response, all or in part. Empty when all were read."`
}

// RegisterCriaCalendarRoutes wires the week view's events onto the Huma API.
func RegisterCriaCalendarRoutes(api huma.API) {
	Register(api, huma.Operation{
		OperationID: "cria-calendar-events",
		Summary:     "List calendar events",
		Description: "The events of the Google calendars you chose to show (`PUT /google/calendars/shown`) that overlap a range of time, for a week view. Tasks are not among them: read those from the task routes with a date filter. " +
			"The range is widened to whole minutes. " +
			"A calendar that can't be read doesn't fail the request: it is named in `failed` and the others' events are returned. A calendar with more than " + strconv.Itoa(google.MaxEventsPerCalendar) + " events in the range is named there too, as `truncated`, with its earliest events returned; so are the calendars of the latest events when there are more than " + strconv.Itoa(google.MaxEvents) + " in all. " +
			"Answers are kept for up to " + strconv.Itoa(int(google.EventsCacheTime.Seconds())) + " seconds for each range, so a change made at Google can take that long to show; an answer missing a calendar that was `unavailable` is not kept. " +
			"Answers 503 while the server has no Google OAuth client, 404 without a linked Google account, 409 when it has to be linked again, 502 when Google can't be reached at all (code 90023), or with code 90028 when the Google Calendar API is not enabled for this server's Google Cloud project, 429 when you have too many of these requests running at once or started more than " + strconv.Itoa(google.MaxReadsPerMinute) + " in a minute (answers from memory don't count), and 422 for a range that is empty or longer than " + strconv.Itoa(google.MaxEventRangeWeeks) + " weeks.",
		Method: http.MethodGet,
		Path:   "/calendar/events",
		Tags:   []string{"cria"},
	}, criaCalendarEventsList)
}

func init() { AddRouteRegistrar(RegisterCriaCalendarRoutes) }

func criaCalendarEventsList(ctx context.Context, in *criaCalendarEventsInput) (*singleBody[criaCalendarEvents], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	read, err := google.EventsBetween(ctx, u.ID, in.From, in.To)
	if err != nil {
		return nil, translateDomainError(err)
	}
	out := &criaCalendarEvents{
		Events:    make([]criaCalendarEvent, 0, len(read.Events)),
		Calendars: make([]criaGoogleCalendar, 0, len(read.Calendars)),
		Failed:    make([]criaCalendarFailed, 0, len(read.Failed)),
	}
	for _, event := range read.Events {
		out.Events = append(out.Events, criaCalendarEvent{Event: *event})
	}
	for _, calendar := range read.Calendars {
		out.Calendars = append(out.Calendars, criaGoogleCalendar{Calendar: *calendar})
	}
	for _, failed := range read.Failed {
		out.Failed = append(out.Failed, criaCalendarFailed{FailedCalendar: *failed})
	}
	return &singleBody[criaCalendarEvents]{Body: out}, nil
}
