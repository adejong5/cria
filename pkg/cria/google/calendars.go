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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"

	"golang.org/x/oauth2"
)

// MaxCalendars is how many of an account's calendars Cria reads.
const MaxCalendars = 1000

// MaxShownCalendars is how many calendars a user can choose to show. Each is
// read at Google for every week viewed.
const MaxShownCalendars = 50

// Calendar is one of the calendars in the user's Google account.
type Calendar struct {
	ID         string `json:"id" doc:"Google's id of the calendar. Often an email address."`
	Name       string `json:"name" doc:"The calendar's name, as you named it in Google if you did."`
	Color      string `json:"color" doc:"The calendar's color in Google, as #rrggbb. Empty if Google gave none."`
	Primary    bool   `json:"primary" doc:"Whether this is the account's own calendar. Events for your timed tasks go there."`
	AccessRole string `json:"access_role" enum:"freeBusyReader,reader,writer,owner" doc:"What you may do with the calendar at Google."`
	Shown      bool   `json:"shown" doc:"Whether you chose this calendar for the week view."`
}

type calendarListPage struct {
	NextPageToken string `json:"nextPageToken"`
	Items         []struct {
		ID              string `json:"id"`
		Summary         string `json:"summary"`
		SummaryOverride string `json:"summaryOverride"`
		BackgroundColor string `json:"backgroundColor"`
		Primary         bool   `json:"primary"`
		AccessRole      string `json:"accessRole"`
	} `json:"items"`
}

// Calendars lists the calendars of the user's Google account, the primary
// one first, then as Google orders them.
func Calendars(ctx context.Context, userID int64) ([]*Calendar, error) {
	calendars, err := fetchCalendars(ctx, userID)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	var shown []string
	if err := s.Table(&ShownCalendar{}).Where("user_id = ?", userID).Cols("calendar_id").Find(&shown); err != nil {
		return nil, err
	}
	isShown := make(map[string]bool, len(shown))
	for _, id := range shown {
		isShown[id] = true
	}
	for _, calendar := range calendars {
		calendar.Shown = isShown[calendar.ID]
	}
	return calendars, nil
}

func fetchCalendars(ctx context.Context, userID int64) ([]*Calendar, error) {
	calendars := []*Calendar{}
	query := url.Values{
		"maxResults": {"250"},
		"fields":     {"nextPageToken,items(id,summary,summaryOverride,backgroundColor,primary,accessRole)"},
	}
	// A limit on pages too: a page can come empty and still name a next one.
	for pages := 0; len(calendars) < MaxCalendars && pages < MaxCalendars/250+1; pages++ {
		page := &calendarListPage{}
		if err := get(ctx, userID, "the calendar list", "/users/me/calendarList", query, page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if len(calendars) == MaxCalendars {
				break
			}
			if item.ID == "" || len(item.ID) > 255 {
				continue
			}
			name := item.SummaryOverride
			if name == "" {
				name = item.Summary
			}
			calendar := &Calendar{ID: item.ID, Name: name, Color: item.BackgroundColor, Primary: item.Primary, AccessRole: item.AccessRole}
			if item.Primary {
				calendars = append([]*Calendar{calendar}, calendars...)
				continue
			}
			calendars = append(calendars, calendar)
		}
		if page.NextPageToken == "" {
			break
		}
		query.Set("pageToken", page.NextPageToken)
	}
	return calendars, nil
}

// ShowCalendars replaces the user's choice of calendars for the week view,
// and returns the list as Calendars does. Each chosen one must be one of the
// account's calendars.
func ShowCalendars(ctx context.Context, userID int64, ids []string) ([]*Calendar, error) {
	calendars, err := fetchCalendars(ctx, userID)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(calendars))
	for _, calendar := range calendars {
		known[calendar.ID] = true
	}
	chosen := map[string]bool{}
	for _, id := range ids {
		if !known[id] {
			return nil, &ErrUnknownCalendar{ID: clip(id)}
		}
		chosen[id] = true
	}
	if len(chosen) > MaxShownCalendars {
		return nil, &ErrTooManyShown{}
	}
	if err := saveShown(userID, chosen); err != nil {
		return nil, err
	}
	for _, calendar := range calendars {
		calendar.Shown = chosen[calendar.ID]
	}
	return calendars, nil
}

