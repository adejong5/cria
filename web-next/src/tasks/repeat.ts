import {type Day, dayIn, monthDay} from '@/tasks/days'

// How a task repeats, as its panel shows and changes it. The server keeps
// an RFC 5545 rule ("FREQ=WEEKLY;BYDAY=MO,TH"), daily or less often: the
// time of day is the due date's. Here is the part of those rules the
// editor can hold; any other rule is said in words and left as it is.

export type Unit = 'DAILY' | 'WEEKLY' | 'MONTHLY' | 'YEARLY'
export type Weekday = 'MO' | 'TU' | 'WE' | 'TH' | 'FR' | 'SA' | 'SU'

export const WEEK: readonly Weekday[] = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU']
const WORKDAYS = 'MO,TU,WE,TH,FR'
const NAMES: Record<Weekday, string> = {MO: 'Monday', TU: 'Tuesday', WE: 'Wednesday', TH: 'Thursday', FR: 'Friday', SA: 'Saturday', SU: 'Sunday'}

export function weekdayName(day: Weekday): string {
	return NAMES[day]
}

/** When in a month: on a date (-1 is the last day), or on a weekday counted from the start (1 to 4) or the end (-1). */
export type InMonth = {kind: 'date', date: number} | {kind: 'weekday', nth: number, day: Weekday}

/** When in a year: a date (-1 is the last day) of a month (1 to 12). */
export interface InYear {
	month: number
	date: number
}

// The most days each month has: February's 29th is in some years.
export const MONTH_DAYS = [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]

export type Ends = {kind: 'never'} | {kind: 'on', day: Day} | {kind: 'after', times: number}

/** A rule the editor can hold. */
export interface Rule {
	unit: Unit
	/** Every how many days, weeks, months or years. */
	every: number
	/** The days of a week, for weeks. None: the day the task is due. */
	days: Weekday[]
	/** For months. None: the date the task is due. */
	inMonth: InMonth | null
	/** For years. None: the date the task is due. */
	inYear: InYear | null
	ends: Ends
}

const NO_END: Ends = {kind: 'never'}

/** A rule that says no more than how often, and whatever `more` says. */
export function ruleWith(unit: Unit, more: Partial<Omit<Rule, 'unit'>> = {}): Rule {
	return {unit, every: 1, days: [], inMonth: null, inYear: null, ends: NO_END, ...more}
}

// Said of a repeat whose next date is counted from the day the task is finished.
const FROM_DONE = ', counted from the day it is finished'

function isWeekday(text: string): text is Weekday {
	return (WEEK as readonly string[]).includes(text)
}

// The server writes a count from the start with its sign: +4FR.
const whole = (text: string) => /^[+-]?\d+$/.test(text) ? Number(text) : NaN

/** The day an UNTIL names, in the task's time zone. */
function untilDay(text: string, zone: string): Day | null {
	const found = /^(\d{4})(\d{2})(\d{2})(?:T(\d{2})(\d{2})(\d{2})(Z)?)?$/.exec(text)
	if (!found) {
		return null
	}
	const [, year, month, date, hour, minute, second, utc] = found
	if (!utc) {
		return `${year}-${month}-${date}`
	}
	const instant = new Date(Date.UTC(Number(year), Number(month) - 1, Number(date), Number(hour), Number(minute), Number(second)))
	return Number.isNaN(instant.getTime()) ? null : dayIn(instant, zone)
}

/**
 * A rule as the editor holds it, or null for one it can't hold: that one
 * is shown in words and not changed. `zone` is the task's time zone,
 * where the day a rule ends on is read.
 */
