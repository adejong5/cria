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

package caldavtests

import (
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/schedule"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func criaTaskByUID(t *testing.T, uid string) *models.Task {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	task := &models.Task{}
	has, err := s.Where("uid = ?", uid).Get(task)
	require.NoError(t, err)
	require.True(t, has, "task %s", uid)
	return task
}

func criaScheduleOf(t *testing.T, uid string) *schedule.Schedule {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	sch, err := schedule.Get(s, criaTaskByUID(t, uid).ID)
	require.NoError(t, err)
	return sch
}

// Saves a schedule the way the API does.
func criaSaveSchedule(t *testing.T, sch *schedule.Schedule) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	require.NoError(t, schedule.Save(s, &user.User{ID: 15}, sch))
	require.NoError(t, s.Commit())
}

// The object's lines, as a client reads them.
func criaGetLines(t *testing.T, e *echo.Echo, path string) []string {
	t.Helper()
	rec := caldavGET(t, e, path)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return strings.Split(strings.ReplaceAll(rec.Body.String(), "\r\n", "\n"), "\n")
}

// Every PUT in these tests must answer with the ETag the server then serves
// for the object, or with none: a client that stores another one fails its
// next conditional write.
func criaPut(t *testing.T, e *echo.Echo, path, body string) {
	t.Helper()
	rec := caldavPUT(t, e, path, body)
	require.Contains(t, []int{http.StatusCreated, http.StatusNoContent}, rec.Code, rec.Body.String())
	if answered := rec.Header().Get("ETag"); answered != "" {
		served := caldavGET(t, e, path)
		require.Equal(t, http.StatusOK, served.Code, served.Body.String())
		assert.Equal(t, served.Header().Get("ETag"), answered, "the PUT's ETag is the one GET serves")
	}
}

