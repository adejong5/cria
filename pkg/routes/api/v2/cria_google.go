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
	"net/url"
	"strconv"
	"strings"

	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/db"

	"github.com/danielgtaylor/huma/v2"
)

// criaGoogleCookie carries the browser's key through a linking. The cookie
// tag of criaGoogleCallbackInput has to name it too; the route test sends
// the cookie auth-url sets to the callback.
const criaGoogleCookie = "cria_google_link"

type criaGoogleStatus struct {
	google.Status
}

type criaGoogleAuthURLBody struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      struct {
		URL string `json:"url" doc:"Google's consent screen for this linking. Open it in the browser that made this request."`
	}
}

type criaGoogleCallbackInput struct {
	State  string `query:"state" doc:"The state this server gave Google."`
	Code   string `query:"code" doc:"Google's authorization code."`
	Error  string `query:"error" doc:"Google's error, when the user refused."`
	Cookie string `cookie:"cria_google_link" hidden:"true"`
}

type criaGoogleCallbackBody struct {
	Status    int
	Location  string      `header:"Location"`
	SetCookie http.Cookie `header:"Set-Cookie"`
}

type criaGoogleCalendar struct {
	google.Calendar
}

type criaGoogleCalendarsBody struct {
	Body []criaGoogleCalendar
}

type criaGoogleCalendarsInput struct {
	Body struct {
		Shown []string `json:"shown" required:"true" maxItems:"1000" doc:"The ids of the calendars to show in the week view, in place of the ones chosen before. Each must be one of the account's calendars. At most 50 different ones."`
	}
}

// RegisterCriaGoogleRoutes wires linking a Google account onto the Huma API.
func RegisterCriaGoogleRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-google-status",
		Summary:     "Get your Google link",
		Description: "Whether this server can link Google accounts, and whether you have one linked. `needs_relink` is true once Google refuses the stored link.",
		Method:      http.MethodGet,
		Path:        "/google",
		Tags:        tags,
	}, criaGoogleStatusRead)
	Register(api, huma.Operation{
		OperationID:   "cria-google-auth-url",
		Summary:       "Start linking a Google account",
		Description:   "Returns the address of Google's consent screen, and sets a cookie. The linking has to finish within " + strconv.Itoa(int(google.LinkingTime.Minutes())) + " minutes and in the same browser: the cookie comes back with Google's redirect. Linking again replaces the account linked before. Answers 503 while the server has no Google OAuth client.",
		Method:        http.MethodPost,
		Path:          "/google/auth-url",
		Tags:          tags,
		DefaultStatus: http.StatusOK,
	}, criaGoogleAuthURL)
	Register(api, huma.Operation{
		OperationID:   "cria-google-callback",
		Summary:       "Finish linking a Google account",
		Description:   "Where Google sends the browser after the consent screen; not for clients to call. It needs no login: the request is checked by its signed state and the cookie from starting. It always redirects to the app, with `?google=` saying how it went: `linked`, `denied` (you refused at Google), `scopes` (you left out a permission Cria needs), `expired` (too slow, or another browser) or `failed`.",
		Method:        http.MethodGet,
		Path:          "/google/callback",
		Tags:          tags,
		DefaultStatus: http.StatusSeeOther,
		Security:      []map[string][]string{},
	}, criaGoogleCallback)
	Register(api, huma.Operation{
		OperationID: "cria-google-unlink",
		Summary:     "Unlink your Google account",
		Description: "Removes the link and your choice of calendars, and revokes Cria's access at Google. Answers 502, and keeps the link, when Google can't be reached to revoke it. Without a link it does nothing.",
		Method:      http.MethodDelete,
		Path:        "/google",
		Tags:        tags,
	}, criaGoogleUnlink)
	Register(api, huma.Operation{
		OperationID: "cria-google-calendars-list",
		Summary:     "List your Google calendars",
		Description: "The calendars of the linked Google account, read from Google now, with whether you chose each for the week view. The primary one comes first. Answers 404 without a link, 409 when the account has to be linked again, and 502 when Google can't be reached (code 90023), or with code 90028 when the Google Calendar API is not enabled for this server's Google Cloud project.",
		Method:      http.MethodGet,
		Path:        "/google/calendars",
		Tags:        tags,
	}, criaGoogleCalendarsList)
	Register(api, huma.Operation{
		OperationID: "cria-google-calendars-show",
		Summary:     "Choose the calendars to show",
		Description: "Replaces your choice of calendars for the week view, and returns the whole list as `GET /google/calendars` does. Answers 422 for a calendar the account doesn't have, and for more than " + strconv.Itoa(google.MaxShownCalendars) + " calendars. The list is read from Google, so it also answers 404, 409 and 502 as `GET /google/calendars` does.",
		Method:      http.MethodPut,
		Path:        "/google/calendars/shown",
		Tags:        tags,
	}, criaGoogleCalendarsShow)
}

