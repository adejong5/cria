import {addDays, type Day, daysBetween, minutesIn, startOfDay, weekdayOf} from '@/tasks/days'

// A week of the calendar, as the week view lays it out: which days it
// has, which of them an entry is on, and where in a day's column it goes.

/** Something with a time in the week: an event of a calendar, or a task with a time. */
export interface Entry {
	/** Its own among what is shown. */
	key: string
	title: string
	start: Date
	end: Date
	/** For whole days: its days are the dates of `start` and `end` in UTC, whatever the time zone. */
	allDay: boolean
	/** The colour of its calendar, as CSS. */
	colour?: string
	/** What its calendar is called. */
	calendar?: string
	location?: string
	/** The task it is, or was made for. */
	task?: number
	/** Where it is at Google, for one that is no task's. */
	link?: string
}

/** The first day of the week a day is in, for weeks that start on `startsOn` (0 is Sunday). */
export function weekOf(day: Day, startsOn: number): Day {
	const first = Number.isInteger(startsOn) && startsOn >= 0 && startsOn <= 6 ? startsOn : 0
	return addDays(day, -((weekdayOf(day) - first + 7) % 7))
}

/** The seven days of the week that starts on a day. */
export function daysOf(week: Day): Day[] {
	return Array.from({length: 7}, (_, index) => addDays(week, index))
}

/** Whether a text is a day: 2026-12-21, and a date there is. */
export function isDay(text: unknown): text is Day {
	if (typeof text !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(text)) {
		return false
	}
	const date = new Date(`${text}T00:00:00Z`)
	return !Number.isNaN(date.getTime()) && date.toISOString().slice(0, 10) === text
}

/**
 * The days an all-day entry is on, first and last. Read from the dates in
 * UTC alone, never through a time zone: Google has such an event from
 * midnight UTC of its first day to midnight UTC of the day after its
 * last, and it is on those days wherever the person is.
 */
export function allDaySpan(entry: Pick<Entry, 'start' | 'end'>): {first: Day, last: Day} {
	const first = entry.start.toISOString().slice(0, 10)
	const after = entry.end.toISOString().slice(0, 10)
	const last = addDays(after, -1)
	return {first, last: last < first ? first : last}
}

/** An all-day entry as the row above the week shows it: from which of the days shown, and over how many. */
export interface Bar {
	entry: Entry
	/** The first of the days shown that it is on, counted from 0. */
	from: number
	/** How many of the days shown it is on. */
	days: number
	/** It began before the days shown, or goes on after them. */
	before: boolean
	after: boolean
}

/** The all-day entries on a run of days that follow each other, the longest first where they start together. */
export function barsOn(entries: readonly Entry[], days: readonly Day[]): Bar[] {
	const first = days[0]
	const last = days.at(-1)
	if (first === undefined || last === undefined) {
		return []
	}
	const bars: Bar[] = []
	for (const entry of entries) {
		if (!entry.allDay) {
			continue
		}
		const span = allDaySpan(entry)
		if (span.last < first || span.first > last) {
			continue
		}
		const from = span.first < first ? first : span.first
		const to = span.last > last ? last : span.last
		bars.push({
			entry,
			from: daysBetween(first, from),
			days: daysBetween(from, to) + 1,
			before: span.first < first,
			after: span.last > last,
		})
	}
	return bars.sort((a, b) => a.from - b.from || b.days - a.days || a.entry.title.localeCompare(b.entry.title))
}

/** The shortest an entry is drawn, in minutes: its title has to fit. */
export const SHORTEST = 30

/** A day has this many minutes on its clock. */
export const DAY = 1440

/** An entry in a day's column. */
export interface Block {
	entry: Entry
	/** Where it starts and ends in the column, in minutes after midnight on the clocks there. */
	from: number
	to: number
	/** It began before this day, or goes on after it. */
	before: boolean
	after: boolean
	/** Which of the columns it is in, where entries are at the same time, counted from 0; and how many there are. */
	column: number
	columns: number
}

/**
 * The entries with a time that are on a day in a time zone, where each
 * goes in the day's column. Ones at the same time stand side by side.
 */
export function blocksOn(entries: readonly Entry[], day: Day, zone: string): Block[] {
	const dayStart = startOfDay(day, zone).getTime()
	const dayEnd = startOfDay(addDays(day, 1), zone).getTime()
	const blocks: Block[] = []
	for (const entry of entries) {
		if (entry.allDay) {
			continue
		}
		const start = entry.start.getTime()
		// One that ends before it starts, or at once, is a moment.
		const end = Math.max(entry.end.getTime(), start)
		// On the day when part of it is, or when it is a moment in it.
		if (start >= dayEnd || (start === end ? start < dayStart : end <= dayStart)) {
			continue
		}
		const before = start < dayStart
		const after = end > dayEnd
		// By the clocks, so that nine o'clock is at nine also on the day the clocks change.
		let from = before ? 0 : minutesIn(entry.start, zone)
		let to = after || end === dayEnd ? DAY : minutesIn(new Date(end), zone)
		if (to < from) {
			// The clocks were put back in between: it is drawn to the end of what is left of the hour.
			to = from
		}
		if (to - from < SHORTEST) {
			to = Math.min(DAY, from + SHORTEST)
			from = Math.min(from, to - SHORTEST)
		}
		blocks.push({entry, from, to, before, after, column: 0, columns: 1})
	}
	blocks.sort((a, b) => a.from - b.from || b.to - a.to || a.entry.title.localeCompare(b.entry.title))

	// Side by side: each takes the first column that is free when it starts,
	// and all that touch, one through another, share the width.
	let together: Block[] = []
	let ends: number[] = []
	let until = -1
	const close = (): void => {
		for (const block of together) {
			block.columns = ends.length
		}
		together = []
		ends = []
	}
	for (const block of blocks) {
		if (block.from >= until) {
			close()
		}
		let column = ends.findIndex(end => end <= block.from)
		if (column < 0) {
			column = ends.length
		}
		ends[column] = block.to
		block.column = column
		together.push(block)
		until = Math.max(until, block.to)
	}
	close()
	return blocks
}

/**
 * How long a week that was read is taken as it was, its events and its
 * tasks alike: the server keeps its own answer about events as long.
 * Coming back to a week within that asks for nothing.
 */
export const WEEK_FRESH_FOR = 60_000

/** The range to ask a calendar for a week's events. */
export interface Range {
	from: Date
	to: Date
}

/**
 * What to ask for to get everything of a week in a time zone. Two hours
 * more on each side than the week has: an all-day event is kept at Google
 * by its calendar's own midnights, which can be up to 26 hours from the
 * person's (see ZONES_SPAN), so that one on the week's first or last day
 * could otherwise fall just outside. What isn't in the week is left out
 * when it is laid out.
 */
export function rangeOf(week: Day, zone: string): Range {
	const more = 2 * 3_600_000
	return {
		from: new Date(startOfDay(week, zone).getTime() - more),
		to: new Date(startOfDay(addDays(week, 7), zone).getTime() + more),
	}
}