export function ruleOf(rrule: string, zone: string): Rule | null {
	const parts = new Map<string, string>()
	for (const part of rrule.trim().toUpperCase().replace(/^RRULE:/, '').split(';')) {
		const at = part.indexOf('=')
		if (at < 1 || parts.has(part.slice(0, at))) {
			return null
		}
		parts.set(part.slice(0, at), part.slice(at + 1))
	}
	const take = (name: string) => {
		const value = parts.get(name)
		parts.delete(name)
		return value
	}

	const unit = take('FREQ')
	if (unit !== 'DAILY' && unit !== 'WEEKLY' && unit !== 'MONTHLY' && unit !== 'YEARLY') {
		return null
	}
	const every = whole(take('INTERVAL') ?? '1')
	if (!(every >= 1)) {
		return null
	}
	// A week that starts on Monday is the one that goes without saying.
	if ((take('WKST') ?? 'MO') !== 'MO') {
		return null
	}

	const rule = ruleWith(unit, {every})

	const until = take('UNTIL')
	const count = take('COUNT')
	if (until !== undefined && count !== undefined) {
		return null
	}
	if (until !== undefined) {
		const day = untilDay(until, zone)
		if (!day) {
			return null
		}
		rule.ends = {kind: 'on', day}
	}
	if (count !== undefined) {
		const times = whole(count)
		if (!(times >= 1)) {
			return null
		}
		rule.ends = {kind: 'after', times}
	}

	const byDay = take('BYDAY')
	const byDate = take('BYMONTHDAY')
	const byMonth = take('BYMONTH')
	if (byMonth !== undefined && unit !== 'YEARLY') {
		return null
	}
	if (unit === 'YEARLY' && byMonth !== undefined && byDate !== undefined && byDay === undefined) {
		const month = whole(byMonth)
		const date = whole(byDate)
		// A date its month never has (30 February) is no time in a year.
		if (!(month >= 1 && month <= 12) || !(date === -1 || (date >= 1 && date <= MONTH_DAYS[month - 1]!))) {
			return null
		}
		rule.inYear = {month, date}
	} else if (byMonth !== undefined) {
		return null
	} else if (unit === 'WEEKLY' && byDay !== undefined && byDate === undefined) {
		const days = byDay.split(',')
		if (!days.every(isWeekday) || new Set(days).size !== days.length) {
			return null
		}
		rule.days = WEEK.filter(day => days.includes(day))
	} else if (unit === 'MONTHLY' && byDay !== undefined && byDate === undefined) {
		const found = /^([+-]?\d)(MO|TU|WE|TH|FR|SA|SU)$/.exec(byDay)
		const nth = Number(found?.[1])
		if (!found || !(nth === -1 || (nth >= 1 && nth <= 4))) {
			return null
		}
		rule.inMonth = {kind: 'weekday', nth, day: found[2] as Weekday}
	} else if (unit === 'MONTHLY' && byDate !== undefined && byDay === undefined) {
		const date = whole(byDate)
		if (!(date === -1 || (date >= 1 && date <= 31))) {
			return null
		}
		rule.inMonth = {kind: 'date', date}
	} else if (byDay !== undefined || byDate !== undefined) {
		return null
	}
	// Anything else the rule says is more than the editor holds.
	return parts.size === 0 ? rule : null
}

/**
 * A rule as the server takes it. The day it ends on is written without a
 * time zone, as the end of that day: the server reads it in the task's.
 */
export function rruleOf(rule: Rule): string {
	const parts = [`FREQ=${rule.unit}`]
	if (rule.every > 1) {
		parts.push(`INTERVAL=${rule.every}`)
	}
	if (rule.unit === 'WEEKLY' && rule.days.length) {
		parts.push(`BYDAY=${WEEK.filter(day => rule.days.includes(day)).join(',')}`)
	}
	if (rule.unit === 'MONTHLY' && rule.inMonth?.kind === 'date') {
		parts.push(`BYMONTHDAY=${rule.inMonth.date}`)
	}
	if (rule.unit === 'MONTHLY' && rule.inMonth?.kind === 'weekday') {
		parts.push(`BYDAY=${rule.inMonth.nth}${rule.inMonth.day}`)
	}
	if (rule.unit === 'YEARLY' && rule.inYear) {
		parts.push(`BYMONTH=${rule.inYear.month}`, `BYMONTHDAY=${rule.inYear.date}`)
	}
	if (rule.ends.kind === 'on') {
		parts.push(`UNTIL=${rule.ends.day.replaceAll('-', '')}T235959`)
	}
	if (rule.ends.kind === 'after') {
		parts.push(`COUNT=${rule.ends.times}`)
	}
	return parts.join(';')
}

/** Whether two rules are the same choice, however each was written. */
export function sameRule(one: Rule | null, other: Rule | null): boolean {
	return one !== null && other !== null && rruleOf(one) === rruleOf(other)
}

/** The year, the month (1 to 12) and the date of a day. */
export function parted(day: Day): {year: number, month: number, date: number} {
	const [year, month, date] = day.split('-').map(Number)
	return {year: year!, month: month!, date: date!}
}

