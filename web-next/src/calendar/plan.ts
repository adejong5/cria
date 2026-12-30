import {addDays, type Day, dayIn, dayLabel, instantAt, minutesIn, timeIn} from '@/tasks/days'
import {DAY} from '@/calendar/week'

// Planning a task: a stretch of time for it in the week. It starts on a
// day at so many minutes after midnight and lasts so many minutes; when it
// ends is worked out from those, in the person's time zone.

/** How long a task with a time and no end lasts, in minutes: as long as its event in the calendar does. */
export const USUAL_LENGTH = 30

/** A task dropped on the week starts at a multiple of this many minutes. */
export const STEP = 15

/** The lengths to choose from, in minutes. */
export const LENGTHS: readonly number[] = [15, 30, 45, 60, 90, 120, 180, 240]

/** The time a place in a day's column stands for: `at` is how far down it is, from 0 to 1. */
export function timeAt(at: number): number {
	const step = Math.floor(at * DAY / STEP) * STEP
	return Math.min(DAY - STEP, Math.max(0, step))
}

/** The time offered for a day when none was pointed at: the next half hour today, nine o'clock on another day. */
export function offeredTime(day: Day, now: Date, zone: string): number {
	return day === dayIn(now, zone) ? Math.min(DAY - 30, (Math.floor(minutesIn(now, zone) / 30) + 1) * 30) : 9 * 60
}

/** When something starts and ends. */
export interface Stretch {
	start: Date
	end: Date
}

/** The stretch that starts at a time of a day and lasts so many minutes. */
export function stretchOf(day: Day, minutes: number, length: number, zone: string): Stretch {
	const start = instantAt(day, minutes, zone)
	return {start, end: new Date(start.getTime() + length * 60_000)}
}

/**
 * How long a stretch is that ends when the clocks next show a time: one
 * that isn't after the start is on the day after.
 */
export function lengthUntil(day: Day, minutes: number, end: number, zone: string): number {
	const start = instantAt(day, minutes, zone).getTime()
	const until = instantAt(end > minutes ? day : addDays(day, 1), end, zone).getTime()
	return Math.round((until - start) / 60_000)
}

/** A stretch as it is said: "Tomorrow, 2:00 PM to 3:00 PM", with the day it ends when that is another. */
export function sayStretch({start, end}: Stretch, zone: string, today: Day): string {
	const day = dayIn(start, zone)
	const last = dayIn(end, zone)
	return `${dayLabel(day, today)}, ${timeIn(start, zone)} to ${last === day ? '' : `${dayLabel(last, today)} `}${timeIn(end, zone)}`
}

/** A length in words: 45 min, 1 h, 1 h 30 min. */
export function sayLength(length: number): string {
	const hours = Math.floor(length / 60)
	const minutes = length % 60
	return [hours ? `${hours} h` : '', minutes ? `${minutes} min` : ''].filter(Boolean).join(' ')
}
