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
	"code.vikunja.io/api/pkg/cria/ask"
	"code.vikunja.io/api/pkg/cria/duration"
	"code.vikunja.io/api/pkg/cria/findtime"
	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/cria/sentence"
	"code.vikunja.io/api/pkg/cria/speech"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/danielgtaylor/huma/v2"
	"xorm.io/xorm"
)

// A name of its own in the API's schemas: upstream has a "Status" already.
type criaAI struct {
	ai.Status
	Speech bool `json:"speech" readOnly:"true" doc:"Whether this server has speech-to-text set up: whether a clip of someone speaking can be sent to be written down. It doesn't need the language model."`
}

type criaAIAskInput struct {
	Body struct {
		// The length is ask.MaxQuestion: a tag can't name it.
		Question string `json:"question" required:"true" minLength:"1" maxLength:"500" doc:"The question, in the user's words: \"what is overdue in House?\"."`
		Timezone string `json:"timezone,omitempty" maxLength:"64" doc:"The IANA time zone the user is in, for what \"today\" and \"last week\" mean, and for the days in the answer. Left out: the time zone in the user's settings."`
	}
}

// A name of its own in the API's schemas.
type criaAnswer struct {
	ask.Answer
}

type criaAIScheduleInput struct {
	Body struct {
		TaskID   int64  `json:"task_id" required:"true" minimum:"1" doc:"The task to find a time for."`
		Minutes  int    `json:"minutes,omitempty" minimum:"15" maximum:"480" doc:"How long the time is to be, in minutes. Left out: as long as the task is estimated to take, where the server has an estimate of it with a length, and an hour otherwise."`
		Timezone string `json:"timezone,omitempty" maxLength:"64" doc:"The IANA time zone the user is in, for where a day starts and ends, and for the hours of people who haven't said where theirs are. Left out: the time zone in the user's settings."`
	}
}

// Names of their own in the API's schemas.
type criaTimes struct {
	findtime.Times
}

type criaHours struct {
	findtime.Hours
}

type criaAIHoursInput struct {
	Body criaHours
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

	Register(api, huma.Operation{
		OperationID: "cria-ai-ask",
		Summary:     "Ask a question about your tasks",
		Description: "Has the language model answer a question about the user's tasks, or suggest when they have time for something. The model looks things up with tools that only read and that run as the user, so it sees what the user can see and changes nothing. For a time, it is given when the user is free, by their own Google calendars, their planned tasks and the hours they keep free of tasks, and by the same of the people the question names who share their time with the user (shared_with, in their hours) and whom the user could give a task to: nothing of what is in a calendar, and nothing of anyone else. Returns the answer as plain text and the tasks it is about; a task the model names that it wasn't given by its tools is dropped. An answer that suggests times also returns them (times, three at the most, each inside a time the server found free) and what they are for (times_for): nothing is planned, and a client keeps one by making a task that is due at its start and ends at its end. The model is asked several times for one question, one question at a time for everyone, so an answer takes a while. Fails with 422 and code 90070 for a question of nothing but spaces, with 503 and code 90060 when the server has no language model, with 502 and code 90061 when the model gave no answer, and with 502 and code 90071 when it made nothing of the question, which may be answered when asked another way. For users: a link share gets an error.",
		Method:      http.MethodPost,
		Path:        "/ai/ask",
		Tags:        tags,
		// Nothing is made.
		DefaultStatus: http.StatusOK,
	}, criaAIAsk)

	Register(api, huma.Operation{
		OperationID: "cria-ai-schedule",
		Summary:     "Find a time for a task",
		Description: "Suggests up to three times for a task: when everyone it is given to is free, or the user when it is given to nobody. The server works out the free times, from the Google calendars those people have linked and show, the tasks with a time they have already, and the hours each of them sleeps and works (see the hours of this API). Times are looked for from now until the task is due, or for a week when it isn't due or is overdue, two weeks at the most. The language model only picks among the free times and says why: it can name no other time, and sees nothing of anyone's calendar. Nothing is changed: to take a time, set the task's due date to its start, the task's end date to its end, and the schedule's has_time. Of someone else, anything is looked at only when they have named the user as someone who may see when they are free (shared_with, in their hours): not_sharing names those who haven't, and calendars_missing the people whose calendar couldn't be looked at. Only for a task the user may change: 403 otherwise. Fails with 422 for a length that is not 15 to 480 minutes, with 422 and code 90078 for a task given to more than ten people, with 429 and code 90077 while another request of the user's is under way, with 429 and code 90079 for a user who asked twenty times in ten minutes, with 503 and code 90060 when the server has no language model, and with 502 and code 90061 when the model gave no answer. For users: a link share gets an error.",
		Method:      http.MethodPost,
		Path:        "/ai/schedule",
		Tags:        tags,
		// Nothing is made.
		DefaultStatus: http.StatusOK,
	}, criaAISchedule)

	Register(api, huma.Operation{
		OperationID: "cria-ai-hours-read",
		Summary:     "Get the hours you keep free of tasks",
		Description: "Returns the hours the user sleeps and works, which no time for a task is suggested in. Someone who has saved none sleeps from 22:00 to 7:00 and has no working hours. For users: a link share gets an error.",
		Method:      http.MethodGet,
		Path:        "/ai/schedule/hours",
		Tags:        tags,
	}, criaAIHoursRead)

	Register(api, huma.Operation{
		OperationID: "cria-ai-hours-update",
		Summary:     "Set the hours you keep free of tasks",
		Description: "Replaces the hours the user sleeps and works. They count when the user has a time found, and when someone the user names in shared_with has one found for a task that is given to the user. Fails with 422 for a time that is not 0 to 1439 minutes after midnight, with 422 and code 90075 for a working day that is not 0 to 6 or is there twice or a username of more than 250 characters, with 409 and code 90080 when the hours were written by something else while they were saved (send them again), and with 422 and code 90003 for a time zone that is none. For users: a link share gets an error.",
		Method:      http.MethodPut,
		Path:        "/ai/schedule/hours",
		Tags:        tags,
	}, criaAIHoursUpdate)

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

// criaListNames are the names of the lists a user sees, for the speech
// model to write them as they are written: their titles and nothing else
// of them, as many as a prompt can hold. Without them the clip is written
// down all the same: that they couldn't be read is logged, and nothing
// fails. The lists are read for as long as the clip's sender is there.
func criaListNames(ctx context.Context, u *user.User) []string {
	s := db.NewReadSession()
	defer s.Close()
	db.SetSessionContext(ctx, s)
	names, err := models.CriaProjectTitles(s, u.ID, speech.MaxPromptNames)
	if err != nil {
		// A sender who left is no error of the server's.
		if ctx.Err() == nil {
			log.Errorf("[Cria speech] The lists of user %d couldn't be read for their names: %s", u.ID, err)
		}
		return nil
	}
	return names
}

// criaZoneNamed is the time zone a request names, or nil when it names none.
func criaZoneNamed(name string) (*time.Location, error) {
	if name == "" {
		return nil, nil
	}
	return schedule.ZoneNamed(name)
}

// criaZoneOf is the time zone of a user's settings, or the server's.
func criaZoneOf(s *xorm.Session, u *user.User) (*time.Location, error) {
	full, err := user.GetUserByID(s, u.ID)
	if err != nil {
		return nil, err
	}
	if own, err := time.LoadLocation(full.Timezone); err == nil && full.Timezone != "" && full.Timezone != "Local" {
		return own, nil
	}
	return config.GetTimeZone(), nil
}

func criaAIAsk(ctx context.Context, in *criaAIAskInput) (*singleBody[criaAnswer], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	if !ai.Enabled() {
		return nil, translateDomainError(&ai.ErrNotConfigured{})
	}
	zone, err := criaZoneNamed(in.Body.Timezone)
	if err != nil {
		return nil, translateDomainError(err)
	}
	// Before anything is looked up for it: a question of nothing but spaces is none.
	if strings.TrimSpace(in.Body.Question) == "" {
		return nil, translateDomainError(&ask.ErrNoQuestion{})
	}
	if zone == nil {
		s := db.NewReadSession()
		zone, err = criaZoneOf(s, u)
		s.Close()
		if err != nil {
			return nil, translateDomainError(err)
		}
	}
	// No database session is held while the model is asked: each of its tools has its own.
	answer, err := ask.Question(ctx, ask.Asked{Text: in.Body.Question, User: u, Now: time.Now(), Zone: zone})
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaAnswer]{Body: &criaAnswer{Answer: *answer}}, nil
}

