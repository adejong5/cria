import {describe, expect, it} from 'vitest'
import {clockOf, dateOf, isDay, minutesOf, priorityOf, reminderOf, remindingOf, sayFrom, whenOf} from '@/tasks/edit'
import {levelOf} from '@/tasks/task'

describe('a date as a form has it', () => {
	it('is the day and the time in the zone', () => {
		expect(whenOf('2026-12-19T02:30:00Z', true, 'America/Chicago')).toEqual({day: '2026-12-18', minutes: 20 * 60 + 30})
	})

	it('is the day alone for a task without a time', () => {
		expect(whenOf('2026-12-18T06:00:00Z', false, 'America/Chicago')).toEqual({day: '2026-12-18', minutes: null})
	})

	it('is nothing for the server\'s "no date"', () => {
		expect(whenOf('0001-01-01T00:00:00Z', true, 'UTC')).toEqual({day: '', minutes: null})
		expect(whenOf(undefined, false, 'UTC')).toEqual({day: '', minutes: null})
	})

	it('goes back to the instant it came from', () => {
		expect(dateOf({day: '2026-12-18', minutes: 20 * 60 + 30}, 'America/Chicago')).toBe('2026-12-19T02:30:00.000Z')
		expect(dateOf({day: '2026-12-18', minutes: null}, 'America/Chicago')).toBe('2026-12-18T06:00:00.000Z')
		expect(dateOf({day: '', minutes: 600}, 'UTC')).toBeNull()
	})
})

describe('a time field', () => {
	it('writes minutes as a time', () => {
		expect(clockOf(17 * 60 + 5)).toBe('17:05')
		expect(clockOf(0)).toBe('00:00')
		expect(clockOf(null)).toBe('')
	})

	it('reads a time as minutes', () => {
		expect(minutesOf('17:05')).toBe(17 * 60 + 5)
		expect(minutesOf('09:30:00')).toBe(9 * 60 + 30)
		expect(minutesOf('')).toBeNull()
		expect(minutesOf('25:00')).toBeNull()
	})

	it('knows a day from something else', () => {
		expect(isDay('2026-12-18')).toBe(true)
		expect(isDay('')).toBe(false)
		expect(isDay('18.12.2026')).toBe(false)
	})
})

describe('priority', () => {
	it('is sent as the server counts it, and reads back as the same level', () => {
		for (const level of [1, 2, 3, 4] as const) {
			expect(levelOf(priorityOf(level))).toBe(level)
		}
	})
})

describe('a reminder', () => {
	it('that counts from a date is read in the largest unit that fits', () => {
		expect(remindingOf({relative_to: 'due_date', relative_period: -3600, reminder: '2026-12-18T11:00:00Z'}, 'UTC'))
			.toEqual({kind: 'from', anchor: 'due_date', amount: 1, unit: 'hours', after: false})
		expect(remindingOf({relative_to: 'start_date', relative_period: 172_800}, 'UTC'))
			.toEqual({kind: 'from', anchor: 'start_date', amount: 2, unit: 'days', after: true})
		expect(remindingOf({relative_to: 'end_date', relative_period: -5400}, 'UTC'))
			.toEqual({kind: 'from', anchor: 'end_date', amount: 90, unit: 'minutes', after: false})
		expect(remindingOf({relative_to: 'due_date', relative_period: 0}, 'UTC'))
			.toEqual({kind: 'from', anchor: 'due_date', amount: 0, unit: 'minutes', after: false})
	})

	it('at a set time is read where the person is', () => {
		expect(remindingOf({reminder: '2026-12-25T15:00:00Z', relative_to: '', relative_period: 0}, 'America/Chicago'))
			.toEqual({kind: 'at', when: {day: '2026-12-25', minutes: 9 * 60}})
	})

	it('is sent as the server has it', () => {
		expect(reminderOf({kind: 'from', anchor: 'due_date', amount: 1, unit: 'hours', after: false}, 'UTC'))
			.toEqual({relative_to: 'due_date', relative_period: -3600})
		expect(reminderOf({kind: 'from', anchor: 'due_date', amount: 3, unit: 'days', after: true}, 'UTC'))
			.toEqual({relative_to: 'due_date', relative_period: 259_200})
		expect(reminderOf({kind: 'at', when: {day: '2026-12-25', minutes: 9 * 60}}, 'America/Chicago'))
			.toEqual({reminder: '2026-12-25T15:00:00.000Z'})
	})

	it('at a day without a time is at nine that morning; without a day it is none', () => {
		expect(reminderOf({kind: 'at', when: {day: '2026-12-25', minutes: null}}, 'UTC')).toEqual({reminder: '2026-12-25T09:00:00.000Z'})
		expect(reminderOf({kind: 'at', when: {day: '', minutes: null}}, 'UTC')).toBeNull()
	})

	it('says itself in words', () => {
		expect(sayFrom({kind: 'from', anchor: 'due_date', amount: 1, unit: 'hours', after: false})).toBe('1 hour before it is due')
		expect(sayFrom({kind: 'from', anchor: 'start_date', amount: 2, unit: 'days', after: true})).toBe('2 days after it starts')
		expect(sayFrom({kind: 'from', anchor: 'end_date', amount: 0, unit: 'minutes', after: false})).toBe('When it ends')
	})
})
