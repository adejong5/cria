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

package todoist

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Todoist says how a task repeats in words only ("every other Tuesday",
// "every 17th"), in the language they were typed in. This reads the English
// ones Cria has a rule for into an RFC 5545 rule, the same ones Cria's add
// bar reads (web-next/src/quickadd/repeat.ts) and a few that are Todoist's
// own ("every!", "after 3 days", "every quarter"). What it can't read it
// says so about: the caller notes it on the task.

// criaRepeat is how a task repeats.
type criaRepeat struct {
	// The rule, without the day it starts.
	Rule string
	// Counted from when the task was done ("every!", "after"), not from
	// when it was due.
	FromCompletion bool
}

const (
	criaDay     = `(?:mon(?:days?)?|tue(?:s(?:days?)?)?|wed(?:nesdays?)?|thu(?:r(?:s(?:days?)?)?)?|fri(?:days?)?|sat(?:urdays?)?|sun(?:days?)?)`
	criaMonth   = `(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`
	criaDate    = `([0-9]{1,2})(?:st|nd|rd|th)?`
	criaNth     = `(first|1st|second|2nd|third|3rd|fourth|4th|last)`
	criaListSep = `(?:, ?| and | & | )`
)

var (
	criaSpaces = regexp.MustCompile(`\s+`)
	// The time of day is the due date's, and is said after the days: "at
	// 9", "@ 20:00", "9am". A bare number is a day ("every 15"), and "at 9
	// and 17" is two times and not read.
	criaClock = regexp.MustCompile(` (?:(?:at|@) [0-9]{1,2}(?::[0-9]{2})? ?(?:am|pm)?|[0-9]{1,2}:[0-9]{2} ?(?:am|pm)?|[0-9]{1,2} ?(?:am|pm)|(?:(?:at|@) )?(?:noon|midnight))$`)
	// "Starting" names the first day, which is the due date already.
	criaStarting = regexp.MustCompile(` (?:starting|from) .*$`)
	// An end ("until 1 May", "for 3 weeks") isn't read: the rule would
	// repeat for ever.
	criaEnding = regexp.MustCompile(` (?:until|ending|for) `)

	criaEveryUnit  = regexp.MustCompile(`^(?:(other|[0-9]{1,3}) )?(day|week|month|quarter|year)s?$`)
	criaWeekdays   = regexp.MustCompile(`^(?:weekday|workday)s?$`)
	criaNthDay     = regexp.MustCompile(`^` + criaNth + ` (` + criaDay + `)$`)
	criaLastDay    = regexp.MustCompile(`^last day(?: of the month)?$`)
	criaMonthDate  = regexp.MustCompile(`^(` + criaMonth + `) ` + criaDate + `$`)
	criaDateMonth  = regexp.MustCompile(`^` + criaDate + ` (?:of )?(` + criaMonth + `)$`)
	criaDays       = regexp.MustCompile(`^(other )?(` + criaDay + `(?:` + criaListSep + criaDay + `)*)$`)
	criaDates      = regexp.MustCompile(`^` + criaDate + `(?:` + criaListSep + criaDate + `)*$`)
	criaSeparators = regexp.MustCompile(criaListSep)
	criaAfterUnit  = regexp.MustCompile(`^after ([0-9]{1,3}) (day|week|month|year)s?$`)
)

var (
	criaWeek      = []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}
	criaMonths    = []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}
	criaMonthDays = []int{31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	criaUnits     = map[string]string{"day": "DAILY", "week": "WEEKLY", "month": "MONTHLY", "quarter": "MONTHLY", "year": "YEARLY"}
	criaWords     = map[string]string{
		"daily": "day", "weekly": "week", "monthly": "month", "quarterly": "quarter", "yearly": "year", "annually": "year",
		"every morning": "day", "every afternoon": "day", "every evening": "day", "every night": "day",
	}
	// The words criaNth takes.
	criaNths = map[string]int{"first": 1, "1st": 1, "second": 2, "2nd": 2, "third": 3, "3rd": 3, "fourth": 4, "4th": 4, "last": -1}
)

// criaLongestRepeat is longer than any repeat that is typed.
const criaLongestRepeat = 200

func criaDayOf(word string) string { return strings.ToUpper(word[:2]) }

func criaMonthOf(word string) int { return slices.Index(criaMonths, word[:3]) + 1 }

// criaReadRepeat reads the words of a recurring due date. due is the day
// the task is due, in the zone it is meant in: "every week" is every week
// on that weekday, as in Cria's own apps. ok is false for words it has no
// rule for.
func criaReadRepeat(words, lang string, due time.Time) (repeat criaRepeat, ok bool) {
	if (lang != "" && lang != "en") || len(words) > criaLongestRepeat {
		return repeat, false
	}
	said := strings.TrimSpace(criaSpaces.ReplaceAllString(strings.ToLower(words), " "))
	if criaEnding.MatchString(said + " ") {
		return repeat, false
	}
	said = criaStarting.ReplaceAllString(said, "")
	said = criaClock.ReplaceAllString(said, "")

	if found := criaAfterUnit.FindStringSubmatch(said); found != nil {
		rule, ok := criaEvery(found[1], found[2], due, true)
		return criaRepeat{Rule: rule, FromCompletion: true}, ok
	}
	if unit, isWord := criaWords[said]; isWord {
		rule, ok := criaEvery("", unit, due, false)
		return criaRepeat{Rule: rule}, ok
	}
	for _, start := range []string{"every! ", "ev! ", "every ", "ev ", "each "} {
		if rest, has := strings.CutPrefix(said, start); has {
			fromCompletion := strings.Contains(start, "!")
			rule, ok := criaRuleOf(rest, due, fromCompletion)
			return criaRepeat{Rule: rule, FromCompletion: fromCompletion}, ok
		}
	}
	return repeat, false
}