func saveShown(userID int64, chosen map[string]bool) error {
	s, err := db.NewWriteSession()
	if err != nil {
		return err
	}
	defer s.Close()
	// One save for a user at a time: two that both delete and insert would
	// insert the same row.
	if err := cria.LockUser(s, userID); err != nil {
		return err
	}
	// Unlinked while Google was asked: nothing to choose for.
	linked, err := s.Where("user_id = ?", userID).Exist(&Account{})
	if err != nil {
		return err
	}
	if !linked {
		return &ErrNotLinked{}
	}
	if _, err := s.Where("user_id = ?", userID).Delete(&ShownCalendar{}); err != nil {
		return err
	}
	if len(chosen) > 0 {
		rows := make([]*ShownCalendar, 0, len(chosen))
		for id := range chosen {
			rows = append(rows, &ShownCalendar{UserID: userID, CalendarID: id})
		}
		if _, err := s.Insert(rows); err != nil {
			return err
		}
	}
	if err := s.Commit(); err != nil {
		return err
	}
	forgetEvents(userID)
	return nil
}

// showPrimary gives a newly linked account its first choice: its own
// calendar. A user who has chosen before keeps their choice.
func showPrimary(ctx context.Context, userID int64) error {
	s := db.NewReadSession()
	chose, err := s.Where("user_id = ?", userID).Exist(&ShownCalendar{})
	s.Close()
	if err != nil || chose {
		return err
	}
	calendars, err := fetchCalendars(ctx, userID)
	if err != nil {
		return err
	}
	for _, calendar := range calendars {
		if calendar.Primary {
			return saveShown(userID, map[string]bool{calendar.ID: true})
		}
	}
	return nil
}

// get reads from the Calendar API as the user. Any answer but a 200 is
// Google being unreachable. what names the read in the log: a path can hold
// a calendar's id, which is often someone's email address.
func get(ctx context.Context, userID int64, what, path string, query url.Values, into any) error {
	status, err := getStatus(ctx, userID, what, path, query, into)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		log.Errorf("[Cria Google] Reading %s for user %d: status %d", what, userID, status)
		return &ErrUnreachable{}
	}
	return nil
}

// getStatus reads from the Calendar API as the user, and returns Google's
// status: into is filled on a 200. It fails when there is no token to call
// with, or no answer.
func getStatus(ctx context.Context, userID int64, what, path string, query url.Values, into any) (int, error) {
	// A second try with a new token when Google refuses the first: a token
	// can end before its time.
	for try := 0; ; try++ {
		token, err := accessToken(ctx, userID)
		if err != nil {
			return 0, err
		}
		status, err := getOnce(ctx, token, path, query, into)
		if err != nil {
			log.Errorf("[Cria Google] Reading %s for user %d: %s", what, userID, describeErr(err))
			return 0, &ErrUnreachable{}
		}
		if status == http.StatusUnauthorized && try == 0 {
			dropToken(userID, token)
			continue
		}
		return status, nil
	}
}

// dropToken forgets the user's access token if it still is the one used.
func dropToken(userID int64, used string) {
	if cached, ok := tokens.Load(userID); ok && cached.(*oauth2.Token).AccessToken == used {
		tokens.CompareAndDelete(userID, cached)
	}
}

func getOnce(ctx context.Context, token, path string, query url.Values, into any) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoints.calendar+path+"?"+query.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := httpClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return resp.StatusCode, nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(into); err != nil {
		return 0, fmt.Errorf("read the answer: %w", err)
	}
	return http.StatusOK, nil
}
