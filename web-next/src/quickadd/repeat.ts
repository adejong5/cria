import {addDays, type Day} from '@/tasks/days'
import {daysInMonth, type InMonth, MONTH_DAYS, parted, presetRules, type Rule, ruleWith, type Unit, WEEK, type Weekday, weekdayOf} from '@/tasks/repeat'

// The words of a line that say how the task repeats: "every 17th",
// "every Monday and Thursday", "every other week". They are read here
// and not by upstream's parser, which knows "every 2 weeks" and no day:
// the rules here name days, as the task's panel does.

// Each spelling is matched one way and no other: a word that could be read two ways
// ("tues" as "tue" and an "s") makes a long list of them slow to refuse.
const DAY = '(?:mon(?:days?)?|tue(?:s(?:days?)?)?|wed(?:nesdays?)?|thu(?:r(?:s(?:days?)?)?)?|fri(?:days?)?|sat(?:urdays?)?|sun(?:days?)?)'
const MONTH = '(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)'
const DATE = '([0-9]{1,2})(?:st|nd|rd|th)?'
const ORDINAL = '([0-9]{1,2})(?:st|nd|rd|th)'
const NTH = '(first|1st|second|2nd|third|3rd|fourth|4th|last)'
const MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec']
const UNITS: Record<string, Unit> = {day: 'DAILY', week: 'WEEKLY', month: 'MONTHLY', year: 'YEARLY'}
const WORDS: Record<string, Unit> = {daily: 'DAILY', weekly: 'WEEKLY', monthly: 'MONTHLY', yearly: 'YEARLY', annually: 'YEARLY'}

const dayOf = (word: string) => word.slice(0, 2).toUpperCase() as Weekday
const monthOf = (word: string) => MONTHS.indexOf(word.slice(0, 3).toLowerCase()) + 1
const nthOf = (word: string) => ({fi: 1, '1s': 1, se: 2, '2n': 2, th: 3, '3r': 3, fo: 4, '4t': 4, la: -1})[word.slice(0, 2).toLowerCase()]!

function yearly(month: number, date: number): Rule | null {
	return date >= 1 && date <= MONTH_DAYS[month - 1]! ? ruleWith('YEARLY', {inYear: {month, date}}) : null
}

const said = (words: string) => new RegExp(`(^| )every ${words}(?=$| )`, 'i')
const way = (words: string, rule: (found: string[]) => Rule | null) => ({said: said(words), rule})

// Each way to say a repeat, the ones that say more first: "every 3 days"
// is not the 3rd of a month, and "every 3rd Friday" not a Friday a week.
// Made once: a line is read at every key.
const WAYS: readonly {said: RegExp, rule: (found: string[]) => Rule | null}[] = [
	way('(other |[0-9]{1,3} )?(day|week|month|year)s?', ([count, unit]) => {
		const every = count === undefined ? 1 : /^other /i.test(count) ? 2 : Number(count)
		return every >= 1 ? ruleWith(UNITS[unit!.toLowerCase()]!, {every}) : null
	}),
	way('(?:weekday|workday)s?', () => ruleWith('WEEKLY', {days: ['MO', 'TU', 'WE', 'TH', 'FR']})),
	way(`${NTH} (${DAY})`, ([nth, day]) => ruleWith('MONTHLY', {inMonth: {kind: 'weekday', nth: nthOf(nth!), day: dayOf(day!)}})),
	way('last day(?: of the month)?', () => ruleWith('MONTHLY', {inMonth: {kind: 'date', date: -1}})),
	way(`(${MONTH}) ${DATE}`, ([month, date]) => yearly(monthOf(month!), Number(date))),
	way(`${DATE} (?:of )?(${MONTH})`, ([date, month]) => yearly(monthOf(month!), Number(date))),
	way(`(other )?(${DAY}(?:(?:, ?| and | & | )${DAY})*)`, ([other, days]) => {
		const named = days!.split(/, ?| and | & | /i).map(dayOf)
		return ruleWith('WEEKLY', {every: other ? 2 : 1, days: WEEK.filter(day => named.includes(day))})
	}),
	// A date of the month, said as one ("17th"). "Every 5th Friday" is not the 5th: no month
	// is sure to have a fifth Friday.
	way(`${ORDINAL}(?! ${DAY}(?:$| ))`, ([date]) => monthly(Number(date))),
]

function monthly(date: number): Rule | null {
	return date >= 1 && date <= 31 ? ruleWith('MONTHLY', {inMonth: {kind: 'date', date}}) : null
}