// criaEvery is the rule of "every <count> <unit>s", with the day the task
// is due on as its day. Not for a repeat counted from when the task was
// done: that one is so long after that day, whichever day it is, and a day
// of its own would bring the task back on the next such day instead.
func criaEvery(count, unit string, due time.Time, fromCompletion bool) (string, bool) {
	every := 1
	switch count {
	case "":
	case "other":
		every = 2
	default:
		every, _ = strconv.Atoi(count)
	}
	if every < 1 {
		return "", false
	}
	if unit == "quarter" {
		every *= 3
	}
	rule := "FREQ=" + criaUnits[unit]
	if every > 1 {
		rule += ";INTERVAL=" + strconv.Itoa(every)
	}
	if fromCompletion {
		return rule, true
	}
	last := due.AddDate(0, 0, 1).Month() != due.Month()
	switch criaUnits[unit] {
	case "WEEKLY":
		rule += ";BYDAY=" + criaWeek[(int(due.Weekday())+6)%7]
	case "MONTHLY":
		// A rule for the 31st skips the months that have none: a task due
		// on the last day of its month repeats on the last day of each.
		if due.Day() > 28 && last {
			rule += ";BYMONTHDAY=-1"
		} else {
			rule += ";BYMONTHDAY=" + strconv.Itoa(due.Day())
		}
	case "YEARLY":
		rule += ";BYMONTH=" + strconv.Itoa(int(due.Month()))
		// 29 February isn't in every year: the last day of February is.
		if due.Month() == time.February && due.Day() == 29 {
			rule += ";BYMONTHDAY=-1"
		} else {
			rule += ";BYMONTHDAY=" + strconv.Itoa(due.Day())
		}
	}
	return rule, true
}

// criaRuleOf reads what follows "every". The ways that say more come
// first: "3 days" is not the 3rd of a month, and "3rd friday" not a Friday
// a week.
func criaRuleOf(said string, due time.Time, fromCompletion bool) (string, bool) {
	if found := criaEveryUnit.FindStringSubmatch(said); found != nil {
		return criaEvery(found[1], found[2], due, fromCompletion)
	}
	if unit, isWord := criaWords["every "+said]; isWord {
		return criaEvery("", unit, due, fromCompletion)
	}
	if criaWeekdays.MatchString(said) {
		return "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", true
	}
	if found := criaNthDay.FindStringSubmatch(said); found != nil {
		return "FREQ=MONTHLY;BYDAY=" + strconv.Itoa(criaNths[found[1]]) + criaDayOf(found[2]), true
	}
	if criaLastDay.MatchString(said) {
		return "FREQ=MONTHLY;BYMONTHDAY=-1", true
	}
	if found := criaMonthDate.FindStringSubmatch(said); found != nil {
		return criaYearly(criaMonthOf(found[1]), found[2])
	}
	if found := criaDateMonth.FindStringSubmatch(said); found != nil {
		return criaYearly(criaMonthOf(found[2]), found[1])
	}
	if found := criaDays.FindStringSubmatch(said); found != nil {
		var named []string
		for _, word := range criaSeparators.Split(found[2], -1) {
			named = append(named, criaDayOf(word))
		}
		var days []string
		for _, day := range criaWeek {
			if slices.Contains(named, day) {
				days = append(days, day)
			}
		}
		rule := "FREQ=WEEKLY"
		if found[1] != "" {
			rule += ";INTERVAL=2"
		}
		return rule + ";BYDAY=" + strings.Join(days, ","), true
	}
	// Days of the month: "17th", "1st and 15th", "15".
	if criaDates.MatchString(said) {
		var dates []string
		for _, word := range criaSeparators.Split(said, -1) {
			date, _ := strconv.Atoi(strings.TrimRight(word, "stndrh"))
			if date < 1 || date > 31 {
				return "", false
			}
			if text := strconv.Itoa(date); !slices.Contains(dates, text) {
				dates = append(dates, text)
			}
		}
		return "FREQ=MONTHLY;BYMONTHDAY=" + strings.Join(dates, ","), true
	}
	return "", false
}

func criaYearly(month int, date string) (string, bool) {
	day, _ := strconv.Atoi(date)
	if day < 1 || day > criaMonthDays[month-1] {
		return "", false
	}
	return "FREQ=YEARLY;BYMONTH=" + strconv.Itoa(month) + ";BYMONTHDAY=" + strconv.Itoa(day), true
}
