import {describe, expect, it} from 'vitest'
import {canAskFor, keeps, type Narrow, narrowedBy, narrowFilter, notNarrowed, savedQuery} from '@/filters/narrow'
import type {Row} from '@/tasks/rows'

const narrow = (set: Partial<Narrow>): Narrow => ({...notNarrowed(), ...set})
const dueOn = (day: string | null) => ({due: day === null ? null : {day}}) as unknown as Row

describe('narrowing a list', () => {
	it('asks the server nothing when nothing is set', () => {
		expect(narrowFilter(notNarrowed(), '2026-12-18', 'UTC')).toBe('')
		expect(narrowedBy(notNarrowed())).toBe(0)
	})

	it('says labels, a person and a priority in the server\'s words', () => {
		expect(narrowFilter(narrow({labels: [7, 8], person: 'sam', level: 1}), '2026-12-18', 'UTC'))
			.toBe('labels in 7,8 && assignees in sam && priority >= 4')
		expect(narrowedBy(narrow({labels: [7, 8], person: 'sam', level: 1}))).toBe(3)
	})

	it('says each level as the server counts priority', () => {
		const said = ([1, 2, 3, 4] as const).map(level => narrowFilter(narrow({level}), '2026-12-18', 'UTC'))
		expect(said).toEqual(['priority >= 4', 'priority = 3', 'priority in 1,2', 'priority = 0'])
	})

	it('leaves out a name that could be read as more than a name', () => {
		expect(narrowFilter(narrow({person: 'sam || done = true'}), '2026-12-18', 'UTC')).toBe('')
		// And doesn't count as narrowing: the whole list shows, and the button says so.
		expect(narrowedBy(narrow({person: 'sam || done = true'}))).toBe(0)
		expect(savedQuery(narrow({person: 'a,b'}), 2)).toBe('done = false && project = 2')
		expect(['sam', 'sam.doe', 'sam doe', 'a,b', 'o\'neil'].map(canAskFor)).toEqual([true, true, false, false, false])
	})

	it('asks for more days than are wanted, and keeps the ones that are', () => {
		// Today, in Chicago: asked for from 26 hours before the day starts there to 26 hours after it ends.
		expect(narrowFilter(narrow({due: 'today'}), '2026-12-18', 'America/Chicago'))
			.toBe('due_date >= \'2026-12-17T04:00:00.000Z\' && due_date < \'2026-12-20T08:00:00.000Z\'')
		const today = narrow({due: 'today'})
		expect([dueOn('2026-12-17'), dueOn('2026-12-18'), dueOn('2026-12-19'), dueOn(null)].map(row => keeps(row, today, '2026-12-18')))
			.toEqual([false, true, false, false])
	})

	it('counts what is late up to yesterday, and the week from today for seven days', () => {
		const days = ['2026-12-17', '2026-12-18', '2026-12-24', '2026-12-25'].map(dueOn)
		expect(days.map(row => keeps(row, narrow({due: 'late'}), '2026-12-18'))).toEqual([true, false, false, false])
		expect(days.map(row => keeps(row, narrow({due: 'week'}), '2026-12-18'))).toEqual([false, true, true, false])
		expect(narrowFilter(narrow({due: 'late'}), '2026-12-18', 'UTC')).toBe('due_date < \'2026-12-19T02:00:00.000Z\'')
	})

	it('keeps every row when no day is asked for', () => {
		expect(keeps(dueOn(null), narrow({level: 2}), '2026-12-18')).toBe(true)
	})

	it('is said as a filter to keep, with the day counted from now', () => {
		expect(savedQuery(narrow({labels: [7], due: 'week'}), 2))
			.toBe('done = false && project = 2 && labels in 7 && due_date >= now/d && due_date < now/d+7d')
		expect(savedQuery(narrow({person: 'sam', due: 'late'}), 2)).toBe('done = false && project = 2 && assignees in sam && due_date < now/d')
		expect(savedQuery(notNarrowed(), 2)).toBe('done = false && project = 2')
	})
})
