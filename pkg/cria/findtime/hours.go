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

// Package findtime finds times for a task: when everyone it is given to
// is free. Go works out the free times, from people's calendars, the
// tasks they have planned already and the hours they sleep and work. The
// language model only says which of those times suit the task best.
package findtime

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

// Hours are the hours of the day a person keeps free of tasks: those they
// sleep, and those they work. A time is minutes after midnight, where the
// person is. From and to the same: none. To before from: over midnight.
type Hours struct {
	UserID    int64  `xorm:"bigint not null pk" json:"-"`
	SleepFrom int    `xorm:"int not null" json:"sleep_from" minimum:"0" maximum:"1439" doc:"When you go to sleep, in minutes after midnight. No time for a task is suggested between this and sleep_to. The same as sleep_to: no such hours."`
	SleepTo   int    `xorm:"int not null" json:"sleep_to" minimum:"0" maximum:"1439" doc:"When you get up, in minutes after midnight. Earlier in the day than sleep_from when you sleep over midnight."`
	WorkFrom  int    `xorm:"int not null" json:"work_from" minimum:"0" maximum:"1439" doc:"When your work starts on a working day, in minutes after midnight. No time for a task is suggested between this and work_to on the days in work_days."`
	WorkTo    int    `xorm:"int not null" json:"work_to" minimum:"0" maximum:"1439" doc:"When your work ends, in minutes after midnight. Earlier than work_from for a shift over midnight, which counts for the day it starts on."`
	WorkDays  []int  `xorm:"json not null" json:"work_days" maxItems:"7" doc:"The days you work, 0 for Sunday to 6 for Saturday. Empty: no working hours are kept free."`
	Timezone  string `xorm:"varchar(64) not null default ''" json:"timezone" maxLength:"64" doc:"The IANA time zone the hours are in. Empty: the time zone of whoever asks for a time."`
	// SharedWith are the usernames of those who may have a time found for
	// a task that is given to this person, as the person wrote them. They
	// are not looked up: whether a name is someone's is not this person's
	// to learn here. Shared is what is kept of them: each name with when
	// the person first wrote it. A name counts for an account that was
	// there then, not for one made since.
	SharedWith []string `xorm:"-" json:"shared_with" maxItems:"50" doc:"The usernames of the people who may have a time found for a task that is given to you, or for something they could give you as a task (asking when you are both free), exactly as they are written. For them, your Google calendars, your tasks with a time and these hours count: they learn when you are free, and never why you are not. For anyone else nothing of yours is looked at. Empty, which it is until you name someone: nobody. The names are kept as sent and not checked: the answer doesn't say whether a name is someone's. A name counts for an account that was there when you first sent the name, not for one made later, however often the hours are saved since."`
	Shared     []Share  `xorm:"json not null 'shared_with'" json:"-"`
	// Version counts the writes of Shared: one is made only of the list
	// that was read, so that a save and a tying of a name at once don't
	// write over one another.
	Version int64 `xorm:"bigint not null default 0 'shared_version'" json:"-"`

	Created time.Time `xorm:"created not null" json:"-"`
	Updated time.Time `xorm:"updated not null" json:"-"`
}

// Share is a name a person shares their time with, and since when.
type Share struct {
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
	// UserID is whose the name was found to be, the first time someone
	// with it asked: from then on it is that account and no other, also
	// when another takes the name. 0 until then.
	UserID int64 `json:"user_id,omitempty"`
}

// TableName is the table's name.
func (*Hours) TableName() string { return "cria_hours" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20261222090000",
		Description: "Create cria_hours",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Hours{}) //nolint:forbidigo // a brand-new table
		},
	}})
	db.AddCriaTestTable((&Hours{}).TableName())

	// A deleted user's hours go with them. What others shared with them
	// is shared with a name: an account made later with that name has
	// none of it (see SharedWith).
	models.AddCriaUserDeleted(func(s *xorm.Session, userID int64) error {
		_, err := s.Where("user_id = ?", userID).Delete(&Hours{})
		return err
	})
}

// DefaultHours are the hours of someone who has said nothing: asleep from
// ten to seven, and no working hours.
func DefaultHours() *Hours {
	return &Hours{SleepFrom: 22 * 60, SleepTo: 7 * 60, WorkFrom: 9 * 60, WorkTo: 17 * 60, WorkDays: []int{}, SharedWith: []string{}}
}

// HoursOf are a person's hours: what they saved, or the default.
func HoursOf(s *xorm.Session, userID int64) (*Hours, error) {
	hours := &Hours{}
	has, err := s.Where("user_id = ?", userID).Get(hours)
	if err != nil {
		return nil, fmt.Errorf("the hours of user %d: %w", userID, err)
	}
	if !has {
		hours = DefaultHours()
		hours.UserID = userID
	}
	if hours.WorkDays == nil {
		hours.WorkDays = []int{}
	}
	hours.named()
	return hours, nil
}

