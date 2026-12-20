import {addDays, type Day, startOfDay, ZONES_SPAN} from '@/tasks/days'
import type {Row} from '@/tasks/rows'
import {type Level, PRIORITIES, prioritiesOf} from '@/tasks/task'

/** When tasks are due that a list is narrowed to: late, today, or within the week from today. */
export type DueWithin = 'late' | 'today' | 'week'

/**
 * What the list that is looked at is narrowed to, for now: nothing of it
 * is kept. Each part that is set must hold; of several labels, any.
 */
export interface Narrow {
	/** Labels, by id: a task with any of them. */
	labels: number[]
	/** The username of the person the task is given to. */
	person: string | null
	/** The priority as it is shown: 1 (P1) to 4 (none). */
	level: Level | null
	due: DueWithin | null
}

export const NOT_NARROWED: Narrow = {labels: [], person: null, level: null, due: null}

/**
 * Whether a username can be put in a filter as it is: the server's
 * filter language has no way to say one with a space, a comma, a quote,
 * a bracket or `&` and `|` in it. Such a person isn't offered to narrow
 * by (ListNarrow), and one set all the same counts as not set.
 */
export function canAskFor(username: string): boolean {
	return /^[^\s,'"&|()]+$/.test(username)
}

const person = (narrow: Narrow): string | null => narrow.person !== null && canAskFor(narrow.person) ? narrow.person : null

/** How many parts are set. */
export function narrowedBy(narrow: Narrow): number {
	return Number(narrow.labels.length > 0) + Number(person(narrow) !== null) + Number(narrow.level !== null) + Number(narrow.due !== null)
}

export const dueChoices: readonly {value: DueWithin, label: string}[] = [
	{value: 'late', label: 'Overdue'},
	{value: 'today', label: 'Today'},
	{value: 'week', label: 'Next 7 days'},
]

/** A level in the server's filter language: the priorities that are shown as it (task.ts), said the shortest way. */
function ofLevel(level: Level): string {
	const among = prioritiesOf(level)
	if (among.includes(PRIORITIES[PRIORITIES.length - 1]!)) {
		return `priority >= ${among[0]}`
	}
	return among.length === 1 ? `priority = ${among[0]}` : `priority in ${among.join(',')}`
}

/** The fields of a task the narrowing says something about, besides its dates, as the server calls them. */
export function fieldsOf(narrow: Narrow): string[] {
	return [
		...(narrow.labels.length ? ['labels'] : []),
		...(person(narrow) !== null ? ['assignees'] : []),
		...(narrow.level !== null ? ['priority'] : []),
	]
}

/** The parts that don't depend on the day, in the server's filter language. */
function steady(narrow: Narrow): string[] {
	return [
		...(narrow.labels.length ? [`labels in ${narrow.labels.join(',')}`] : []),
		...(person(narrow) !== null ? [`assignees in ${person(narrow)}`] : []),
		...(narrow.level !== null ? [ofLevel(narrow.level)] : []),
	]
}

/** The days a task is due on, first and last, to be within what is asked. Null: no first, or no last. */
function span(due: DueWithin, today: Day): {from: Day | null, to: Day | null} {
	switch (due) {
		case 'late':
			return {from: null, to: addDays(today, -1)}
		case 'today':
			return {from: today, to: today}
		default:
			return {from: today, to: addDays(today, 6)}
	}
}

/**
 * What the server is asked, to be put beside whatever else is asked of
 * it with `&&`; empty when nothing is set. Of the due date it is asked
 * for somewhat more than is wanted (ZONES_SPAN, in days.ts): `keeps` then says
 * which of the answer falls on the right days.
 */
export function narrowFilter(narrow: Narrow, today: Day, zone: string): string {
	const parts = steady(narrow)
	if (narrow.due !== null) {
		const {from, to} = span(narrow.due, today)
		const at = (instant: number) => `'${new Date(instant).toISOString()}'`
		if (from !== null) {
			parts.push(`due_date >= ${at(startOfDay(from, zone).getTime() - ZONES_SPAN)}`)
		}
		if (to !== null) {
			parts.push(`due_date < ${at(startOfDay(addDays(to, 1), zone).getTime() + ZONES_SPAN)}`)
		}
	}
	return parts.join(' && ')
}

/** Whether a row the server sent is within what was asked: by the day it is due on, as the row shows it. */
export function keeps(row: Row, narrow: Narrow, today: Day): boolean {
	if (narrow.due === null) {
		return true
	}
	if (!row.due) {
		return false
	}
	const {from, to} = span(narrow.due, today)
	return (from === null || row.due.day >= from) && (to === null || row.due.day <= to)
}

/**
 * The same as a filter to keep: the open tasks of one list, with the day
 * said from "now" so that it is right on every day it is looked at. The
 * server works such days out in the person's own time zone.
 */
export function savedQuery(narrow: Narrow, list: number): string {
	const due = {
		late: ['due_date < now/d'],
		today: ['due_date >= now/d', 'due_date < now/d+1d'],
		week: ['due_date >= now/d', 'due_date < now/d+7d'],
	}
	return ['done = false', `project = ${list}`, ...steady(narrow), ...(narrow.due ? due[narrow.due] : [])].join(' && ')
}
