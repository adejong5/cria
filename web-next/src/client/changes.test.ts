import {QueryClient} from '@tanstack/vue-query'
import {describe, expect, it, vi} from 'vitest'
import {changesTo} from './changes'

function client() {
	const queries = new QueryClient()
	const asked = vi.spyOn(queries, 'invalidateQueries').mockResolvedValue()
	return {queries, keys: () => asked.mock.calls.map(([filter]) => typeof filter === 'function' ? filter().queryKey : filter?.queryKey)}
}

describe('changes on their way', () => {
	it('asks again once, after the last of several', () => {
		const {queries, keys} = client()
		const changes = changesTo(['things'])
		changes.began(queries)
		changes.began(queries)
		expect(changes.ended(queries)).toBeUndefined()
		expect(keys()).toEqual([])
		expect(changes.ended(queries)).toBeInstanceOf(Promise)
		expect(keys()).toEqual([['things']])
	})

	it('asks when two answers arrive together', () => {
		const {queries, keys} = client()
		const changes = changesTo(['things'])
		changes.began(queries)
		changes.began(queries)
		void changes.ended(queries)
		void changes.ended(queries)
		expect(keys()).toHaveLength(1)
	})

	it('asks for the part that was touched, and for everything when the parts differ', () => {
		const {queries, keys} = client()
		const changes = changesTo(['things'])
		changes.began(queries)
		void changes.ended(queries, ['things', 1])
		changes.began(queries)
		changes.began(queries)
		void changes.ended(queries, ['things', 1])
		void changes.ended(queries, ['things', 2])
		expect(keys()).toEqual([['things', 1], ['things']])
	})

	it('counts a change that touched nothing listed, and asks for nothing on its account', () => {
		const {queries, keys} = client()
		const changes = changesTo(['things'])
		changes.began(queries)
		expect(changes.ended(queries, null)).toBeUndefined()
		expect(keys()).toEqual([])

		// Beside another, it adds nothing to what that one touched, whichever has its answer last.
		changes.began(queries)
		changes.began(queries)
		void changes.ended(queries, ['things', 1])
		expect(keys()).toEqual([])
		void changes.ended(queries, null)
		expect(keys()).toEqual([['things', 1]])

		changes.began(queries)
		changes.began(queries)
		void changes.ended(queries, null)
		void changes.ended(queries, ['things', 2])
		expect(keys()).toEqual([['things', 1], ['things', 2]])
	})

	it('leaves the asking to a change that is on its way', () => {
		const {queries, keys} = client()
		const changes = changesTo(['things'])
		changes.began(queries)
		expect(changes.again(queries)).toBeUndefined()
		void changes.ended(queries)
		void changes.again(queries)
		expect(keys()).toEqual([['things'], ['things']])
	})

	it('counts each kind and each client apart', () => {
		const {queries, keys} = client()
		const other = client()
		const things = changesTo(['things'])
		const others = changesTo(['others'])
		things.began(queries)
		void others.again(queries)
		void things.again(other.queries)
		expect(keys()).toEqual([['others']])
		expect(other.keys()).toEqual([['things']])
	})
})
