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

type criaGoogleAuthURLInput struct {
	App bool `query:"app" doc:"True from the Android app, which keeps no cookies and opens Google's consent screen in a browser outside itself. No cookie is set: the answer has a key in its place. Google's redirect then opens the app, which finishes with POST /google/link."`
}

type criaGoogleAuthURLBody struct {
	// Empty, and so not sent, for the Android app.
	SetCookie string `header:"Set-Cookie"`
	Body      struct {
		URL string `json:"url" doc:"Google's consent screen for this linking. Open it in the browser that made this request; the Android app opens it in a browser on the same phone."`
		Key string `json:"key,omitempty" doc:"Only with app: what to finish the linking with, in place of the cookie. Keep it on the device and send it nowhere but to POST /google/link."`
	}
}

type criaGoogleLinkInput struct {
	Body struct {
		State string `json:"state" required:"true" maxLength:"2000" doc:"The state the app was opened with."`
		Code  string `json:"code,omitempty" maxLength:"2000" doc:"Google's authorization code the app was opened with."`
		Error string `json:"error,omitempty" maxLength:"200" doc:"Google's error the app was opened with, when the person refused."`
		Key   string `json:"key" required:"true" maxLength:"200" doc:"The key POST /google/auth-url answered with."`
	}
}

type criaGoogleLinkBody struct {
	Body struct {
		Outcome string `json:"outcome" enum:"linked,denied,scopes,expired,failed" doc:"How the linking went: linked, denied (you refused at Google), scopes (you left out a permission Cria needs), expired (too slow, or not the linking this app started as you) or failed."`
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
		Description:   "Returns the address of Google's consent screen, and sets a cookie. The linking has to finish within " + strconv.Itoa(int(google.LinkingTime.Minutes())) + " minutes and in the same browser: the cookie comes back with Google's redirect. With `app`, for the Android app, a key is returned in place of the cookie and the linking is finished by `POST /google/link`. Linking again replaces the account linked before. Answers 503 while the server has no Google OAuth client.",
		Method:        http.MethodPost,
		Path:          "/google/auth-url",
		Tags:          tags,
		DefaultStatus: http.StatusOK,
	}, criaGoogleAuthURL)
	Register(api, huma.Operation{
		OperationID:   "cria-google-callback",
		Summary:       "Finish linking a Google account",
		Description:   "Where Google sends the browser after the consent screen; not for clients to call. It needs no login: the request is checked by its signed state and the cookie from starting. It always redirects to the app, with `?google=` saying how it went: `linked`, `denied` (you refused at Google), `scopes` (you left out a permission Cria needs), `expired` (too slow, or another browser) or `failed`. A linking the Android app started is not finished here: the browser is sent to `" + google.AppLink + "` with what Google answered, which opens the app.",
		Method:        http.MethodGet,
		Path:          "/google/callback",
		Tags:          tags,
		DefaultStatus: http.StatusSeeOther,
		Security:      []map[string][]string{},
	}, criaGoogleCallback)
	Register(api, huma.Operation{
		OperationID:   "cria-google-link",
		Summary:       "Finish linking a Google account from the Android app",
		Description:   "Finishes a linking started with `POST /google/auth-url?app=true`, with the state and code the app was opened with and the key from starting. Only the person who started it can finish it, and only with that key. Always answers 200: `outcome` says how it went.",
		Method:        http.MethodPost,
		Path:          "/google/link",
		Tags:          tags,
		DefaultStatus: http.StatusOK,
	}, criaGoogleLink)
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

func criaGoogleAuthURL(ctx context.Context, in *criaGoogleAuthURLInput) (*criaGoogleAuthURLBody, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	out := &criaGoogleAuthURLBody{}
	if in.App {
		begun, err := google.BeginInApp(u.ID)
		if err != nil {
			return nil, translateDomainError(err)
		}
		out.Body.URL = begun.URL
		out.Body.Key = begun.BrowserKey
		return out, nil
	}
	begun, err := google.Begin(u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	cookie := criaGoogleLinkCookie(begun.BrowserKey, int(google.LinkingTime.Seconds()))
	out.SetCookie = cookie.String()
	out.Body.URL = begun.URL
	return out, nil
}

func criaGoogleLink(ctx context.Context, in *criaGoogleLinkInput) (*criaGoogleLinkBody, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	out := &criaGoogleLinkBody{}
	out.Body.Outcome = string(google.CompleteInApp(ctx, u.ID, in.Body.State, in.Body.Key, in.Body.Code, in.Body.Error))
	return out, nil
}

func criaGoogleCallback(ctx context.Context, in *criaGoogleCallbackInput) (*criaGoogleCallbackBody, error) {
	if google.ForApp(in.State) {
		// The app's linking, and the app's to finish: it holds the key.
		// Nothing here is acted on.
		back := url.Values{"state": {in.State}}
		if in.Code != "" {
			back.Set("code", in.Code)
		}
		if in.Error != "" {
			back.Set("error", in.Error)
		}
		return &criaGoogleCallbackBody{
			Status:    http.StatusSeeOther,
			Location:  google.AppLink + "?" + back.Encode(),
			SetCookie: criaGoogleLinkCookie("", -1),
		}, nil
	}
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