func TestCriaScheduleExport(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-export", "/dav/projects/36/cria-export.ics"
	due := time.Date(2027, time.March, 10, 3, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Water the plants").Due(due).Build())
	id := criaTaskByUID(t, uid).ID

	t.Run("a timed task is written as before", func(t *testing.T) {
		lines := criaGetLines(t, e, path)
		assert.Contains(t, lines, "DUE:20270310T030000Z")
		assert.NotContains(t, strings.Join(lines, "\n"), "RRULE")
	})

	t.Run("a rule is written as RRULE", func(t *testing.T) {
		criaSaveSchedule(t, &schedule.Schedule{TaskID: id, HasTime: true, Rule: "FREQ=WEEKLY;BYDAY=MO,TH", Timezone: "UTC"})
		lines := criaGetLines(t, e, path)
		assert.Contains(t, lines, "RRULE:FREQ=WEEKLY;BYDAY=MO,TH")
		assert.Contains(t, lines, "DUE:20270310T030000Z")
	})

	t.Run("an all-day task is written as a date, in the schedule's time zone", func(t *testing.T) {
		criaSaveSchedule(t, &schedule.Schedule{TaskID: id, HasTime: false, Timezone: "America/New_York"})
		lines := criaGetLines(t, e, path)
		assert.Contains(t, lines, "DUE;VALUE=DATE:20270309", "03:00 UTC is still the 9th in New York")
		assert.NotContains(t, strings.Join(lines, "\n"), "RRULE", "the rule was removed")
	})

	t.Run("a schedule change through the API reaches clients that sync", func(t *testing.T) {
		s := db.NewSession()
		defer s.Close()
		old := time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
		_, err := s.Exec("UPDATE tasks SET updated = ? WHERE id = ?", old, id)
		require.NoError(t, err)
		require.NoError(t, s.Commit())

		criaSaveSchedule(t, &schedule.Schedule{TaskID: id, HasTime: true, Timezone: "UTC"})
		assert.True(t, criaTaskByUID(t, uid).Updated.After(old))
	})
}

func TestCriaScheduleImport(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-import", "/dav/projects/36/cria-import.ics"
	due := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)

	t.Run("a new object with a rule and a time", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Take out the bins").Due(due).Rrule("FREQ=WEEKLY;BYDAY=WE").Build())
		sch := criaScheduleOf(t, uid)
		assert.Equal(t, "FREQ=WEEKLY;BYDAY=WE", sch.Rule)
		assert.True(t, sch.HasTime)

		lines := criaGetLines(t, e, path)
		assert.Contains(t, lines, "RRULE:FREQ=WEEKLY;BYDAY=WE")
		assert.Contains(t, lines, "DUE:20270310T090000Z")
	})

	t.Run("a changed rule and an all-day date replace them", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Take out the bins").ExtraProp("DUE;VALUE=DATE:20270312").Rrule("FREQ=MONTHLY;BYDAY=2FR").Build())
		sch := criaScheduleOf(t, uid)
		assert.Equal(t, "FREQ=MONTHLY;BYDAY=+2FR", sch.Rule)
		assert.False(t, sch.HasTime)

		lines := criaGetLines(t, e, path)
		assert.Contains(t, lines, "RRULE:FREQ=MONTHLY;BYDAY=+2FR")
		assert.Contains(t, lines, "DUE;VALUE=DATE:20270312")
	})

	t.Run("sending the object back untouched changes nothing", func(t *testing.T) {
		before := criaTaskByUID(t, uid)
		criaPut(t, e, path, NewVTodo(uid, "Take out the bins").ExtraProp("DUE;VALUE=DATE:20270312").Rrule("FREQ=MONTHLY;BYDAY=+2FR").Build())
		after := criaTaskByUID(t, uid)
		assert.True(t, before.DueDate.Equal(after.DueDate), "the stored time of an all-day task is kept")
		// The task's updated time isn't compared: upstream's task update
		// moves it on every PUT, changed or not.
		sch := criaScheduleOf(t, uid)
		assert.Equal(t, "FREQ=MONTHLY;BYDAY=+2FR", sch.Rule)
		assert.False(t, sch.HasTime)
	})

	t.Run("a rule Cria doesn't support is not stored, and the write still succeeds", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Take out the bins").ExtraProp("DUE;VALUE=DATE:20270312").Rrule("FREQ=HOURLY").Build())
		assert.Equal(t, "FREQ=MONTHLY;BYDAY=+2FR", criaScheduleOf(t, uid).Rule)
		assert.Contains(t, criaGetLines(t, e, path), "RRULE:FREQ=MONTHLY;BYDAY=+2FR", "the next read shows what was kept")
	})

	t.Run("a rule that is too long is not stored either", func(t *testing.T) {
		days := make([]string, 0, 366)
		for day := 1; day <= 366; day++ {
			days = append(days, strconv.Itoa(day))
		}
		criaPut(t, e, path, NewVTodo(uid, "Take out the bins").ExtraProp("DUE;VALUE=DATE:20270312").Rrule("FREQ=YEARLY;BYYEARDAY="+strings.Join(days, ",")).Build())
		assert.Equal(t, "FREQ=MONTHLY;BYDAY=+2FR", criaScheduleOf(t, uid).Rule)
	})

	t.Run("no RRULE keeps the rule, and a time makes the task timed", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Take out the bins").Due(due).Build())
		sch := criaScheduleOf(t, uid)
		assert.Equal(t, "FREQ=MONTHLY;BYDAY=+2FR", sch.Rule)
		assert.True(t, sch.HasTime)
		assert.Contains(t, criaGetLines(t, e, path), "RRULE:FREQ=MONTHLY;BYDAY=+2FR")
	})

	t.Run("an all-day date is a day in the schedule's time zone", func(t *testing.T) {
		criaSaveSchedule(t, &schedule.Schedule{TaskID: criaTaskByUID(t, uid).ID, HasTime: true, Timezone: "America/New_York"})
		criaPut(t, e, path, NewVTodo(uid, "Take out the bins").ExtraProp("DUE;VALUE=DATE:20270312").Build())
		newYork, err := time.LoadLocation("America/New_York")
		require.NoError(t, err)
		assert.True(t, criaTaskByUID(t, uid).DueDate.Equal(time.Date(2027, time.March, 12, 0, 0, 0, 0, newYork)))
		assert.Contains(t, criaGetLines(t, e, path), "DUE;VALUE=DATE:20270312")
	})
}

