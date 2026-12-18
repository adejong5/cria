import {describe, expect, it} from 'vitest'
import {byDue, forToday, forUpcoming, moved, ownOnly, positionAt, rowsFrom, type When} from '@/tasks/rows'
import type {Task} from '@/tasks/task'

const when: When = {now: new Date('2026-12-18T18:00:00Z'), today: '2026-12-18', zone: 'UTC', locale: 'en-US'}

function task(id: number, more: Partial<Task> = {}): Task {
	return {id, title: `Task ${id}`, ...more}
}

const titles = (rows: readonly {task: Task}[]) => rows.map(row => row.task.id)

describe('rowsFrom', () => {
	it('gives every task once, with its schedule, across pages', () => {
		const rows = rowsFrom([
			{tasks: [task(1, {due_date: '2026-12-18T17:00:00Z', priority: 4}), task(2)], schedules: [{task_id: 1, has_time: true}]},
			{tasks: [task(2), task(3, {due_date: '2026-12-17T00:00:00Z'})], schedules: [{task_id: 3, has_time: false, rrule: 'FREQ=DAILY'}]},
		], when)
		expect(titles(rows)).toEqual([1, 2, 3])
		expect(rows[0]).toMatchObject({level: 1, overdue: true, due: {day: '2026-12-18', time: '5:00 PM'}})
		expect(rows[1]).toMatchObject({level: 4, overdue: false, due: null})
		expect(rows[2]).toMatchObject({overdue: true, due: {day: '2026-12-17', time: null}, marks: {repeats: true}})
		expect(rowsFrom(undefined, when)).toEqual([])
	})

	it('never calls a finished task late', () => {
		const [row] = rowsFrom([{tasks: [task(1, {due_date: '2026-12-01T00:00:00Z', done: true})], schedules: []}], when)
		expect(row?.overdue).toBe(false)
	})
})

describe('forToday', () => {
	it('has what is late, the longest overdue first, then today: timed by time, then the rest by priority', () => {
		const rows = rowsFrom([{
			tasks: [
				task(1, {due_date: '2026-12-18T20:00:00Z'}),
				task(2, {due_date: '2026-12-18T00:00:00Z'}),
				task(3, {due_date: '2026-12-18T09:00:00Z'}),
				task(4, {due_date: '2026-12-18T00:00:00Z', priority: 4}),
				task(5, {due_date: '2026-12-17T00:00:00Z'}),
				task(6, {due_date: '2026-12-10T00:00:00Z'}),
				task(7, {due_date: '2026-12-19T00:00:00Z'}),
				task(8),
				task(9, {due_date: '2026-12-18T00:00:00Z', done: true}),
			],
			schedules: [{task_id: 1, has_time: true}, {task_id: 3, has_time: true}],
		}], when)
		const groups = forToday(rows, when.today)
		expect(titles(groups.late)).toEqual([6, 5])
		expect(titles(groups.today)).toEqual([3, 1, 4, 2])
	})

	it('takes the day of a task without a time from where it was meant, not from where it is read', () => {
		// Meant for the 19th in Berlin: on the 18th in Honolulu it is still not today's.
		const page = {tasks: [task(1, {due_date: '2026-12-18T23:00:00Z'})], schedules: [{task_id: 1, has_time: false, timezone: 'Europe/Berlin'}]}
		const honolulu = {...when, zone: 'Pacific/Honolulu', today: '2026-12-18'}
		expect(titles(forToday(rowsFrom([page], honolulu), honolulu.today).today)).toEqual([])
		expect(forUpcoming(rowsFrom([page], honolulu), honolulu.today).map(group => group.day)).toEqual(['2026-12-19'])
	})

	it('takes the day of a task with a time from where it is read', () => {
		const page = {tasks: [task(1, {due_date: '2026-12-19T03:00:00Z'})], schedules: [{task_id: 1, has_time: true, timezone: 'Europe/Berlin'}]}
		const chicago = {...when, zone: 'America/Chicago'}
		expect(titles(forToday(rowsFrom([page], chicago), chicago.today).today)).toEqual([1])
		expect(titles(forToday(rowsFrom([page], when), when.today).today)).toEqual([])
	})
})

describe('forUpcoming', () => {
	it('groups what is due after today by day, in order', () => {
		const rows = rowsFrom([{
			tasks: [
				task(1, {due_date: '2026-12-21T00:00:00Z'}),
				task(2, {due_date: '2026-12-19T15:00:00Z'}),
				task(3, {due_date: '2026-12-19T00:00:00Z'}),
				task(4, {due_date: '2026-12-18T00:00:00Z'}),
				task(5),
			],
			schedules: [{task_id: 2, has_time: true}],
		}], when)
		expect(forUpcoming(rows, when.today).map(group => [group.day, titles(group.rows)])).toEqual([
			['2026-12-19', [2, 3]],
			['2026-12-21', [1]],
		])
	})
})

describe('byDue', () => {
	it('orders by day, and leaves tasks without a date last', () => {
		const rows = rowsFrom([{
			tasks: [
				// Meant for the 19th in Berlin: the server has it before the one below.
				task(1, {due_date: '2026-12-18T23:00:00Z'}),
				task(2, {due_date: '2026-12-18T23:30:00Z'}),
				task(3),
			],
			schedules: [{task_id: 1, has_time: false, timezone: 'Europe/Berlin'}],
		}], when)
		expect(titles(byDue(rows))).toEqual([2, 1, 3])
	})
})

describe('ownOnly', () => {
	it('leaves out what is assigned to someone else alone', () => {
		const rows = rowsFrom([{
			tasks: [task(1), task(2, {assignees: [{id: 7}]}), task(3, {assignees: [{id: 8}]}), task(4, {assignees: [{id: 8}, {id: 7}]})],
			schedules: [],
		}], when)
		expect(titles(ownOnly(rows, 7))).toEqual([1, 2, 4])
	})
})

describe('positionAt', () => {
	const tasks = [task(1, {position: 100}), task(2, {position: 200}), task(3, {position: 400})]

	it('is between the neighbours it lands among', () => {
		expect(positionAt(tasks, 3, 1)).toBe(150)
		expect(positionAt(tasks, 1, 1)).toBe(300)
		expect(positionAt(tasks, 3, 0)).toBe(50)
		expect(positionAt(tasks, 1, 2)).toBe(400 + 2 ** 16)
	})

	it('is nothing for where the task is already, or nowhere', () => {
		expect(positionAt(tasks, 2, 1)).toBeNull()
		expect(positionAt(tasks, 1, -1)).toBeNull()
		expect(positionAt(tasks, 3, 3)).toBeNull()
		expect(positionAt(tasks, 9, 0)).toBeNull()
	})
})

describe('moved', () => {
	it('moves a task through the pages, which keep their lengths', () => {
		const pages = [
			{tasks: [task(1, {position: 100}), task(2, {position: 200})], schedules: [], page: 1},
			{tasks: [task(3, {position: 300})], schedules: [], page: 2},
		]
		const after = moved(pages, 3, 50)
		expect(after.map(page => page.tasks.map(each => each.id))).toEqual([[3, 1], [2]])
		expect(after.map(page => page.page)).toEqual([1, 2])
		// What was held is left as it was.
		expect(pages[0]?.tasks.map(each => each.id)).toEqual([1, 2])
	})
})
