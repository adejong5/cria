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
	"code.vikunja.io/api/pkg/cria/speech"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/danielgtaylor/huma/v2"
)

// A name of its own in the API's schemas: upstream has a "Status" already.
type criaAI struct {
	ai.Status
	Speech bool `json:"speech" readOnly:"true" doc:"Whether this server has speech-to-text set up: whether a clip of someone speaking can be sent to be written down. It doesn't need the language model."`
}

type criaAITranscribeInput struct {
	RawBody huma.MultipartFormFiles[struct {
		Clip huma.FormFile `form:"clip" contentType:"audio/*" required:"true" doc:"A short clip of someone speaking, as a browser's recorder makes it: webm, ogg, mp4, aac, mp3, wav or flac. At most 10 MB."`
	}]
}

type criaTranscript struct {
	Text string `json:"text" readOnly:"true" doc:"What was said in the clip, at most 1000 characters. Empty when nothing was heard."`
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
		Description: "Whether this server has a language model set up, whether the model server answers and has the model, and whether it has speech-to-text set up. Clients show the AI features only while `ready` is true, and the microphone only while `speech` is. Everything else works without them. For users: a link share gets an error.",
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

	transcribe := huma.Operation{
		OperationID: "cria-ai-transcribe",
		Summary:     "Write down what is said in a clip",
		Description: "Passes a short clip of someone speaking on to the server's speech-to-text server and returns what was said, for the client to show or to have read as a task. The clip is sent as multipart/form-data under the \"clip\" field. The names of the user's lists are sent with it, so that the speech-to-text server writes them as they are written. Nothing is kept: the clip waits in a temporary file on this server while it is written down, which is removed when the request ends, and neither it nor the text is logged. Clips are written down one at a time, so an answer can take a while. A person can have one clip under way: a second at once fails with 429 and code 90069, once it is received. Fails with 415 and code 90067 for a clip that is empty, no audio of a kind that is taken, or that doesn't start the way its kind does, with 413 and code 90068 for one over 10 MB (a request much larger than that is refused before it is read, without a code), with 503 and code 90065 when the server has no speech-to-text set up (see `speech` of `GET /ai`), and with 502 and code 90066 when the speech-to-text server gave no answer. For users: a link share gets an error.",
		Method:      http.MethodPost,
		Path:        "/ai/transcribe",
		Tags:        tags,
		// Nothing is made.
		DefaultStatus: http.StatusOK,
		// A clip and the form around it. Over that, the request is refused before it is read whole.
		MaxBodyBytes: speech.MaxClip + 64<<10,
		// A clip is small: slow enough for a phone on a bad line, and no way to hold a connection for long.
		BodyReadTimeout: time.Minute,
	}
	Register(api, transcribe, criaAITranscribe)
}

func init() { AddRouteRegistrar(RegisterCriaAIRoutes) }

func criaAITranscribe(ctx context.Context, in *criaAITranscribeInput) (*singleBody[criaTranscript], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	clip := in.RawBody.Data().Clip
	defer func() { _ = clip.Close() }()
	text, err := speech.TranscribeWith(ctx, u.ID, clip, clip.ContentType, func() []string { return criaListNames(ctx, u) })
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaTranscript]{Body: &criaTranscript{Text: text}}, nil
}

// criaMaxListNames is how many lists are read for their names: more than
// the speech model is told of.
const criaMaxListNames = 50

// criaListNames are the names of the lists a user sees, for the speech
// model to write them as they are written: their titles and nothing else
// of them. Without them the clip is written down all the same: that they
// couldn't be read is logged, and nothing fails.
func criaListNames(ctx context.Context, u *user.User) []string {
	// Not for a clip whose sender has left: it isn't written down.
	if ctx.Err() != nil {
		return nil
	}
	s := db.NewReadSession()
	defer s.Close()
	names, err := models.CriaProjectTitles(s, u.ID, criaMaxListNames)
	if err != nil {
		// One who left meanwhile is no error of the server's.
		if ctx.Err() != nil {
			return nil
		}
		log.Errorf("[Cria speech] The lists of user %d couldn't be read for their names: %s", u.ID, err)
		return nil
	}
	return names
}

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
	return &singleBody[criaAI]{Body: &criaAI{Status: ai.CurrentStatus(ctx), Speech: speech.Enabled()}}, nil
}