// Upstream's own repeat is written as an RRULE too. A client that sends it
// back as it got it must not turn it into a Cria rule.
func TestCriaScheduleLeavesUpstreamRepeatAlone(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-upstream-repeat", "/dav/projects/36/cria-upstream-repeat.ics"
	due := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Stretch").Due(due).Build())

	s := db.NewSession()
	defer s.Close()
	_, err := s.Where("uid = ?", uid).Cols("repeat_after").Update(&models.Task{RepeatAfter: 7 * 24 * 3600})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	require.Contains(t, criaGetLines(t, e, path), "RRULE:FREQ=WEEKLY;INTERVAL=1")

	criaPut(t, e, path, NewVTodo(uid, "Stretch more").Due(due).Rrule("FREQ=WEEKLY;INTERVAL=1").Build())
	assert.Equal(t, int64(7*24*3600), criaTaskByUID(t, uid).RepeatAfter)
	assert.Empty(t, criaScheduleOf(t, uid).Rule)

	t.Run("nor when its parts come back in another order", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Stretch most").Due(due).Rrule("INTERVAL=1;FREQ=WEEKLY").Build())
		assert.Equal(t, int64(7*24*3600), criaTaskByUID(t, uid).RepeatAfter)
		assert.Empty(t, criaScheduleOf(t, uid).Rule)
	})

	t.Run("a changed rule becomes a Cria rule and clears upstream's repeat", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Stretch more").Due(due).Rrule("FREQ=WEEKLY;BYDAY=MO,WE,FR").Build())
		assert.Zero(t, criaTaskByUID(t, uid).RepeatAfter)
		assert.Equal(t, "FREQ=WEEKLY;BYDAY=MO,WE,FR", criaScheduleOf(t, uid).Rule)
	})
}

func TestCriaScheduleCompletingOverCalDAV(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-complete", "/dav/projects/36/cria-complete.ics"
	// Far ahead, so the next occurrence doesn't depend on today's date.
	due := time.Date(2090, time.March, 6, 9, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Pay rent").Due(due).Rrule("FREQ=MONTHLY;COUNT=3").Build())

	criaPut(t, e, path, NewVTodo(uid, "Pay rent").Due(due).Rrule("FREQ=MONTHLY;COUNT=3").
		Status("COMPLETED").Completed(time.Now()).Build())

	task := criaTaskByUID(t, uid)
	assert.False(t, task.Done, "reopened")
	assert.True(t, task.DueDate.Equal(time.Date(2090, time.April, 6, 9, 0, 0, 0, time.UTC)), "at the next occurrence, got %s", task.DueDate)

	lines := criaGetLines(t, e, path)
	assert.Contains(t, lines, "STATUS:NEEDS-ACTION")
	assert.Contains(t, lines, "DUE:20900406T090000Z")
	assert.Contains(t, lines, "RRULE:FREQ=MONTHLY;COUNT=2", "one fewer to go")
}

// Without a DUE there is nothing to say about the time, so an unsupported
// rule on its own stores no schedule, and the task stays written as before.
func TestCriaScheduleUnsupportedRuleWithoutADue(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-hourly", "/dav/projects/36/cria-hourly.ics"
	criaPut(t, e, path, NewVTodo(uid, "Check the oven").Rrule("FREQ=HOURLY").Build())

	s := db.NewSession()
	defer s.Close()
	stored, err := s.Where("task_id = ?", criaTaskByUID(t, uid).ID).Count(&schedule.Schedule{})
	require.NoError(t, err)
	assert.Zero(t, stored)

	criaPut(t, e, path, NewVTodo(uid, "Check the oven again").Rrule("FREQ=HOURLY").Build())
	stored, err = s.Where("task_id = ?", criaTaskByUID(t, uid).ID).Count(&schedule.Schedule{})
	require.NoError(t, err)
	assert.Zero(t, stored, "on an update too")
}

// Saving the schedule moves the task's updated time after the task itself was
// stored. The ETag a PUT answers with must be the one the server then serves.
func TestCriaSchedulePutAnswersWithTheStoredETag(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-etag", "/dav/projects/36/cria-etag.ics"
	due := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Feed the cat").Due(due).Build())

	// An older task, so the save's new updated time differs from the stored one.
	s := db.NewSession()
	defer s.Close()
	_, err := s.Exec("UPDATE tasks SET updated = ? WHERE uid = ?", time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC), uid)
	require.NoError(t, err)
	require.NoError(t, s.Commit())

	rec := caldavPUT(t, e, path, NewVTodo(uid, "Feed the cat").Due(due).Rrule("FREQ=DAILY").Build())
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	answered := rec.Header().Get("ETag")
	require.NotEmpty(t, answered)

	served := caldavGET(t, e, path)
	require.Equal(t, http.StatusOK, served.Code)
	assert.Equal(t, served.Header().Get("ETag"), answered)
}

