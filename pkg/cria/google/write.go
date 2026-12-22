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
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/log"

	"xorm.io/xorm"
)

// Writing events: the events Cria makes for timed tasks, in their owner's
// primary calendar. What to write, and when, is pkg/cria/taskevents'.

// ErrEventGone is returned for an event the calendar doesn't have.
var ErrEventGone = errors.New("the calendar has no such event")

// ErrEventExists is returned when the calendar has, or had, an event with
// the id of a new one.
var ErrEventExists = errors.New("the calendar has an event with this id already")

// errEventChanged is returned for a write that named the state of the
// event it was made for, when the event changed at Google since.
var errEventChanged = errors.New("the event changed at Google")

// How often a change of guests is made again from a new reading of the
// event, when the event changed at Google between the reading and the
// write.
const guestWriteTries = 3

// OwnEvent is an event Cria makes.
type OwnEvent struct {
	// Chosen by Cria, see NewEventID.
	ID          string
	Title       string
	Description string
	Start, End  time.Time
	// IANA name of the zone the times are shown in; empty for UTC.
	TimeZone string
	// The task the event is for, kept in the event's TaskProperty.
	TaskID int64
	// A change of the event its guests are not mailed about.
	Quiet bool
}

// Written is what Google says of an event it stored.
type Written struct {
	Etag string
	// The event in Google Calendar's web UI.
	Link string
}

// writeTime bounds one change of an event, with its retries.
const writeTime = 30 * time.Second

// NewEventID makes an id for a new event: Google takes ids of the
// characters of base32hex, in lower case.
func NewEventID() (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return strings.ToLower(base32.HexEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)), nil
}

type writtenTime struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone,omitempty"`
}

type attendee map[string]any

type writtenEvent struct {
	ID          string       `json:"id,omitempty"`
	Status      string       `json:"status,omitempty"`
	Summary     *string      `json:"summary,omitempty"`
	Description *string      `json:"description,omitempty"`
	Start       *writtenTime `json:"start,omitempty"`
	End         *writtenTime `json:"end,omitempty"`
	Attendees   *[]attendee  `json:"attendees,omitempty"`
	Properties  *struct {
		Private map[string]string `json:"private"`
	} `json:"extendedProperties,omitempty"`
}

type storedEvent struct {
	Etag      string     `json:"etag"`
	HTMLLink  string     `json:"htmlLink"`
	Attendees []attendee `json:"attendees"`
}

func (e *OwnEvent) body() *writtenEvent {
	zone := e.TimeZone
	if zone == "" {
		zone = "UTC"
	}
	out := &writtenEvent{
		// A patch brings back an event that was deleted at Google.
		Status:      "confirmed",
		Summary:     &e.Title,
		Description: &e.Description,
		Start:       &writtenTime{DateTime: e.Start.UTC().Format(time.RFC3339), TimeZone: zone},
		End:         &writtenTime{DateTime: e.End.UTC().Format(time.RFC3339), TimeZone: zone},
	}
	out.Properties = &struct {
		Private map[string]string `json:"private"`
	}{Private: map[string]string{TaskProperty: strconv.FormatInt(e.TaskID, 10)}}
	return out
}

func invited(emails []string) *[]attendee {
	out := make([]attendee, 0, len(emails))
	for _, email := range emails {
		out = append(out, attendee{"email": email})
	}
	return &out
}

const ownEvents = "/calendars/primary/events"

// Invites and changes are mailed to the invited; marking an event done
// isn't.
var (
	tellAll  = url.Values{"sendUpdates": {"all"}, "fields": {"etag,htmlLink"}}
	tellNone = url.Values{"sendUpdates": {"none"}, "fields": {"etag,htmlLink"}}
)

// InsertEvent makes the event in the user's primary calendar and invites
// the given addresses. ErrEventExists when its id is taken.
func InsertEvent(ctx context.Context, userID int64, e *OwnEvent, invite []string) (*Written, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTime)
	defer cancel()
	body := e.body()
	body.ID = e.ID
	body.Attendees = invited(invite)
	stored := &storedEvent{}
	if err := write(ctx, userID, http.MethodPost, "a new event", ownEvents, tellAll, body, stored); err != nil {
		return nil, err
	}
	forgetEvents(userID)
	return &Written{Etag: stored.Etag, Link: link(stored.HTMLLink)}, nil
}

