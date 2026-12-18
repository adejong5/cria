import {describe, expect, it, vi} from 'vitest'
import {everyPage} from '@/client/pages'

describe('everyPage', () => {
	it('asks for the first page, then for the rest of them, and keeps their order', async () => {
		const ask = vi.fn(async (page: number) => ({items: [page * 10, page * 10 + 1], total_pages: 3}))
		expect(await everyPage(ask)).toEqual([10, 11, 20, 21, 30, 31])
		expect(ask.mock.calls.map(call => call[0])).toEqual([1, 2, 3])
	})

	it('takes a single page, and an empty list', async () => {
		expect(await everyPage(async () => ({items: ['a'], total_pages: 1}))).toEqual(['a'])
		expect(await everyPage(async () => ({items: null, total_pages: 0}))).toEqual([])
		expect(await everyPage(async () => ({}))).toEqual([])
	})

	it('asks for the rest a few at a time, not one after another', async () => {
		let waiting = 0
		let most = 0
		const ask = vi.fn(async (page: number) => {
			most = Math.max(most, ++waiting)
			await Promise.resolve()
			waiting--
			return {items: [page], total_pages: 20}
		})
		expect(await everyPage(ask)).toEqual(Array.from({length: 20}, (_, index) => index + 1))
		expect(most).toBe(6)
	})

	it('asks for no more when the first page is empty, and refuses a list of more pages than can be', async () => {
		const empty = vi.fn(async () => ({items: [], total_pages: 50}))
		expect(await everyPage(empty)).toEqual([])
		expect(empty).toHaveBeenCalledTimes(1)

		const endless = vi.fn(async (page: number) => ({items: [page], total_pages: 100000}))
		await expect(everyPage(endless)).rejects.toThrow('more than can be shown')
		expect(endless).toHaveBeenCalledTimes(1)
	})
})