// Every way a client reads the task must write it with its schedule: a
// listing, a first sync and a later sync all serve the ETag that GET serves.
func TestCriaScheduleIsWrittenOnEveryReadPath(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-paths", "/dav/projects/36/cria-paths.ics"
	due := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Change the filter").Due(due).Build())

	rec := caldavREPORT(t, e, "/dav/projects/36", syncCollection(""))
	require.Equal(t, http.StatusMultiStatus, rec.Code, rec.Body.String())
	var first struct {
		SyncToken string `xml:"sync-token"`
	}
	require.NoError(t, xml.Unmarshal(rec.Body.Bytes(), &first))

	criaSaveSchedule(t, &schedule.Schedule{TaskID: criaTaskByUID(t, uid).ID, HasTime: true, Rule: "FREQ=MONTHLY", Timezone: "UTC"})
	served := caldavGET(t, e, path)
	require.Equal(t, http.StatusOK, served.Code)
	require.Contains(t, served.Body.String(), "RRULE:FREQ=MONTHLY")
	etag := strings.Trim(served.Header().Get("ETag"), `"`)
	require.NotEmpty(t, etag)

	for name, body := range map[string]string{
		"a first sync": syncCollection(""),
		"a later sync": syncCollection(first.SyncToken),
		"a listing":    `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><D:getetag/></D:prop><C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VTODO"/></C:comp-filter></C:filter></C:calendar-query>`,
	} {
		rec := caldavREPORT(t, e, "/dav/projects/36", body)
		require.Equal(t, http.StatusMultiStatus, rec.Code, "%s: %s", name, rec.Body.String())
		assert.Contains(t, rec.Body.String(), etag, name)
	}
}

// RFC 5545 wants DUE, DTSTART and a rule's UNTIL to be of one type, so an
// all-day task is written with dates throughout.
func TestCriaScheduleAllDayTaskIsWrittenWithDatesThroughout(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-all-day", "/dav/projects/36/cria-all-day.ics"
	start := time.Date(2027, time.March, 8, 14, 30, 0, 0, time.UTC)
	due := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Paint the fence").DtStart(start).Due(due).Build())
	criaSaveSchedule(t, &schedule.Schedule{TaskID: criaTaskByUID(t, uid).ID, HasTime: false, Rule: "FREQ=WEEKLY;UNTIL=20270601T180000Z", Timezone: "UTC"})

	lines := criaGetLines(t, e, path)
	assert.Contains(t, lines, "DTSTART;VALUE=DATE:20270308")
	assert.Contains(t, lines, "DUE;VALUE=DATE:20270310")
	assert.Contains(t, lines, "RRULE:FREQ=WEEKLY;UNTIL=20270601")

	t.Run("sent back as written, nothing changes", func(t *testing.T) {
		before := criaTaskByUID(t, uid)
		criaPut(t, e, path, NewVTodo(uid, "Paint the fence").
			ExtraProp("DTSTART;VALUE=DATE:20270308").ExtraProp("DUE;VALUE=DATE:20270310").
			Rrule("FREQ=WEEKLY;UNTIL=20270601").Build())
		after := criaTaskByUID(t, uid)
		assert.True(t, before.StartDate.Equal(after.StartDate), "the stored start time is kept")
		assert.True(t, before.DueDate.Equal(after.DueDate))
		assert.Equal(t, "FREQ=WEEKLY;UNTIL=20270601T180000Z", criaScheduleOf(t, uid).Rule)
	})

	t.Run("a new last day is stored", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Paint the fence").
			ExtraProp("DTSTART;VALUE=DATE:20270308").ExtraProp("DUE;VALUE=DATE:20270310").
			Rrule("FREQ=WEEKLY;UNTIL=20270701").Build())
		assert.Contains(t, criaGetLines(t, e, path), "RRULE:FREQ=WEEKLY;UNTIL=20270701")
	})
}

