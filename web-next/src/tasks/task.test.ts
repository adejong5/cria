import {describe, expect, it} from 'vitest'
import {dueOf, instantOf, isOverdue, levelOf, marksOf} from '@/tasks/task'

describe('instantOf', () => {
	it('is null for no date, the server\'s "no date", and nonsense', () => {
		expect(instantOf(undefined)).toBeNull()
		expect(instantOf('')).toBeNull()
		expect(instantOf('0001-01-01T00:00:00Z')).toBeNull()
		expect(instantOf('not a date')).toBeNull()
		expect(instantOf('2026-12-18T15:00:00Z')?.toISOString()).toBe('2026-12-18T15:00:00.000Z')
	})
})

describe('dueOf', () => {
	it('is nothing for a task without a due date', () => {
		expect(dueOf({due_date: '0001-01-01T00:00:00Z'}, undefined, 'UTC')).toBeNull()
		expect(dueOf({}, {has_time: true}, 'UTC')).toBeNull()
	})

	it('reads a task with a time where the person is', () => {
		const task = {due_date: '2026-12-19T03:30:00Z'}
		expect(dueOf(task, {has_time: true, timezone: 'Europe/Berlin'}, 'America/Chicago', 'en-US')).toMatchObject({day: '2026-12-18', time: '9:30 PM'})
		expect(dueOf(task, {has_time: true, timezone: 'Europe/Berlin'}, 'Asia/Tokyo', 'en-GB')).toMatchObject({day: '2026-12-19', time: '12:30'})
	})

	it('reads a task without a time as the day it was meant, wherever the person is now', () => {
		// Due on the 19th, saved by someone in Berlin as their midnight.
		const task = {due_date: '2026-12-18T23:00:00Z'}
		const schedule = {has_time: false, timezone: 'Europe/Berlin'}
		for (const zone of ['America/Chicago', 'UTC', 'Asia/Tokyo', 'Pacific/Auckland']) {
			expect(dueOf(task, schedule, zone), zone).toMatchObject({day: '2026-12-19', time: null})
		}
	})

	it('takes a task without a saved schedule to have no time, in the person\'s own zone', () => {
		const task = {due_date: '2026-12-18T15:00:00Z'}
		expect(dueOf(task, undefined, 'America/Chicago')).toMatchObject({day: '2026-12-18', time: null})
		expect(dueOf(task, {has_time: false, timezone: ''}, 'Pacific/Auckland')).toMatchObject({day: '2026-12-19', time: null})
	})
})

describe('isOverdue', () => {
	const now = new Date('2026-12-18T18:00:00Z')

	it('is a past day, or a past time today', () => {
		const at = (iso: string, time: string | null, day: string) => ({instant: new Date(iso), day, time})
		expect(isOverdue(at('2026-12-17T12:00:00Z', null, '2026-12-17'), '2026-12-18', now)).toBe(true)
		// Due today without a time: not late until the day is over.
		expect(isOverdue(at('2026-12-18T00:00:00Z', null, '2026-12-18'), '2026-12-18', now)).toBe(false)
		expect(isOverdue(at('2026-12-18T17:00:00Z', '5:00 PM', '2026-12-18'), '2026-12-18', now)).toBe(true)
		expect(isOverdue(at('2026-12-18T19:00:00Z', '7:00 PM', '2026-12-18'), '2026-12-18', now)).toBe(false)
		expect(isOverdue(at('2026-12-19T19:00:00Z', null, '2026-12-19'), '2026-12-18', now)).toBe(false)
	})
})

describe('levelOf', () => {
	it('turns the server\'s priority into P1 to P4', () => {
		expect([5, 4, 3, 2, 1, 0, undefined, null].map(levelOf)).toEqual([1, 1, 2, 3, 3, 4, 4, 4])
	})
})

describe('marksOf', () => {
	it('marks nothing on a plain task', () => {
		expect(marksOf({title: 'Plain', description: '<p></p>'}, undefined)).toEqual({repeats: false, stalled: false, notes: false, comments: 0, attachments: 0, subtasks: null})
	})

	it('marks what a task has', () => {
		expect(marksOf({
			description: '<p>Bring the receipt</p>',
			comment_count: 3,
			attachments: [{}, {}],
			related_tasks: {subtask: [{done: true}, {done: false}, {done: false}], related: [{}]},
		}, {rrule: 'FREQ=WEEKLY'})).toEqual({repeats: true, stalled: false, notes: true, comments: 3, attachments: 2, subtasks: {done: 1, all: 3}})
	})

	it('marks a rule that gives no next date, once the server says so', () => {
		expect(marksOf({}, {rrule: 'FREQ=WEEKLY', rule_stalled: true}).stalled).toBe(true)
		expect(marksOf({}, {rrule: 'FREQ=WEEKLY'}).stalled).toBe(false)
		expect(marksOf({}, {rrule: '', rule_stalled: true}).stalled).toBe(false)
	})

	it('knows the classic app\'s repeats too', () => {
		expect(marksOf({repeat_after: 86400}, undefined).repeats).toBe(true)
		expect(marksOf({repeat_mode: 1}, {rrule: ''}).repeats).toBe(true)
		expect(marksOf({repeat_mode: 0, repeat_after: 0}, {rrule: ''}).repeats).toBe(false)
	})
})
