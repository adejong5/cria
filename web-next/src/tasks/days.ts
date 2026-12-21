// Days, as a person means them: "today" is today where they are. A day is
// written 2026-12-18; an instant is a moment in time, the same everywhere.

/** A day of the calendar, written YYYY-MM-DD. They sort as text. */
export type Day = string

const dayFormats = new Map<string, Intl.DateTimeFormat>()

function dayFormat(zone: string): Intl.DateTimeFormat {
	let format = dayFormats.get(zone)
	if (!format) {
		// Asked for its parts, never for its text: how a language writes a date can change.
		format = new Intl.DateTimeFormat('en-US', {timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit'})
		dayFormats.set(zone, format)
	}
	return format
}

/** Whether something is a day: text like 2026-12-21, of a date there is (not 30 February). */
export function isDay(text: unknown): text is Day {
	if (typeof text !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(text)) {
		return false
	}
	const date = new Date(`${text}T00:00:00Z`)
	return !Number.isNaN(date.getTime()) && date.toISOString().slice(0, 10) === text
}

/** A time zone the browser knows, or the browser's own for one it doesn't. */
export function knownZone(zone: string | undefined | null): string {
	if (zone) {
		try {
			dayFormat(zone)
			return zone
		} catch {
			// Not a zone this browser has.
		}
	}
	return Intl.DateTimeFormat().resolvedOptions().timeZone
}

/** The day it is at an instant, in a time zone. */
export function dayIn(instant: Date, zone: string): Day {
	const parts = dayFormat(zone).formatToParts(instant)
	const part = (type: 'year' | 'month' | 'day') => parts.find(each => each.type === type)?.value ?? ''
	return `${part('year').padStart(4, '0')}-${part('month')}-${part('day')}`
}

/** A day so many days after another (before it, for a negative number). */
export function addDays(day: Day, days: number): Day {
	const date = new Date(`${day}T00:00:00Z`)
	date.setUTCDate(date.getUTCDate() + days)
	return date.toISOString().slice(0, 10)
}

/** How many days from one day to another. */
export function daysBetween(from: Day, to: Day): number {
	return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000)
}

/**
 * The instant a day starts in a time zone. Where the clocks skip midnight
 * (it happens), the first instant that is in that day.
 */
export function startOfDay(day: Day, zone: string): Date {
	// A zone is never more than a day from UTC: the start is somewhere in
	// the two days around the day's UTC midnight, and is found by halving.
	let before = Date.parse(`${day}T00:00:00Z`) - 86_400_000
	let within = Date.parse(`${day}T00:00:00Z`) + 86_400_000
	while (within - before > 1000) {
		const middle = Math.floor((before + within) / 2000) * 1000
		if (dayIn(new Date(middle), zone) < day) {
			before = middle
		} else {
			within = middle
		}
	}
	return new Date(within)
}

const clockFormats = new Map<string, Intl.DateTimeFormat>()

/** How many minutes after midnight the clocks of a time zone show at an instant. */
export function minutesIn(instant: Date, zone: string): number {
	let format = clockFormats.get(zone)
	if (!format) {
		format = new Intl.DateTimeFormat('en-US', {timeZone: zone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23'})
		clockFormats.set(zone, format)
	}
	const parts = format.formatToParts(instant)
	const part = (type: 'hour' | 'minute') => Number(parts.find(each => each.type === type)?.value ?? 0)
	return part('hour') * 60 + part('minute')
}

/**
 * The instant the clocks of a time zone show a time on a day: so many
 * minutes after midnight. On the day the clocks are put forward a time
 * that is skipped is the one an hour later; a time that comes twice is
 * its first.
 */
export function instantAt(day: Day, minutes: number, zone: string): Date {
	const start = startOfDay(day, zone).getTime()
	// Right on every day but the two a year when the clocks change: then
	// what the clocks show there says how far off it is.
	const guess = start + minutes * 60_000
	const shows = (instant: number) => dayIn(new Date(instant), zone) === day && minutesIn(new Date(instant), zone) === minutes
	// How far off the guess is, by the shorter way round the clock: late in
	// a day that is an hour short, the guess is already past midnight.
	const off = ((minutes - minutesIn(new Date(guess), zone) + 720) % 1440 + 1440) % 1440 - 720
	const better = guess + off * 60_000
	// A time the clocks skip is shown by neither: the guess is the hour later.
	return new Date(!shows(guess) && shows(better) ? better : guess)
}

const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

/** Which day of the week a day is: 0 is Sunday, as the person's setting for the first day of the week has it. */
export function weekdayOf(day: Day): number {
	return new Date(`${day}T00:00:00Z`).getUTCDay()
}

/** What a day's day of the week is called: Monday. */
export function weekdayName(day: Day): string {
	return WEEKDAYS[weekdayOf(day)]!
}

function parts(day: Day): {weekday: string, month: string, date: number} {
	const date = new Date(`${day}T00:00:00Z`)
	return {weekday: weekdayName(day), month: MONTHS[date.getUTCMonth()]!, date: date.getUTCDate()}
}

/** The day of the month, with the year when it isn't today's: 25 Dec, 3 Jan 2028. */
export function monthDay(day: Day, today: Day): string {
	const {month, date} = parts(day)
	return day.slice(0, 4) === today.slice(0, 4) ? `${date} ${month}` : `${date} ${month} ${day.slice(0, 4)}`
}

/** A day by its date: Fri 25 Dec, and without the weekday when the year isn't today's: 3 Jan 2028. */
export function dateLabel(day: Day, today: Day): string {
	const short = monthDay(day, today)
	return day.slice(0, 4) === today.slice(0, 4) ? `${parts(day).weekday.slice(0, 3)} ${short}` : short
}

/** A day as a row says it: Today, Tomorrow, Friday, Fri 25 Dec, 3 Jan 2028. */
export function dayLabel(day: Day, today: Day): string {
	const away = daysBetween(today, day)
	if (away === 0) {
		return 'Today'
	}
	if (away === 1) {
		return 'Tomorrow'
	}
	if (away === -1) {
		return 'Yesterday'
	}
	return away > 1 && away < 7 ? parts(day).weekday : dateLabel(day, today)
}

/** A day as a heading says it: "Today · Fri 18 Dec", "Monday · 21 Dec". */
export function dayHeading(day: Day, today: Day): string {
	const away = daysBetween(today, day)
	return away === 0 || away === 1
		? `${dayLabel(day, today)} · ${dateLabel(day, today)}`
		: `${parts(day).weekday} · ${monthDay(day, today)}`
}

// Made once for each zone and language: a list asks for the time of every row.
const timeFormats = new Map<string, Intl.DateTimeFormat>()

/** The time of day at an instant in a time zone, the way the person's language writes it: 5:00 PM, 17:00. */
export function timeIn(instant: Date, zone: string, locale?: string): string {
	const key = `${zone} ${locale ?? ''}`
	let format = timeFormats.get(key)
	if (!format) {
		format = new Intl.DateTimeFormat(locale, {timeZone: zone, hour: 'numeric', minute: '2-digit'})
		timeFormats.set(key, format)
	}
	// Some browsers put a narrow space before AM and PM, some a plain one: a plain one here, always.
	return format.format(instant).replace(/\s/g, ' ')
}

/**
 * A task without a time is due on a day in its own time zone, and the
 * server compares instants: its stored instant can be up to this far from
 * the start or end of that day where the person is (zones span 26 hours).
 * So the server is asked for this much more, and the screen keeps what
 * falls on the right day.
 */
export const ZONES_SPAN = 26 * 3_600_000

/**
 * What to ask the server for, in its filter language, to get the tasks
 * due on the days from `from` to `to`, both counted in; null leaves that
 * side open. Wider than those days by ZONES_SPAN on each side that is
 * set: the screen keeps what falls on the right days.
 */
export function dueWithin(from: Day | null, to: Day | null, zone: string): string {
	const at = (instant: number) => `'${new Date(instant).toISOString()}'`
	return [
		...(from !== null ? [`due_date >= ${at(startOfDay(from, zone).getTime() - ZONES_SPAN)}`] : []),
		...(to !== null ? [`due_date < ${at(startOfDay(addDays(to, 1), zone).getTime() + ZONES_SPAN)}`] : []),
	].join(' && ')
}