// Many clients complete a task by sending back little more than its status.
// That must repeat the task, not end its repeat.
func TestCriaScheduleCompletingWithOnlyAStatus(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-status-only", "/dav/projects/36/cria-status-only.ics"
	due := time.Date(2090, time.March, 6, 9, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Pay rent").Due(due).Rrule("FREQ=MONTHLY").Build())

	rec := caldavPUT(t, e, path, NewVTodo(uid, "Pay rent").Status("COMPLETED").Build())
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.NotEmpty(t, rec.Header().Get("ETag"))
	assert.Equal(t, caldavGET(t, e, path).Header().Get("ETag"), rec.Header().Get("ETag"), "the PUT's ETag is the one GET serves")

	task := criaTaskByUID(t, uid)
	assert.False(t, task.Done, "reopened")
	assert.True(t, task.DueDate.Equal(time.Date(2090, time.April, 6, 9, 0, 0, 0, time.UTC)), "at the next occurrence, got %s", task.DueDate)
	sch := criaScheduleOf(t, uid)
	assert.Equal(t, "FREQ=MONTHLY", sch.Rule, "the rule is kept")
	assert.True(t, sch.HasTime, "and so is the time")
	assert.Contains(t, criaGetLines(t, e, path), "RRULE:FREQ=MONTHLY")
}

// The stored rule can stop fitting the due date. A PUT that then changes only
// the time of day must still succeed: it leaves the rule as it is.
func TestCriaSchedulePutWithAStalledRule(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-stalled", "/dav/projects/36/cria-stalled.ics"
	const everyMarch = "FREQ=MONTHLY;INTERVAL=12;BYMONTH=3"
	criaPut(t, e, path, NewVTodo(uid, "Service the boiler").Due(time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)).Rrule(everyMarch).Build())
	require.Equal(t, everyMarch, criaScheduleOf(t, uid).Rule)

	// The due date moves to May, and the task becomes all-day, in one PUT.
	criaPut(t, e, path, NewVTodo(uid, "Service the boiler").ExtraProp("DUE;VALUE=DATE:20270510").Rrule(everyMarch).Build())
	sch := criaScheduleOf(t, uid)
	assert.Equal(t, everyMarch, sch.Rule)
	assert.False(t, sch.HasTime)
	assert.Contains(t, criaGetLines(t, e, path), "DUE;VALUE=DATE:20270510")
}

// A rule's UNTIL is read in the schedule's time zone, not in UTC: the last
// day a client names is the last day stored and written back.
func TestCriaScheduleUntilInTheScheduleTimeZone(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-until-zone", "/dav/projects/36/cria-until-zone.ics"
	criaPut(t, e, path, NewVTodo(uid, "Mow the lawn").Due(time.Date(2027, time.June, 1, 16, 0, 0, 0, time.UTC)).Build())
	id := criaTaskByUID(t, uid).ID

	t.Run("an all-day task", func(t *testing.T) {
		criaSaveSchedule(t, &schedule.Schedule{TaskID: id, HasTime: false, Timezone: "America/New_York"})
		criaPut(t, e, path, NewVTodo(uid, "Mow the lawn").ExtraProp("DUE;VALUE=DATE:20270601").Rrule("FREQ=WEEKLY;UNTIL=20270701").Build())

		assert.Equal(t, "FREQ=WEEKLY;UNTIL=20270701T040000Z", criaScheduleOf(t, uid).Rule, "midnight on 1 July in New York")
		assert.Contains(t, criaGetLines(t, e, path), "RRULE:FREQ=WEEKLY;UNTIL=20270701")
	})

	t.Run("a timed task with a local UNTIL", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Mow the lawn").Due(time.Date(2027, time.June, 1, 16, 0, 0, 0, time.UTC)).Rrule("FREQ=WEEKLY;UNTIL=20270801T120000").Build())
		assert.Equal(t, "FREQ=WEEKLY;UNTIL=20270801T160000Z", criaScheduleOf(t, uid).Rule, "noon in New York")
	})

	// The same digits as the stored UTC time, but local: a different moment,
	// so a real change.
	t.Run("a local UNTIL that differs from the stored one only by the zone", func(t *testing.T) {
		criaPut(t, e, path, NewVTodo(uid, "Mow the lawn").Due(time.Date(2027, time.June, 1, 16, 0, 0, 0, time.UTC)).Rrule("FREQ=WEEKLY;UNTIL=20270801T160000").Build())
		assert.Equal(t, "FREQ=WEEKLY;UNTIL=20270801T200000Z", criaScheduleOf(t, uid).Rule, "16:00 in New York")
	})
}