/** The weekday of a day. */
export function weekdayOf(day: Day): Weekday {
	const {year, month, date} = parted(day)
	return WEEK[(new Date(Date.UTC(year, month - 1, date)).getUTCDay() + 6) % 7]!
}

/** How many days the month of a day has. */
export function daysInMonth(day: Day): number {
	const {year, month} = parted(day)
	return new Date(Date.UTC(year, month, 0)).getUTCDate()
}

export interface Preset {
	id: 'daily' | 'weekdays' | 'weekly' | 'monthly-date' | 'monthly-weekday' | 'yearly'
	label: string
	rule: Rule
}

/**
 * The repeats offered for a task due on a day. Each names its day: a
 * task that is due on a Friday repeats on Fridays, and one due on 18
 * December every year then, also after its date is moved by hand.
 */
export function presetsFor(due: Day): Preset[] {
	return presetRules(due).map(each => ({...each, label: sayRule(each.rule, due)}))
}

/** The rules of the repeats offered for a task due on a day, without their words. */
export function presetRules(due: Day): Pick<Preset, 'id' | 'rule'>[] {
	const day = weekdayOf(due)
	const {month, date} = parted(due)
	// The fifth of a weekday isn't in every month: the last is.
	const nth = date > 28 ? -1 : Math.ceil(date / 7)
	// A rule for the 31st skips every month that has none. A task due on
	// the last day of its month is offered the last day of each.
	const onDate = date > 28 && date === daysInMonth(due) ? -1 : date
	return [
		{id: 'daily', rule: ruleWith('DAILY')},
		{id: 'weekdays', rule: ruleWith('WEEKLY', {days: ['MO', 'TU', 'WE', 'TH', 'FR']})},
		{id: 'weekly', rule: ruleWith('WEEKLY', {days: [day]})},
		{id: 'monthly-date', rule: ruleWith('MONTHLY', {inMonth: {kind: 'date', date: onDate}})},
		{id: 'monthly-weekday', rule: ruleWith('MONTHLY', {inMonth: {kind: 'weekday', nth, day}})},
		// 29 February isn't in every year: the last day of February is.
		{id: 'yearly', rule: ruleWith('YEARLY', {inYear: {month, date: month === 2 && date === 29 ? -1 : date}})},
	]
}

function ordinal(date: number): string {
	const tens = date % 100
	const end = tens >= 11 && tens <= 13 ? 'th' : ['th', 'st', 'nd', 'rd'][date % 10] ?? 'th'
	return `${date}${end}`
}

const NTH: Record<number, string> = {1: 'first', 2: 'second', 3: 'third', 4: 'fourth', [-1]: 'last'}

function list(words: string[]): string {
	return words.length < 3 ? words.join(' and ') : `${words.slice(0, -1).join(', ')} and ${words.at(-1)}`
}

/** When in a month, in words: "the 18th", "the last day", "the third Friday". */
export function sayInMonth(inMonth: InMonth): string {
	if (inMonth.kind === 'weekday') {
		return `the ${NTH[inMonth.nth]} ${NAMES[inMonth.day]}`
	}
	return inMonth.date === -1 ? 'the last day' : `the ${ordinal(inMonth.date)}`
}

const pad = (count: number) => String(count).padStart(2, '0')

/** When in a year, in words, without a year: "24 Dec", "the last day of Feb". */
export function sayInYear(inYear: InYear): string {
	// A year that has every date.
	const day = `2000-${pad(inYear.month)}-${pad(Math.max(1, inYear.date))}`
	const said = monthDay(day, day)
	return inYear.date === -1 ? `the last day of ${said.slice(said.indexOf(' ') + 1)}` : said
}

/** Whether two are the same time in a month. */
export function sameInMonth(one: InMonth | null, other: InMonth | null): boolean {
	if (one === null || other === null) {
		return one === other
	}
	if (one.kind === 'date') {
		return other.kind === 'date' && one.date === other.date
	}
	return other.kind === 'weekday' && one.nth === other.nth && one.day === other.day
}

/** "Every week", "Every other week", "Every 3 weeks". */
function span(every: number, one: string): string {
	if (every === 1) {
		return `Every ${one}`
	}
	return every === 2 ? `Every other ${one}` : `Every ${every} ${one}s`
}

/**
 * A rule in words: "Every other Friday". `due` is the day the task is
 * due, which says what a rule leaves unsaid ("every month" is on that
 * date); empty when it has none. The day a rule ends on is said with its
 * year unless that is `today`'s.
 */
