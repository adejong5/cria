import type {TaskReminder} from '@/client/generated/types.gen'
import {type Day, dayIn, instantAt, minutesIn, startOfDay} from '@/tasks/days'
import {instantOf, type Level} from '@/tasks/task'

// A task as its panel's fields have it, and back: a date field is a day
// and maybe a time of day, in a time zone; a reminder is a moment, or a
// stretch of time before or after one of the task's dates.

/** A date as a form has it: a day (empty for none) and, with a time, the minutes after midnight. */
export interface When {
	day: Day | ''
	minutes: number | null
}

export const NO_WHEN: When = {day: '', minutes: null}

/**
 * A date field of a task, as a form shows it in a time zone. Without a
 * time (`timed`) it is the day alone, whatever time is stored.
 */
export function whenOf(date: string | undefined | null, timed: boolean, zone: string): When {
	const instant = instantOf(date)
	if (!instant) {
		return NO_WHEN
	}
	return {day: dayIn(instant, zone), minutes: timed ? minutesIn(instant, zone) : null}
}

/** What the server is sent for a form's date: the instant, or null for no date. */
export function dateOf(when: When, zone: string): string | null {
	if (!when.day) {
		return null
	}
	return (when.minutes === null ? startOfDay(when.day, zone) : instantAt(when.day, when.minutes, zone)).toISOString()
}

/** Minutes after midnight the way a time field writes them: 17:05. */
export function clockOf(minutes: number | null): string {
	if (minutes === null) {
		return ''
	}
	return `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`
}

/** A time field's text as minutes after midnight, or null when it has no time in it. */
export function minutesOf(clock: string): number | null {
	const [, hours, minutes] = /^(\d{1,2}):(\d{2})/.exec(clock) ?? []
	if (hours === undefined || minutes === undefined || Number(hours) > 23 || Number(minutes) > 59) {
		return null
	}
	return Number(hours) * 60 + Number(minutes)
}

/** A day field's text, when it is a day. */
export function isDay(text: string): text is Day {
	return /^\d{4}-\d{2}-\d{2}$/.test(text) && !Number.isNaN(Date.parse(`${text}T00:00:00Z`))
}

/** The priority the server is sent for a level: P1 urgent, P2 high, P3 medium, P4 none. */
export function priorityOf(level: Level): number {
	return {1: 4, 2: 3, 3: 2, 4: 0}[level]
}

export const levels: readonly {level: Level, label: string}[] = [
	{level: 1, label: 'P1 · Urgent'},
	{level: 2, label: 'P2 · High'},
	{level: 3, label: 'P3 · Medium'},
	{level: 4, label: 'P4 · None'},
]

/** The dates of a task a reminder can count from. */
export type Anchor = 'due_date' | 'start_date' | 'end_date'

export const anchors: readonly {value: Anchor, label: string, says: string}[] = [
	{value: 'due_date', label: 'the due date', says: 'it is due'},
	{value: 'start_date', label: 'the start date', says: 'it starts'},
	{value: 'end_date', label: 'the end date', says: 'it ends'},
]

export type Unit = 'minutes' | 'hours' | 'days'

const SECONDS: Record<Unit, number> = {minutes: 60, hours: 3600, days: 86_400}

/** A reminder as a form has it. */
export type Reminding =
	| {kind: 'at', when: When}
	| {kind: 'from', anchor: Anchor, amount: number, unit: Unit, after: boolean}

function isAnchor(value: string | undefined): value is Anchor {
	return anchors.some(anchor => anchor.value === value)
}

/** A task's reminder, as a form has it. A set time is read in a time zone. */
export function remindingOf(reminder: TaskReminder, zone: string): Reminding {
	if (isAnchor(reminder.relative_to)) {
		const seconds = Math.abs(reminder.relative_period ?? 0)
		// The largest unit that says it without a fraction.
		const unit = (['days', 'hours', 'minutes'] as const).find(each => seconds % SECONDS[each] === 0) ?? 'minutes'
		return {
			kind: 'from',
			anchor: reminder.relative_to,
			amount: Math.round(seconds / SECONDS[unit]),
			unit: seconds === 0 ? 'minutes' : unit,
			after: (reminder.relative_period ?? 0) > 0,
		}
	}
	return {kind: 'at', when: whenOf(reminder.reminder, true, zone)}
}

/** What the server is sent for a form's reminder, or null for one that isn't filled in. */
export function reminderOf(reminding: Reminding, zone: string): TaskReminder | null {
	if (reminding.kind === 'from') {
		const amount = Math.max(0, Math.round(reminding.amount) || 0)
		return {relative_to: reminding.anchor, relative_period: amount * SECONDS[reminding.unit] * (reminding.after ? 1 : -1)}
	}
	const at = dateOf({day: reminding.when.day, minutes: reminding.when.minutes ?? 9 * 60}, zone)
	return at === null ? null : {reminder: at}
}

/** A reminder that counts from a date, in words: "1 hour before it is due", "When it starts". */
export function sayFrom(reminding: Extract<Reminding, {kind: 'from'}>): string {
	const says = anchors.find(anchor => anchor.value === reminding.anchor)!.says
	if (reminding.amount === 0) {
		return `When ${says}`
	}
	const unit = reminding.amount === 1 ? reminding.unit.slice(0, -1) : reminding.unit
	return `${reminding.amount} ${unit} ${reminding.after ? 'after' : 'before'} ${says}`
}