// "All-day" is about the due date. A task with a rule and a start but no due
// date keeps the time of its start.
func TestCriaScheduleStartWithoutADueKeepsItsTime(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-start-only", "/dav/projects/36/cria-start-only.ics"
	start := time.Date(2027, time.March, 8, 14, 30, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Stand-up").DtStart(start).Duration("PT30M").Rrule("FREQ=WEEKLY").Build())
	require.Equal(t, "FREQ=WEEKLY", criaScheduleOf(t, uid).Rule)

	lines := criaGetLines(t, e, path)
	assert.Contains(t, lines, "DTSTART:20270308T143000Z")
	assert.Contains(t, lines, "RRULE:FREQ=WEEKLY")
	assert.NotContains(t, strings.Join(lines, "\n"), "VALUE=DATE")
}

// An all-day task always has a due date, and a VTODO with a DUE carries no
// DURATION. So an all-day task with a start and an end is written without a
// duration, and its end survives being sent back as written.
func TestCriaScheduleAllDayTaskWithAStartAndAnEnd(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-all-day-end", "/dav/projects/36/cria-all-day-end.ics"
	start := time.Date(2027, time.March, 8, 14, 30, 0, 0, time.UTC)
	end := time.Date(2027, time.March, 8, 17, 0, 0, 0, time.UTC)
	due := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Paint the fence").DtStart(start).Due(due).Build())

	s := db.NewSession()
	defer s.Close()
	_, err := s.Where("uid = ?", uid).Cols("end_date").Update(&models.Task{EndDate: end})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	criaSaveSchedule(t, &schedule.Schedule{TaskID: criaTaskByUID(t, uid).ID, HasTime: false, Timezone: "UTC"})

	lines := criaGetLines(t, e, path)
	assert.Contains(t, lines, "DTSTART;VALUE=DATE:20270308")
	assert.Contains(t, lines, "DUE;VALUE=DATE:20270310")
	assert.NotContains(t, strings.Join(lines, "\n"), "DURATION")

	criaPut(t, e, path, NewVTodo(uid, "Paint the fence").
		ExtraProp("DTSTART;VALUE=DATE:20270308").ExtraProp("DUE;VALUE=DATE:20270310").Build())
	task := criaTaskByUID(t, uid)
	assert.True(t, task.StartDate.Equal(start), "start %s", task.StartDate)
	assert.True(t, task.EndDate.Equal(end), "end %s", task.EndDate)
	assert.True(t, task.DueDate.Equal(due), "due %s", task.DueDate)
}

// A task without a stored schedule is written with its time, as upstream
// writes it. A client sending that back says nothing new about the task: it
// stores no schedule. Another time, or a date, does.
func TestCriaScheduleDueSentBackAsWrittenStoresNothing(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-plain-due", "/dav/projects/36/cria-plain-due.ics"
	due := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)
	stored := func() int64 {
		s := db.NewSession()
		defer s.Close()
		n, err := s.Where("task_id = ?", criaTaskByUID(t, uid).ID).Count(&schedule.Schedule{})
		require.NoError(t, err)
		return n
	}

	criaPut(t, e, path, NewVTodo(uid, "Water the plants").Due(due).Build())
	require.EqualValues(t, 1, stored(), "a new task with a time is timed")

	// As a task made in Cria without a schedule.
	s := db.NewSession()
	_, err := s.Where("task_id = ?", criaTaskByUID(t, uid).ID).Delete(&schedule.Schedule{})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()
	require.Contains(t, criaGetLines(t, e, path), "DUE:20270310T090000Z")

	criaPut(t, e, path, NewVTodo(uid, "Water the plants").Due(due).Status("COMPLETED").Build())
	assert.Zero(t, stored(), "the same DUE back, with the task checked off")

	// Checked off while it repeats upstream's way: the due date moves on, but
	// the client's DUE was the one it was given.
	s = db.NewSession()
	_, err = s.Where("uid = ?", uid).Cols("repeat_after", "done").Update(&models.Task{RepeatAfter: 7 * 24 * 3600})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	s.Close()
	criaPut(t, e, path, NewVTodo(uid, "Water the plants").Due(due).Rrule("FREQ=WEEKLY;INTERVAL=1").Status("COMPLETED").Build())
	require.True(t, criaTaskByUID(t, uid).DueDate.Equal(due.AddDate(0, 0, 7)), "repeated: %s", criaTaskByUID(t, uid).DueDate)
	assert.Zero(t, stored(), "checking off a repeating task")
	due = due.AddDate(0, 0, 7)

	criaPut(t, e, path, NewVTodo(uid, "Water the plants").Due(due.Add(time.Hour)).Build())
	require.EqualValues(t, 1, stored(), "another time")
	assert.True(t, criaScheduleOf(t, uid).HasTime)
}