func init() { AddRouteRegistrar(RegisterCriaGoogleRoutes) }

func criaGoogleStatusRead(ctx context.Context, _ *struct{}) (*singleBody[criaGoogleStatus], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	status, err := google.StatusOf(s, u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaGoogleStatus]{Body: &criaGoogleStatus{Status: *status}}, nil
}

func criaGoogleAuthURL(ctx context.Context, _ *struct{}) (*criaGoogleAuthURLBody, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	begun, err := google.Begin(u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	out := &criaGoogleAuthURLBody{SetCookie: criaGoogleLinkCookie(begun.BrowserKey, int(google.LinkingTime.Seconds()))}
	out.Body.URL = begun.URL
	return out, nil
}

func criaGoogleCallback(ctx context.Context, in *criaGoogleCallbackInput) (*criaGoogleCallbackBody, error) {
	outcome := google.Complete(ctx, in.State, in.Cookie, in.Code, in.Error)
	// Without a public URL, the server's root: a bare "?google=" would lead
	// the browser back here, again and again.
	app := google.PublicURL()
	if app == "" {
		app = "/"
	}
	return &criaGoogleCallbackBody{
		Status:    http.StatusSeeOther,
		Location:  app + "?google=" + url.QueryEscape(string(outcome)),
		SetCookie: criaGoogleLinkCookie("", -1),
	}, nil
}

// criaGoogleLinkCookie is sent only with Google's redirect back: Lax lets it
// travel with that navigation, and the path keeps it from everything else.
func criaGoogleLinkCookie(value string, maxAge int) http.Cookie {
	path := "/" + google.CallbackPath
	secure := false
	if public, err := url.Parse(google.PublicURL()); err == nil {
		path = strings.TrimSuffix(public.Path, "/") + path
		secure = public.Scheme == "https"
	}
	return http.Cookie{ //nolint:gosec // G124: plain-http instances need the cookie too, as upstream's refresh cookie.
		Name:     criaGoogleCookie,
		Value:    value,
		Path:     path,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}

func criaGoogleUnlink(ctx context.Context, _ *struct{}) (*emptyBody, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := google.Unlink(ctx, u.ID); err != nil {
		return nil, translateDomainError(err)
	}
	return &emptyBody{}, nil
}

func criaGoogleCalendarsList(ctx context.Context, _ *struct{}) (*criaGoogleCalendarsBody, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	calendars, err := google.Calendars(ctx, u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return criaGoogleCalendarsOf(calendars), nil
}

func criaGoogleCalendarsShow(ctx context.Context, in *criaGoogleCalendarsInput) (*criaGoogleCalendarsBody, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	calendars, err := google.ShowCalendars(ctx, u.ID, in.Body.Shown)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return criaGoogleCalendarsOf(calendars), nil
}

func criaGoogleCalendarsOf(calendars []*google.Calendar) *criaGoogleCalendarsBody {
	out := &criaGoogleCalendarsBody{Body: make([]criaGoogleCalendar, 0, len(calendars))}
	for _, calendar := range calendars {
		out.Body = append(out.Body, criaGoogleCalendar{Calendar: *calendar})
	}
	return out
}
