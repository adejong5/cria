import {describe, expect, it} from 'vitest'
import {afterCheck} from '@/client/queries/tasks'

describe('afterCheck', () => {
	const held = {id: 4, title: 'Milk', position: 300, comment_count: 2, done: false, due_date: '2026-12-18T00:00:00Z', labels: [{id: 1, title: 'errands'}]}

	it('takes what a check changes from the server\'s answer, and nothing else', () => {
		// As the server answers: no position without a view, no count of comments, and whatever else it has.
		const answer = {id: 4, title: 'Milk', position: 0, done: false, done_at: '0001-01-01T00:00:00Z', due_date: '2026-12-19T00:00:00Z', reminders: null, labels: null, updated: '2026-12-18T12:00:00Z'}
		expect(afterCheck(held, answer)).toEqual({
			...held,
			done_at: '0001-01-01T00:00:00Z',
			due_date: '2026-12-19T00:00:00Z',
			reminders: null,
			updated: '2026-12-18T12:00:00Z',
		})
	})

	it('leaves what the answer doesn\'t have', () => {
		expect(afterCheck(held, {done: true})).toEqual({...held, done: true})
	})
})