// Said in a word or a number that is as often a word of the title ("the
// weekly report", "every 2 or 3 days"): a repeat only where it closes what
// is said, at the end of the line or before the task's day or time.
const CLOSING: readonly {said: RegExp, rule: (found: string[]) => Rule | null}[] = [
	{said: /(^| )every ([0-9]{1,2})(?=$| )/gi, rule: ([date]) => monthly(Number(date))},
	{said: /(^| )(daily|weekly|monthly|yearly|annually)(?=$| )/gi, rule: ([word]) => ruleWith(WORDS[word!.toLowerCase()]!)},
]

// "Every week starting 5 Jan": the day it starts is the day it is due, and is read as that.
const STARTING = /^ (?:starting|from)(?= )/i

// Longer than any line that is typed: a line past this is not read for a repeat.
const LONGEST = 1000

/**
 * The repeat a line says, and where in the line the words that said it
 * are: from `at`, so many characters. `dated` says whether the date's
 * reader takes a day or a time from the very start of some words. What
 * follows a repeat is judged by that and by nothing here: "starting" is
 * the repeat's before a day and the title's in "starting slowly", and
 * "weekly" is a repeat before "at 9am" and none before "at risk".
 */
export function repeatFrom(text: string, dated: (words: string) => boolean): {rule: Rule, at: number, length: number} | null {
	if (text.length > LONGEST) {
		return null
	}
	// "Starting", when a day follows it.
	const starting = (rest: string) => {
		const word = STARTING.exec(rest)
		return word && dated(rest.slice(word[0].length)) ? word[0].length : 0
	}
	for (const each of WAYS) {
		const found = each.said.exec(text)
		if (found) {
			const rule = each.rule(found.slice(2))
			const length = found[0].length
			return rule && {rule, at: found.index, length: length + starting(text.slice(found.index + length))}
		}
	}
	for (const each of CLOSING) {
		for (const found of text.matchAll(each.said)) {
			const rest = text.slice(found.index + found[0].length)
			const more = starting(rest)
			const rule = rest.trim() === '' || more > 0 || dated(rest) ? each.rule(found.slice(2)) : null
			if (rule) {
				return {rule, at: found.index, length: found[0].length + more}
			}
		}
	}
	return null
}

/** The day of a month a rule that names one falls on, or null in a month that has none. */
function dayInMonth(year: number, month: number, wanted: InMonth): Day | null {
	const start = new Date(Date.UTC(year, month - 1, 1)).toISOString().slice(0, 10)
	const on = (date: number): Day => addDays(start, date - 1)
	const length = daysInMonth(start)
	if (wanted.kind === 'date') {
		const date = wanted.date === -1 ? length : wanted.date
		return date <= length ? on(date) : null
	}
	// The first of that weekday in the month, then so many weeks on: the last is as far as the month goes.
	const first = 1 + (WEEK.indexOf(wanted.day) - WEEK.indexOf(weekdayOf(on(1))) + 7) % 7
	return on(first + 7 * (wanted.nth === -1 ? Math.floor((length - first) / 7) : wanted.nth - 1))
}

// 29 February comes round within eight years, also over a century's end.
const FAR = 8 * 12 + 1

/**
 * The first day a rule falls on, counted from a day, that day too: a
 * task that repeats on the 17th is first due on the next 17th. A rule
 * that names no day falls on the day it is counted from.
 */
export function firstOn(rule: Rule, from: Day): Day {
	if (rule.unit === 'WEEKLY' && rule.days.length) {
		const ahead = [0, 1, 2, 3, 4, 5, 6].find(days => rule.days.includes(weekdayOf(addDays(from, days))))
		return addDays(from, ahead ?? 0)
	}
	const wanted = rule.unit === 'MONTHLY' ? rule.inMonth : rule.unit === 'YEARLY' && rule.inYear ? {kind: 'date' as const, date: rule.inYear.date} : null
	if (wanted === null) {
		return from
	}
	// Month by month: a year's rule has one month in each.
	let {year, month} = parted(from)
	for (let tried = 0; tried < FAR; tried++) {
		const day = rule.unit === 'YEARLY' && rule.inYear?.month !== month ? null : dayInMonth(year, month, wanted)
		if (day !== null && day >= from) {
			return day
		}
		year += month === 12 ? 1 : 0
		month = month % 12 + 1
	}
	return from
}

/**
 * A rule with its day said: "every week", first due on a Friday, is every
 * Friday, as the task's panel would have it. The day then stays the
 * rule's when the task's date is moved by hand.
 */
export function withDay(rule: Rule, first: Day): Rule {
	const named = rule.unit === 'DAILY' || rule.days.length > 0 || rule.inMonth !== null || rule.inYear !== null
	const preset = {DAILY: null, WEEKLY: 'weekly', MONTHLY: 'monthly-date', YEARLY: 'yearly'}[rule.unit]
	const like = named ? undefined : presetRules(first).find(each => each.id === preset)
	return like ? {...like.rule, every: rule.every} : rule
}