// Upstream's repeat counts in seconds from the stored time. A task that
// repeats that way in other than whole days is written with its time even if
// its schedule says all-day: a date with an hourly rule is not valid.
func TestCriaScheduleAllDayWithAnHourlyUpstreamRepeatIsWrittenTimed(t *testing.T) {
	e := setupTestEnv(t)
	const uid, path = "cria-hourly", "/dav/projects/36/cria-hourly.ics"
	criaPut(t, e, path, NewVTodo(uid, "Check the oven").Due(time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)).Build())

	s := db.NewSession()
	defer s.Close()
	_, err := s.Where("uid = ?", uid).Cols("repeat_after").Update(&models.Task{RepeatAfter: 6 * 3600})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	criaSaveSchedule(t, &schedule.Schedule{TaskID: criaTaskByUID(t, uid).ID, HasTime: false, Timezone: "UTC"})

	lines := criaGetLines(t, e, path)
	assert.Contains(t, lines, "DUE:20270310T090000Z")
	assert.Contains(t, lines, "RRULE:FREQ=HOURLY;INTERVAL=6")

	// Sent back as written, it stays all-day; with another time it is timed.
	due := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)
	criaPut(t, e, path, NewVTodo(uid, "Check the oven").Due(due).Rrule("FREQ=HOURLY;INTERVAL=6").Build())
	assert.False(t, criaScheduleOf(t, uid).HasTime)
	assert.EqualValues(t, 6*3600, criaTaskByUID(t, uid).RepeatAfter)
	criaPut(t, e, path, NewVTodo(uid, "Check the oven").Due(due.Add(time.Hour)).Rrule("FREQ=HOURLY;INTERVAL=6").Build())
	assert.True(t, criaScheduleOf(t, uid).HasTime)
	criaSaveSchedule(t, &schedule.Schedule{TaskID: criaTaskByUID(t, uid).ID, HasTime: false, Timezone: "UTC"})

	// In whole days, it is written as the all-day task it is.
	_, err = s.Where("uid = ?", uid).Cols("repeat_after").Update(&models.Task{RepeatAfter: 2 * 24 * 3600})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	lines = criaGetLines(t, e, path)
	assert.Contains(t, lines, "DUE;VALUE=DATE:20270310")
	assert.Contains(t, lines, "RRULE:FREQ=DAILY;INTERVAL=2")
}
