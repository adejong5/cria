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
	"strings"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/ai"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/cria/sentence"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/danielgtaylor/huma/v2"
)

// A name of its own in the API's schemas: upstream has a "Status" already.
type criaAI struct {
	ai.Status
}

type criaAIParseTaskInput struct {
	Body struct {
		Text     string `json:"text" required:"true" minLength:"1" maxLength:"1000" doc:"What the user said or typed: \"take the bins out every Tuesday night at 8, remind me an hour before\"."`
		ListID   int64  `json:"list_id,omitempty" doc:"The list a task goes to when the sentence names none: the one the user is looking at. It decides whom the task can be given to. Left out or 0: nobody, unless the sentence names a list."`
		Timezone string `json:"timezone,omitempty" maxLength:"64" doc:"The IANA time zone the user is in, for what \"today\" and \"at 8\" mean. Left out: the time zone in the user's settings."`
	}
}

// A name of its own in the API's schemas.
type criaTaskPreview struct {
	sentence.Preview
}

// RegisterCriaAIRoutes wires the AI routes onto the Huma API.
func RegisterCriaAIRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-ai-status",
		Summary:     "Get how the AI stands",
		Description: "Whether this server has a language model set up, and whether the model server answers and has the model. Clients show the AI features only while `ready` is true. Everything else works without it. For users: a link share gets an error.",
		Method:      http.MethodGet,
		Path:        "/ai",
		Tags:        tags,
	}, criaAIStatus)

	Register(api, huma.Operation{
		OperationID: "cria-ai-parse-task",
		Summary:     "Read a sentence as a task",
		Description: "Asks the language model what task a sentence is, and returns it to look at: nothing is saved. The model can pick only from the lists the user can add tasks to, the labels they can use and the people those lists' tasks can be given to, and every field of its answer is checked. A field that doesn't hold is left as if nothing was said, and named in `left_out`. The client shows the preview and saves what the user confirms, as it saves any task. Takes some seconds. Answers 422 for a sentence that is nothing but spaces (code 90062) or a time zone that isn't one, 503 (code 90060) on a server without a language model, and 502 (code 90061) when the model gave no answer that can be used. For users: a link share gets an error.",
		Method:      http.MethodPost,
		Path:        "/ai/parse-task",
		Tags:        tags,
		// Nothing is made.
		DefaultStatus: http.StatusOK,
	}, criaAIParseTask)
}

func init() { AddRouteRegistrar(RegisterCriaAIRoutes) }

func criaAIParseTask(ctx context.Context, in *criaAIParseTaskInput) (*singleBody[criaTaskPreview], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	if !ai.Enabled() {
		return nil, translateDomainError(&ai.ErrNotConfigured{})
	}
	var zone *time.Location
	if in.Body.Timezone != "" {
		// "Local" is the server's own, and no place a user is in.
		if zone, err = time.LoadLocation(in.Body.Timezone); err != nil || in.Body.Timezone == "Local" {
			return nil, translateDomainError(&schedule.ErrInvalidTimezone{Name: in.Body.Timezone})
		}
	}
	// Before anything is looked up for it: a sentence of nothing but spaces is none.
	if strings.TrimSpace(in.Body.Text) == "" {
		return nil, translateDomainError(&sentence.ErrNoSentence{})
	}
	known, zone, err := criaSentenceKnown(u, in.Body.ListID, in.Body.Text, zone)
	if err != nil {
		return nil, translateDomainError(err)
	}
	// The database is let go of before the model is asked: it takes its time.
	preview, err := sentence.Read(ctx, known, sentence.Asked{Text: in.Body.Text, User: u.ID, List: in.Body.ListID, Now: time.Now(), Zone: zone})
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaTaskPreview]{Body: &criaTaskPreview{Preview: *preview}}, nil
}

// criaSentenceKnown collects what the user has to pick from, and the time
// zone of their settings when the request names none.
func criaSentenceKnown(u *user.User, list int64, text string, zone *time.Location) (*sentence.Known, *time.Location, error) {
	s := db.NewReadSession()
	defer s.Close()
	if zone == nil {
		zone = config.GetTimeZone()
		full, err := user.GetUserByID(s, u.ID)
		if err != nil {
			return nil, nil, err
		}
		if own, err := time.LoadLocation(full.Timezone); err == nil && full.Timezone != "" && full.Timezone != "Local" {
			zone = own
		}
	}
	known, err := sentence.Gather(s, u, list, text)
	return known, zone, err
}

func criaAIStatus(ctx context.Context, _ *struct{}) (*singleBody[criaAI], error) {
	// For users: a link share isn't told how the server is set up.
	if _, err := criaUser(ctx); err != nil {
		return nil, err
	}
	return &singleBody[criaAI]{Body: &criaAI{Status: ai.CurrentStatus(ctx)}}, nil
}