// GuestChange is a change of an event's guests.
type GuestChange struct {
	// The addresses to have as guests.
	Invite []string
	// Which of the guests the event has are to go. Other guests, and
	// what the guests answered, stay.
	Leave func(email string) bool
}

// UpdateEvent makes the event at Google as e says, and changes its guests
// if guests is given. ErrEventGone when the calendar doesn't have the
// event.
func UpdateEvent(ctx context.Context, userID int64, e *OwnEvent, guests *GuestChange) (*Written, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTime)
	defer cancel()
	path := ownEvents + "/" + url.PathEscape(e.ID)
	tell := tellAll
	if e.Quiet {
		tell = tellNone
	}
	stored := &storedEvent{}
	var err error
	if guests == nil {
		err = write(ctx, userID, http.MethodPatch, "an event", path, tell, e.body(), stored)
	} else {
		err = writeGuests(ctx, userID, path, tell, e, guests, stored)
	}
	if err != nil {
		return nil, err
	}
	forgetEvents(userID)
	return &Written{Etag: stored.Etag, Link: link(stored.HTMLLink)}, nil
}

// writeGuests writes the event with its guests changed. The guests are
// written as a whole, so they are read first, and the write names the state
// it was made for: a guest added in Google, or an answer to the invitation,
// that arrives in between is not written over. The write is then made again
// from a new reading, guestWriteTries times at most.
func writeGuests(ctx context.Context, userID int64, path string, tell url.Values, e *OwnEvent, guests *GuestChange, stored *storedEvent) error {
	for try := 1; ; try++ {
		now := &storedEvent{}
		if err := write(ctx, userID, http.MethodGet, "an event's guests", path, url.Values{"fields": {"etag,attendees"}}, nil, now); err != nil {
			return err
		}
		body := e.body()
		stay := make([]attendee, 0, len(now.Attendees)+len(guests.Invite))
		has := map[string]bool{}
		for _, guest := range now.Attendees {
			email, _ := guest["email"].(string)
			email = strings.ToLower(email)
			if guests.Leave(email) {
				continue
			}
			has[email] = true
			stay = append(stay, guest)
		}
		for _, email := range guests.Invite {
			if !has[strings.ToLower(email)] {
				stay = append(stay, attendee{"email": email})
			}
		}
		body.Attendees = &stay
		err := writeIf(ctx, userID, http.MethodPatch, "an event", path, tell, now.Etag, body, stored)
		if !errors.Is(err, errEventChanged) {
			return err
		}
		if try == guestWriteTries {
			// Still changing: for the caller to try again later.
			log.Errorf("[Cria Google] Writing an event for user %d: it changed at Google %d times while its guests were written", userID, try)
			return &ErrUnreachable{}
		}
	}
}

// AddressMark is a keyed hash of an address: enough to know the address
// again, without storing it.
func AddressMark(email string) (string, error) {
	key, err := derive("cria google invited address")
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(strings.ToLower(email)))
	return hex.EncodeToString(mac.Sum(nil)[:16]), nil
}

// RetitleEvent changes only the event's title, without telling its guests.
func RetitleEvent(ctx context.Context, userID int64, eventID, title string) error {
	ctx, cancel := context.WithTimeout(ctx, writeTime)
	defer cancel()
	path := ownEvents + "/" + url.PathEscape(eventID)
	if err := write(ctx, userID, http.MethodPatch, "an event's title", path, tellNone, &writtenEvent{Summary: &title}, &storedEvent{}); err != nil {
		return err
	}
	forgetEvents(userID)
	return nil
}

// DeleteEvent removes the event from the user's primary calendar and tells
// its guests. An event that is gone already is fine.
func DeleteEvent(ctx context.Context, userID int64, eventID string) error {
	ctx, cancel := context.WithTimeout(ctx, writeTime)
	defer cancel()
	path := ownEvents + "/" + url.PathEscape(eventID)
	err := write(ctx, userID, http.MethodDelete, "the end of an event", path, url.Values{"sendUpdates": {"all"}}, nil, nil)
	if err != nil && !errors.Is(err, ErrEventGone) {
		return err
	}
	forgetEvents(userID)
	return nil
}