func criaAIParseTask(ctx context.Context, in *criaAIParseTaskInput) (*singleBody[criaTaskPreview], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	if !ai.Enabled() {
		return nil, translateDomainError(&ai.ErrNotConfigured{})
	}
	zone, err := criaZoneNamed(in.Body.Timezone)
	if err != nil {
		return nil, translateDomainError(err)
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
		var err error
		if zone, err = criaZoneOf(s, u); err != nil {
			return nil, nil, err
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

func criaAISchedule(ctx context.Context, in *criaAIScheduleInput) (*singleBody[criaTimes], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	zone, err := criaZoneNamed(in.Body.Timezone)
	if err != nil {
		return nil, translateDomainError(err)
	}
	if zone == nil {
		s := db.NewReadSession()
		zone, err = criaZoneOf(s, u)
		s.Close()
		if err != nil {
			return nil, translateDomainError(err)
		}
	}
	minutes := in.Body.Minutes
	if minutes == 0 && duration.Enabled() {
		// A length nobody named is the one the task is estimated at. Find
		// checks that the task is the user's to change before it tells
		// anything of it, and a length alone tells nothing.
		s := db.NewReadSession()
		estimate, _, err := duration.Get(s, in.Body.TaskID)
		s.Close()
		if err != nil {
			return nil, translateDomainError(err)
		}
		minutes = estimate.Minutes
	}
	// No database session is held while calendars are read and the model is
	// asked. Find says so itself when the server has no model.
	times, err := findtime.Find(ctx, findtime.Asked{TaskID: in.Body.TaskID, User: u, Now: time.Now(), Zone: zone, Minutes: minutes})
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaTimes]{Body: &criaTimes{Times: *times}}, nil
}

func criaAIHoursRead(ctx context.Context, _ *struct{}) (*singleBody[criaHours], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	hours, err := findtime.HoursOf(s, u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaHours]{Body: &criaHours{Hours: *hours}}, nil
}

func criaAIHoursUpdate(ctx context.Context, in *criaAIHoursInput) (*singleBody[criaHours], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	hours := in.Body.Hours
	if err := findtime.SaveHours(u.ID, &hours); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaHours]{Body: &criaHours{Hours: hours}}, nil
}
