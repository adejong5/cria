import type {Schedule, Task as ApiTask} from '@/client/generated/types.gen'
import {type Day, dayIn, knownZone, timeIn} from '@/tasks/days'

/** A task that is saved: it has an id. */
export type Task = ApiTask & {id: number}

export function isTask(task: ApiTask): task is Task {
	return typeof task.id === 'number' && task.id > 0
}

/** The instant in a date field of a task, or null when it has none: the server sends the year 1 for "no date". */
export function instantOf(date: string | undefined | null): Date | null {
	if (!date || date.startsWith('0001-01-01')) {
		return null
	}
	const instant = new Date(date)
	return Number.isNaN(instant.getTime()) ? null : instant
}

/** When a task is due, as its person reads it. */
export interface Due {
	instant: Date
	/** The day it is due, where the person is, or for a task without a time, the day that was meant. */
	day: Day
	/** The time of day, only for a task that has one. */
	time: string | null
}

/**
 * When a task is due. With a time (the schedule's `has_time`), it is due at
 * an instant: its day and time are read where the person is. Without one,
 * it is due on a day, whatever time is stored: the day that instant has in
 * the schedule's own time zone, which is where it was meant. A task without
 * a saved schedule (made outside Cria) has no time, and its zone is taken to
 * be the person's.
 */
export function dueOf(task: Pick<ApiTask, 'due_date'>, schedule: Schedule | undefined, zone: string, locale?: string): Due | null {
	const instant = instantOf(task.due_date)
	if (!instant) {
		return null
	}
	if (schedule?.has_time) {
		return {instant, day: dayIn(instant, zone), time: timeIn(instant, zone, locale)}
	}
	return {instant, day: dayIn(instant, schedule?.timezone ? knownZone(schedule.timezone) : zone), time: null}
}

/** Whether a task is late: its day is past, or for a task with a time, its time today is. */
export function isOverdue(due: Due, today: Day, now: Date): boolean {
	return due.day < today || (due.time !== null && due.instant.getTime() < now.getTime())
}

/** Priority the Todoist way: P1 (urgent) to P4 (none). */
export type Level = 1 | 2 | 3 | 4

/**
 * The server counts priority upwards: 0 none, 1 low, 2 medium, 3 high,
 * 4 urgent, 5 "do now". Shown as P1 to P4: urgent and above, high, medium
 * and low, none.
 */
export function levelOf(priority: number | undefined | null): Level {
	const value = priority ?? 0
	if (value >= 4) {
		return 1
	}
	if (value === 3) {
		return 2
	}
	return value >= 1 ? 3 : 4
}

/** Every priority the server has, lowest first. */
export const PRIORITIES: readonly number[] = [0, 1, 2, 3, 4, 5]

/** The server's priorities that are shown as a level. */
export function prioritiesOf(level: Level): number[] {
	return PRIORITIES.filter(priority => levelOf(priority) === level)
}

/** What a row marks about a task, besides what it writes out. */
export interface Marks {
	repeats: boolean
	/** Its rule gives no next date from where the task is now: completing it ends the repeat. */
	stalled: boolean
	notes: boolean
	comments: number
	attachments: number
	subtasks: {done: number, all: number} | null
}

/**
 * Whether a task's repeat has stalled: it has a rule, and the server
 * says the rule gives no next date from where the task is now.
 * Completing the task then ends the repeat.
 */
export function isStalled(schedule: Schedule | undefined): boolean {
	return Boolean(schedule?.rrule) && schedule?.rule_stalled === true
}

/** What a stalled repeat means, for whoever looks at the task. Whoever can change it is also told how (RepeatField). */
export const STALLED = 'This rule gives no next date from where the task is now. Completing the task will end the repeat.'

export function marksOf(task: ApiTask, schedule: Schedule | undefined): Marks {
	const subtasks = task.related_tasks?.subtask ?? []
	// An editor leaves an empty paragraph behind: that is no note.
	const notes = (task.description ?? '').replace(/<[^>]*>/g, '').trim() !== ''
	return {
		repeats: Boolean(schedule?.rrule) || (task.repeat_after ?? 0) > 0 || task.repeat_mode === 1,
		stalled: isStalled(schedule),
		notes,
		comments: task.comment_count ?? 0,
		attachments: task.attachments?.length ?? 0,
		subtasks: subtasks.length ? {done: subtasks.filter(each => each.done).length, all: subtasks.length} : null,
	}
}