// hoursOfAll are the hours those of ids have saved, by person. Someone
// who saved none is not in it.
func hoursOfAll(s *xorm.Session, ids []int64) (map[int64]*Hours, error) {
	var rows []*Hours
	if err := s.In("user_id", ids).Find(&rows); err != nil {
		return nil, fmt.Errorf("the hours of users %v: %w", ids, err)
	}
	out := make(map[int64]*Hours, len(rows))
	for _, row := range rows {
		if row.WorkDays == nil {
			row.WorkDays = []int{}
		}
		out[row.UserID] = row
	}
	return out, nil
}

// SaveHours saves a person's hours, in place of what they had.
func SaveHours(userID int64, hours *Hours) error {
	if err := hours.check(); err != nil {
		return err
	}
	hours.UserID = userID
	slices.Sort(hours.WorkDays)
	if err := hours.share(); err != nil {
		return err
	}
	added, err := saveSurely(hours)
	if err == nil || !added {
		return err
	}
	// Adding a row failed. Two first saves at once: the other made the row
	// this one found none of, and it is there now. Told by the row and not
	// by the words of the error, which not every database has name the table.
	s := db.NewReadSession()
	has, existErr := s.Where("user_id = ?", userID).Exist(&Hours{})
	s.Close()
	if existErr != nil || !has {
		return err
	}
	_, err = saveSurely(hours)
	return err
}

// saveSurely is saveHours, tried again from what is there when the list
// was written meanwhile, by a name being tied. One that is written every
// time fails with ErrHoursChanged.
func saveSurely(hours *Hours) (added bool, err error) {
	added, err = saveHours(hours)
	for tries := 0; errors.Is(err, errChanged) && tries < 3; tries++ {
		added, err = saveHours(hours)
	}
	if errors.Is(err, errChanged) {
		return false, &ErrHoursChanged{}
	}
	return added, err
}

// errChanged means the hours were written by someone else between their
// reading and their writing.
var errChanged = errors.New("the hours were changed meanwhile")

// saveHours writes hours, each try in a transaction of its own: one that
// failed can't be gone on with. added says that it was a row of its own
// the try was adding, for a person it found none of.
func saveHours(hours *Hours) (added bool, err error) {
	s, err := db.NewWriteSession()
	if err != nil {
		return false, fmt.Errorf("saving the hours of user %d: %w", hours.UserID, err)
	}
	defer s.Close()
	before := &Hours{}
	has, err := s.Where("user_id = ?", hours.UserID).Get(before)
	if err != nil {
		_ = s.Rollback()
		return false, fmt.Errorf("looking for the hours of user %d: %w", hours.UserID, err)
	}
	// A name that was there keeps its time: saving again names nobody anew.
	now := time.Now()
	hours.Shared = make([]Share, 0, len(hours.SharedWith))
	for _, name := range hours.SharedWith {
		share := Share{Name: name, Since: now}
		for _, was := range before.Shared {
			if was.Name == name {
				share = was
			}
		}
		hours.Shared = append(hours.Shared, share)
	}
	if has {
		var written int64
		hours.Version = before.Version + 1
		written, err = s.Where("user_id = ? AND shared_version = ?", hours.UserID, before.Version).
			Cols("sleep_from", "sleep_to", "work_from", "work_to", "work_days", "timezone", "shared_with", "shared_version").
			Update(hours)
		if err == nil && written == 0 {
			_ = s.Rollback()
			return false, errChanged
		}
	} else {
		hours.Version = 0
		_, err = s.Insert(hours)
	}
	if err != nil {
		_ = s.Rollback()
		return !has, fmt.Errorf("writing the hours of user %d: %w", hours.UserID, err)
	}
	if err := s.Commit(); err != nil {
		return !has, fmt.Errorf("saving the hours of user %d: %w", hours.UserID, err)
	}
	return !has, nil
}

// share puts the names the hours share with in order: each once, as
// written. Nobody is looked up.
func (h *Hours) share() error {
	names := []string{}
	for _, name := range h.SharedWith {
		name = strings.TrimSpace(name)
		if utf8.RuneCountInString(name) > maxUsername {
			return &ErrInvalidHours{Reason: fmt.Sprintf("a username has at most %d characters", maxUsername)}
		}
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) > MaxSharedWith {
		return &ErrInvalidHours{Reason: fmt.Sprintf("time is shared with at most %d people", MaxSharedWith)}
	}
	slices.Sort(names)
	h.SharedWith = names
	return nil
}

// maxUsername is how long a username can be.
const maxUsername = 250

// MaxSharedWith is how many people a person may share their time with.
const MaxSharedWith = 50