// link is Google's link to an event, if it is one Cria can store.
func link(htmlLink string) string {
	if len(htmlLink) > maxEventLink {
		return ""
	}
	return htmlLink
}

// write changes something at the Calendar API as the user. It fails with
// the link's error when there is no token to call with, with ErrEventGone
// or ErrEventExists when Google says so, and with ErrUnreachable for no
// answer or any other refusal.
func write(ctx context.Context, userID int64, method, what, path string, query url.Values, body, into any) error {
	return writeIf(ctx, userID, method, what, path, query, "", body, into)
}

// writeIf is write for the event as it was when it had this etag: with
// errEventChanged when it changed since. Without an etag it is write.
func writeIf(ctx context.Context, userID int64, method, what, path string, query url.Values, etag string, body, into any) error {
	var sent []byte
	if body != nil {
		var err error
		if sent, err = json.Marshal(body); err != nil {
			return err
		}
	}
	// A second try with a new token when Google refuses the first, as for
	// reads.
	for try := 0; ; try++ {
		token, err := accessToken(ctx, userID)
		if err != nil {
			return err
		}
		status, reason, err := writeOnce(ctx, token, method, path, query, etag, sent, into)
		if err != nil {
			log.Errorf("[Cria Google] Writing %s for user %d: %s", what, userID, describeErr(err))
			return &ErrUnreachable{}
		}
		switch {
		case status == http.StatusUnauthorized && try == 0:
			dropToken(userID, token)
			continue
		case status == http.StatusOK || status == http.StatusCreated || status == http.StatusNoContent:
			return nil
		case status == http.StatusNotFound || status == http.StatusGone:
			return ErrEventGone
		case status == http.StatusConflict:
			return ErrEventExists
		case status == http.StatusPreconditionFailed && etag != "":
			return errEventChanged
		}
		log.Errorf("[Cria Google] Writing %s for user %d: %s", what, userID, refusal(status, reason))
		return &ErrUnreachable{}
	}
}

// writeOnce writes once. Of an answer that refuses the write it returns the
// status and Google's reason for it.
func writeOnce(ctx context.Context, token, method, path string, query url.Values, etag string, body []byte, into any) (int, string, error) {
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoints.calendar+path+"?"+query.Encode(), reader)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if etag != "" {
		req.Header.Set("If-Match", etag)
	}
	resp, err := httpClient().Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return resp.StatusCode, reasonOf(resp.Body), nil
	}
	if into == nil || (resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated) {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return resp.StatusCode, "", nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into); err != nil {
		return 0, "", err
	}
	return resp.StatusCode, "", nil
}

// Link is a user's link, as far as writing for them goes.
type Link struct {
	// The Google account's address: where its invitations go.
	Email string
	// Google stopped accepting the link.
	NeedsRelink bool
	LinkedAt    time.Time
}

// Links reads which of the users have a Google account linked.
func Links(s *xorm.Session, userIDs []int64) (map[int64]*Link, error) {
	out := map[int64]*Link{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var accounts []*Account
	if err := s.In("user_id", userIDs).Cols("user_id", "email", "expired", "created").Find(&accounts); err != nil {
		return nil, err
	}
	for _, account := range accounts {
		out[account.UserID] = &Link{Email: account.Email, NeedsRelink: account.Expired, LinkedAt: account.Created}
	}
	return out, nil
}

// LinkedEvent is dispatched after a user linked a Google account, also
// when it replaces another.
type LinkedEvent struct {
	UserID int64 `json:"user_id"`
}

// Name defines the name for LinkedEvent
func (*LinkedEvent) Name() string { return "cria.google.linked" }

var unlinking []func(s *xorm.Session, userID int64, email string) error

// OnUnlinking registers a function that runs in the transaction that
// removes a user's link, when they unlink and when they are deleted, with
// the address of the account that was linked. Call it only from an init()
// function.
func OnUnlinking(f func(s *xorm.Session, userID int64, email string) error) {
	unlinking = append(unlinking, f)
}

func isUnlinking(s *xorm.Session, userID int64, email string) error {
	for _, f := range unlinking {
		if err := f(s, userID, email); err != nil {
			return err
		}
	}
	return nil
}
