import {describe, expect, it, vi} from 'vitest'
import {everyPage} from '@/client/pages'

describe('everyPage', () => {
	it('asks for one page after another until there are no more', async () => {
		const ask = vi.fn(async (page: number) => ({items: [page * 10, page * 10 + 1], total_pages: 3}))
		expect(await everyPage(ask)).toEqual([10, 11, 20, 21, 30, 31])
		expect(ask.mock.calls.map(call => call[0])).toEqual([1, 2, 3])
	})

	it('takes a single page, and an empty list', async () => {
		expect(await everyPage(async () => ({items: ['a'], total_pages: 1}))).toEqual(['a'])
		expect(await everyPage(async () => ({items: null, total_pages: 0}))).toEqual([])
		expect(await everyPage(async () => ({}))).toEqual([])
	})

	it('stops when a page comes back empty, whatever the count says', async () => {
		const ask = vi.fn(async (page: number) => ({items: page === 1 ? ['a'] : [], total_pages: 50}))
		expect(await everyPage(ask)).toEqual(['a'])
		expect(ask).toHaveBeenCalledTimes(2)
	})
})