// check says what is wrong with hours as they were sent.
func (h *Hours) check() error {
	for _, minutes := range []int{h.SleepFrom, h.SleepTo, h.WorkFrom, h.WorkTo} {
		if minutes < 0 || minutes >= 24*60 {
			return &ErrInvalidHours{Reason: "a time is 0 to 1439 minutes after midnight"}
		}
	}
	if h.WorkDays == nil {
		h.WorkDays = []int{}
	}
	seen := map[int]bool{}
	for _, day := range h.WorkDays {
		if day < 0 || day > 6 || seen[day] {
			return &ErrInvalidHours{Reason: "a working day is 0 (Sunday) to 6 (Saturday), each once"}
		}
		seen[day] = true
	}
	if h.Timezone != "" {
		if _, err := schedule.ZoneNamed(h.Timezone); err != nil {
			return err
		}
	}
	return nil
}

// span is a stretch of time: from start up to, not including, end.
type span struct{ start, end time.Time }

// taken are the stretches between from and to that the hours keep free of
// tasks, for a person who is in zone unless their hours say where.
func (h *Hours) taken(from, to time.Time, zone *time.Location) []span {
	if h.Timezone != "" {
		// As it was checked when it was saved. One that is no place any more
		// (the list of places changes) leaves where who asks is.
		if own, err := schedule.ZoneNamed(h.Timezone); err == nil {
			zone = own
		} else {
			log.Errorf("[Cria AI] The time zone of user %d's hours is none any more: %s", h.UserID, err)
		}
	}
	var out []span
	// A stretch of the day before can reach into the first day.
	first := from.In(zone).AddDate(0, 0, -1)
	for day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, zone); day.Before(to); day = day.AddDate(0, 0, 1) {
		// By the wall clock of the day: an hour that a change of the clocks skips or repeats is the day's own.
		at := func(minutes int, next bool) time.Time {
			d := day
			if next {
				d = day.AddDate(0, 0, 1)
			}
			return time.Date(d.Year(), d.Month(), d.Day(), minutes/60, minutes%60, 0, 0, zone)
		}
		add := func(start, end int) {
			if start == end {
				return
			}
			each := span{at(start, false), at(end, end < start)}
			if each.end.After(from) && each.start.Before(to) {
				out = append(out, each)
			}
		}
		add(h.SleepFrom, h.SleepTo)
		if slices.Contains(h.WorkDays, int(day.Weekday())) {
			add(h.WorkFrom, h.WorkTo)
		}
	}
	return out
}

// sharesWith says whether the hours' person lets someone find a time for
// them: they wrote that person's username, and it was that person's when
// they first did. An account made since, with a name that came free,
// is not who they meant. first says that this is the first time someone
// with the name asks: who it is is to be kept (bind), so that an account
// that takes the name later is not them either. What is left is an
// account that an administrator of the server renames to a listed name
// before its person first asks: an administrator's own doing.
func (h *Hours) sharesWith(asker *user.User) (shares, first bool) {
	// A bot is none to share with: it has no days of its own to plan, and
	// its owner can give it another name, one that is on someone's list.
	if asker.IsBot() {
		return false, false
	}
	for _, share := range h.Shared {
		if share.Name != asker.Username {
			continue
		}
		if share.UserID != 0 {
			return share.UserID == asker.ID, false
		}
		return !asker.Created.After(share.Since), !asker.Created.After(share.Since)
	}
	return false, false
}

// bind keeps whose a name a person shares with was found to be.
func bind(ownerID int64, asker *user.User) error {
	return bindWith(ownerID, asker, nil)
}

// bindWith is bind, with something a test does between the reading of
// the hours and their writing.
func bindWith(ownerID int64, asker *user.User, between func()) error {
	failed := func(err error) error {
		return fmt.Errorf("the people user %d shares their time with: %w", ownerID, err)
	}
	r := db.NewReadSession()
	hours := &Hours{}
	has, err := r.Where("user_id = ?", ownerID).Get(hours)
	r.Close()
	if err != nil {
		return failed(err)
	}
	found := false
	for i, share := range hours.Shared {
		if share.Name == asker.Username && share.UserID == 0 {
			hours.Shared[i].UserID = asker.ID
			found = true
		}
	}
	if !has || !found {
		return nil
	}
	if between != nil {
		between()
	}
	s, err := db.NewWriteSession()
	if err != nil {
		return failed(err)
	}
	defer s.Close()
	// Only the list that was read: one that was saved or tied meanwhile is
	// left as it is, and the name is tied the next time its person asks.
	// When the hours were last saved stays what it was.
	read := hours.Version
	hours.Version++
	if _, err := s.Where("user_id = ? AND shared_version = ?", ownerID, read).Cols("shared_with", "shared_version").NoAutoTime().Update(hours); err != nil {
		_ = s.Rollback()
		return failed(err)
	}
	if err := s.Commit(); err != nil {
		return failed(err)
	}
	return nil
}

// named fills the names the API has from what is kept.
func (h *Hours) named() {
	h.SharedWith = make([]string, 0, len(h.Shared))
	for _, share := range h.Shared {
		h.SharedWith = append(h.SharedWith, share.Name)
	}
}
