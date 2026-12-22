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
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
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
	Timezone  string `xorm:"varchar(100) not null default ''" json:"timezone" maxLength:"64" doc:"The IANA time zone the hours are in. Empty: the time zone of whoever asks for a time."`
	// SharedWith are the usernames of those who may have a time found for
	// a task that is given to this person, and SharedIDs who they are.
	SharedWith []string `xorm:"-" json:"shared_with" maxItems:"50" doc:"The usernames of the people who may have a time found for a task that is given to you. For them, your Google calendars, your tasks with a time and these hours count: they learn when you are free, and never why you are not. For anyone else nothing of yours is looked at. Empty, which it is until you name someone: nobody."`
	SharedIDs  []int64  `xorm:"json not null 'shared_ids'" json:"-"`

	Created time.Time `xorm:"created not null" json:"-"`
	Updated time.Time `xorm:"updated not null" json:"-"`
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

	// A deleted user's hours go with them, and so does what others shared
	// with them: nobody who comes after is to have it.
	models.AddCriaUserDeleted(func(s *xorm.Session, userID int64) error {
		if _, err := s.Where("user_id = ?", userID).Delete(&Hours{}); err != nil {
			return err
		}
		return unshare(s, userID)
	})
}

// DefaultHours are the hours of someone who has said nothing: asleep from
// ten to seven, and no working hours.
func DefaultHours() *Hours {
	return &Hours{SleepFrom: 22 * 60, SleepTo: 7 * 60, WorkFrom: 9 * 60, WorkTo: 17 * 60, WorkDays: []int{}, SharedWith: []string{}, SharedIDs: []int64{}}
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
	hours.SharedWith = []string{}
	if len(hours.SharedIDs) > 0 {
		// Someone who is no longer there is none to share with.
		people, err := user.GetUsersByIDs(s, hours.SharedIDs)
		if err != nil {
			return nil, fmt.Errorf("those user %d shares their time with: %w", userID, err)
		}
		for _, person := range people {
			hours.SharedWith = append(hours.SharedWith, person.Username)
		}
		slices.Sort(hours.SharedWith)
	}
	return hours, nil
}

// unshare takes a person out of everyone's list of those they share
// their time with.
func unshare(s *xorm.Session, userID int64) error {
	// The list is JSON in a text column: rows that may have the id are
	// found by its digits, and Go says which do.
	var rows []*Hours
	if err := s.Where("shared_ids LIKE ?", "%"+strconv.FormatInt(userID, 10)+"%").Find(&rows); err != nil {
		return fmt.Errorf("those who share their time with user %d: %w", userID, err)
	}
	for _, row := range rows {
		if !slices.Contains(row.SharedIDs, userID) {
			continue
		}
		row.SharedIDs = slices.DeleteFunc(row.SharedIDs, func(id int64) bool { return id == userID })
		if _, err := s.Where("user_id = ?", row.UserID).Cols("shared_ids").Update(row); err != nil {
			return fmt.Errorf("the people user %d shares their time with: %w", row.UserID, err)
		}
	}
	return nil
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
	added, err := saveHours(hours)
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
	_, err = saveHours(hours)
	return err
}

// saveHours writes hours, each try in a transaction of its own: one that
// failed can't be gone on with. added says that it was a row of its own
// the try was adding, for a person it found none of.
func saveHours(hours *Hours) (added bool, err error) {
	s, err := db.NewWriteSession()
	if err != nil {
		return false, fmt.Errorf("saving the hours of user %d: %w", hours.UserID, err)
	}
	defer s.Close()
	has, err := s.Where("user_id = ?", hours.UserID).Exist(&Hours{})
	if err != nil {
		_ = s.Rollback()
		return false, fmt.Errorf("looking for the hours of user %d: %w", hours.UserID, err)
	}
	if has {
		_, err = s.Where("user_id = ?", hours.UserID).
			Cols("sleep_from", "sleep_to", "work_from", "work_to", "work_days", "timezone", "shared_ids").
			Update(hours)
	} else {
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

// share finds the people the hours name as those to share with: each has
// to be someone. The person themself is none to share with.
func (h *Hours) share() error {
	names := []string{}
	for _, name := range h.SharedWith {
		if name = strings.TrimSpace(name); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) > MaxSharedWith {
		return &ErrInvalidHours{Reason: fmt.Sprintf("time is shared with at most %d people", MaxSharedWith)}
	}
	h.SharedWith, h.SharedIDs = []string{}, []int64{}
	if len(names) == 0 {
		return nil
	}
	s := db.NewReadSession()
	defer s.Close()
	people, err := user.GetUsersByUsername(s, names, false)
	if err != nil {
		return fmt.Errorf("the people user %d shares their time with: %w", h.UserID, err)
	}
	// A name is someone's as it is written, capitals too: what a database
	// that takes capitals lightly found besides is not asked for.
	found := map[string]*user.User{}
	for _, person := range people {
		found[person.Username] = person
	}
	for _, name := range names {
		person := found[name]
		if person == nil {
			return &ErrInvalidHours{Reason: "nobody here has the username " + strconv.Quote(name)}
		}
		if person.ID == h.UserID || slices.Contains(h.SharedIDs, person.ID) {
			continue
		}
		h.SharedIDs = append(h.SharedIDs, person.ID)
		h.SharedWith = append(h.SharedWith, person.Username)
	}
	slices.Sort(h.SharedWith)
	slices.Sort(h.SharedIDs)
	return nil
}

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
		if own, err := time.LoadLocation(h.Timezone); err == nil {
			zone = own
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
