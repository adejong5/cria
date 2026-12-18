import {beforeEach, describe, expect, it} from 'vitest'
import {DEFAULT_SORT, resetSorts, setSort, sortOf, sortParams, SORTS_KEY} from '@/tasks/sorts'

beforeEach(() => {
	localStorage.clear()
	resetSorts()
})

describe('a list\'s order', () => {
	it('is the usual one until another is chosen, and is kept for each list and person', () => {
		expect(sortOf(1, 4)).toBe(DEFAULT_SORT)
		setSort(1, 4, 'title')
		setSort(1, 5, 'due')
		expect(sortOf(1, 4)).toBe('title')
		expect(sortOf(1, 5)).toBe('due')
		expect(sortOf(2, 4)).toBe(DEFAULT_SORT)

		// As after a reload.
		resetSorts()
		expect(sortOf(1, 4)).toBe('title')
		expect(sortOf(1, 5)).toBe('due')
	})

	it('keeps nothing for the usual order, or for nobody', () => {
		setSort(1, 4, 'title')
		setSort(1, 4, 'manual')
		setSort(undefined, 4, 'due')
		expect(localStorage.getItem(SORTS_KEY)).toBe('{}')
		expect(sortOf(undefined, 4)).toBe(DEFAULT_SORT)
	})

	it('takes anything unreadable in storage for nothing chosen', () => {
		for (const stored of ['{', '"title"', '[1]', '{"1:4": "sideways", "1:5": 3, "1:6": "due"}']) {
			localStorage.setItem(SORTS_KEY, stored)
			resetSorts()
			expect(sortOf(1, 4), stored).toBe(DEFAULT_SORT)
		}
		expect(sortOf(1, 6)).toBe('due')
	})
})

describe('sortParams', () => {
	it('ends every order on the id, so that pages don\'t overlap', () => {
		for (const sort of ['manual', 'title', 'due', 'priority'] as const) {
			const {sort_by, order_by} = sortParams(sort)
			expect(sort_by.at(-1)).toBe('id')
			expect(order_by).toHaveLength(sort_by.length)
		}
		expect(sortParams('priority')).toEqual({sort_by: ['priority', 'due_date', 'id'], order_by: ['desc', 'asc', 'asc']})
	})
})