export function sayRule(rule: Rule, due: Day | '', today: Day | '' = ''): string {
	let says: string
	if (rule.unit === 'DAILY') {
		says = span(rule.every, 'day')
	} else if (rule.unit === 'WEEKLY') {
		const days = rule.days.length ? rule.days : due ? [weekdayOf(due)] : []
		if (days.join(',') === WORKDAYS && rule.every === 1) {
			says = 'Every weekday'
		} else if (days.length === 0) {
			says = span(rule.every, 'week')
		} else if (rule.every <= 2 && days.length === 1) {
			says = span(rule.every, NAMES[days[0]!])
		} else if (rule.every === 1) {
			says = `Every ${list(days.map(day => NAMES[day]))}`
		} else {
			says = `${span(rule.every, 'week')} on ${list(days.map(day => NAMES[day]))}`
		}
	} else if (rule.unit === 'MONTHLY') {
		const inMonth = rule.inMonth ?? (due ? {kind: 'date' as const, date: parted(due).date} : null)
		says = span(rule.every, 'month')
		if (inMonth) {
			says += ` on ${sayInMonth(inMonth)}`
		}
	} else {
		const inYear = rule.inYear ?? (due ? {month: parted(due).month, date: parted(due).date} : null)
		says = span(rule.every, 'year')
		if (inYear) {
			says += ` on ${sayInYear(inYear)}`
		}
	}
	if (rule.ends.kind === 'on') {
		says += `, until ${monthDay(rule.ends.day, today)}`
	}
	if (rule.ends.kind === 'after') {
		says += rule.ends.times === 1 ? ', once more' : `, ${rule.ends.times} more times`
	}
	return says
}

/**
 * What a rule for a date that isn't in every month or year leaves out,
 * said: the months, or years, that have no such date are skipped. Empty
 * for any other rule.
 */
export function saySkips(rule: Rule, due: Day | ''): string {
	if (rule.unit === 'YEARLY') {
		const inYear = rule.inYear ?? (due ? parted(due) : null)
		return inYear?.month === 2 && inYear.date === 29 ? 'Years without a 29 Feb are skipped.' : ''
	}
	if (rule.unit !== 'MONTHLY') {
		return ''
	}
	const date = rule.inMonth?.kind === 'date' ? rule.inMonth.date : rule.inMonth === null && due ? parted(due).date : 0
	return date > 28 ? `Months without a ${ordinal(date)} are skipped.` : ''
}

/** A repeat set in the classic app, which the rules here replace: so many seconds after the due date, or monthly. */
export interface Classic {
	/** `repeat_after`, in seconds. */
	after: number
	/** `repeat_mode`: 1 is every month, 2 counts from when the task is done. */
	mode: number
}

const DAY = 86_400

/** A classic repeat in words, and as the rule it comes to when there is one (none repeats more often than daily). */
export function classicRepeat(classic: Classic): {says: string, rule: Rule | null, fromDone: boolean} | null {
	const fromDone = classic.mode === 2
	const tail = fromDone ? FROM_DONE : ''
	if (classic.mode === 1) {
		return {says: 'Every month', rule: ruleWith('MONTHLY'), fromDone: false}
	}
	if (!(classic.after > 0)) {
		return null
	}
	for (const [unit, seconds, one] of [['WEEKLY', 7 * DAY, 'week'], ['DAILY', DAY, 'day']] as const) {
		if (classic.after % seconds === 0) {
			const rule = ruleWith(unit, {every: classic.after / seconds})
			return {says: span(rule.every, one) + tail, rule, fromDone}
		}
	}
	const hours = classic.after / 3600
	const says = Number.isInteger(hours) ? span(hours, 'hour') : span(Math.round(classic.after / 60), 'minute')
	return {says: says + tail, rule: null, fromDone}
}

/**
 * How a task repeats, in a sentence without its full stop; empty when it
 * doesn't. A rule the editor can't hold is given as it is written.
 */
export function sayRepeat(has: {rrule: string, from: 'due' | 'completion', classic: Classic, due: Day | '', zone: string, today: Day}): string {
	if (!has.rrule) {
		return classicRepeat(has.classic)?.says ?? ''
	}
	const rule = ruleOf(has.rrule, has.zone)
	const tail = has.from === 'completion' ? FROM_DONE : ''
	return `${rule ? sayRule(rule, has.due, has.today) : `By a rule set elsewhere: ${has.rrule}`}${tail}`
}
