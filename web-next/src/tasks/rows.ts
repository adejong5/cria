import type {Schedule} from '@/client/generated/types.gen'
import {positionBetween} from '@/lists/tree'
import type {Day} from '@/tasks/days'
import {type Due, dueOf, type Level, levelOf, type Marks, marksOf, type Task} from '@/tasks/task'

/** A page of tasks, as the server sent it, with the schedules of its tasks. */
export interface Loaded {
	tasks: Task[]
	schedules: Schedule[]
}

/**
 * A task as a row shows it. Nothing here depends on the time of day: rows
 * are made again when tasks or the time zone change, not as the clock
 * moves. Whether a task is late is the row's own to work out (TaskRow).
 */
export interface Row {
	task: Task
	schedule: Schedule | undefined
	due: Due | null
	level: Level
	marks: Marks
}

/**
 * The tasks of the pages held, each once, as rows, read in a time zone. A task can be on two
 * pages for a moment, when one before it was checked off between them.
 */
export function rowsFrom(pages: readonly Loaded[] | undefined, zone: string, locale?: string): Row[] {
	const schedules = new Map<number, Schedule>()
	const seen = new Set<number>()
	const rows: Row[] = []
	for (const page of pages ?? []) {
		for (const schedule of page.schedules) {
			if (schedule.task_id !== undefined) {
				schedules.set(schedule.task_id, schedule)
			}
		}
	}
	for (const page of pages ?? []) {
		for (const task of page.tasks) {
			if (seen.has(task.id)) {
				continue
			}
			seen.add(task.id)
			const schedule = schedules.get(task.id)
			rows.push({
				task,
				schedule,
				due: dueOf(task, schedule, zone, locale),
				level: levelOf(task.priority),
				marks: marksOf(task, schedule),
			})
		}
	}
	return rows
}

/** Within a day: what has a time first, by its time; then the rest, the most urgent first. */
function withinDay(a: Row, b: Row): number {
	const timed = Number(b.due!.time !== null) - Number(a.due!.time !== null)
	if (timed) {
		return timed
	}
	if (a.due!.time !== null) {
		return a.due!.instant.getTime() - b.due!.instant.getTime() || a.task.id - b.task.id
	}
	return a.level - b.level || a.task.id - b.task.id
}

function byDay(a: Row, b: Row): number {
	return a.due!.day < b.due!.day ? -1 : a.due!.day > b.due!.day ? 1 : withinDay(a, b)
}

/**
 * A list in due-date order, tidied. The server orders by the instant
 * stored, and a task without a time is due on a day: among neighbours the
 * two can disagree. Tasks without a date stay last, as the server has them.
 */
export function byDue(rows: readonly Row[]): Row[] {
	return [...rows.filter(row => row.due !== null).sort(byDay), ...rows.filter(row => row.due === null)]
}

/**
 * Where tasks of every list are shown together, the ones that are someone
 * else's to do are left out: a task is the person's own when it is
 * assigned to them, or to nobody.
 */
export function ownOnly(rows: readonly Row[], person: number | undefined): Row[] {
	return rows.filter(row => {
		const people = row.task.assignees ?? []
		return people.length === 0 || people.some(each => each.id === person)
	})
}

/** What Today shows: what is late, the longest overdue first, then what is due today. */
export function forToday(rows: readonly Row[], today: Day): {late: Row[], today: Row[]} {
	const open = rows.filter(row => row.due !== null && !row.task.done)
	return {
		late: open.filter(row => row.due!.day < today).sort(byDay),
		today: open.filter(row => row.due!.day === today).sort(withinDay),
	}
}

/** The rows due on a day, in the order a day has them: what has a time first, then the most urgent. */
export function dueOn(rows: readonly Row[], day: Day): Row[] {
	return rows.filter(row => row.due?.day === day).sort(withinDay)
}

/** What Upcoming shows: the days after today that have something due, in order. */
export function forUpcoming(rows: readonly Row[], today: Day): {day: Day, rows: Row[]}[] {
	const days = new Map<Day, Row[]>()
	for (const row of rows) {
		if (row.due !== null && !row.task.done && row.due.day > today) {
			const inDay = days.get(row.due.day)
			if (inDay) {
				inDay.push(row)
			} else {
				days.set(row.due.day, [row])
			}
		}
	}
	return [...days.entries()]
		.sort(([a], [b]) => a < b ? -1 : 1)
		.map(([day, inDay]) => ({day, rows: inDay.sort(withinDay)}))
}

/**
 * The position that puts a task at `index` among the others of a list in
 * its manual order (counted without the task itself), or null when that
 * is where it is already.
 */
export function positionAt(tasks: readonly Task[], id: number, index: number): number | null {
	const from = tasks.findIndex(task => task.id === id)
	const others = tasks.filter(task => task.id !== id)
	if (from < 0 || index === from || index < 0 || index > others.length) {
		return null
	}
	return positionBetween(others[index - 1]?.position, others[index]?.position)
}

/**
 * Pages in manual order with one task at a new position: every page keeps
 * its length, the tasks move through them.
 */
export function moved<Page extends Loaded>(pages: readonly Page[], id: number, position: number): Page[] {
	const all = pages.flatMap(page => page.tasks).map(task => task.id === id ? {...task, position} : task)
	// Sorting keeps the order of tasks that share a position.
	all.sort((a, b) => (a.position ?? 0) - (b.position ?? 0))
	let at = 0
	return pages.map(page => {
		const tasks = all.slice(at, at + page.tasks.length)
		at += page.tasks.length
		return {...page, tasks}
	})
}
