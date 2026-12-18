import {QueryClient} from '@tanstack/vue-query'
import {describe, expect, it} from 'vitest'
import {inItsTurn, settle, turnsLeft} from '@/client/queries/turns'

function held() {
	let let_go!: () => void
	const until = new Promise<void>(resolve => {
		let_go = resolve
	})
	return {until, letGo: let_go}
}

describe('changes to one task', () => {
	it('are sent one after the other, in the order they were made', async () => {
		const queries = new QueryClient()
		const first = held()
		const order: string[] = []
		const one = inItsTurn(queries, 5, async () => {
			order.push('first sent')
			await first.until
			order.push('first answered')
		})
		const two = inItsTurn(queries, 5, async () => {
			order.push('second sent')
		})
		await Promise.resolve()
		expect(order).toEqual(['first sent'])
		expect(turnsLeft(queries, 5)).toBe(2)
		first.letGo()
		await Promise.all([one, two])
		expect(order).toEqual(['first sent', 'first answered', 'second sent'])
		expect(turnsLeft(queries, 5)).toBe(0)
	})

	it('go on after one that failed, and that one still fails for whoever made it', async () => {
		const queries = new QueryClient()
		const one = inItsTurn(queries, 5, () => Promise.reject(new Error('refused')))
		const two = inItsTurn(queries, 5, () => Promise.resolve('saved'))
		await expect(one).rejects.toThrow('refused')
		await expect(two).resolves.toBe('saved')
	})

	it('leave what is to be asked again to the one that ends last', async () => {
		const queries = new QueryClient()
		const second = held()
		const one = inItsTurn(queries, 5, () => Promise.resolve())
		const two = inItsTurn(queries, 5, () => second.until)
		await one
		// Another change is on its way: nothing is asked yet.
		expect(settle(queries, 5, ['task'])).toEqual([])
		second.letGo()
		await two
		// The last one leaves nothing itself, and asks what the first left.
		expect(settle(queries, 5, [])).toEqual(['task'])
		expect(settle(queries, 5, [])).toEqual([])
		// Another task's is its own.
		expect(settle(queries, 6, ['event'])).toEqual(['event'])
	})

	it('don\'t wait for another task\'s', async () => {
		const queries = new QueryClient()
		const first = held()
		const one = inItsTurn(queries, 5, () => first.until)
		await expect(inItsTurn(queries, 6, () => Promise.resolve('saved'))).resolves.toBe('saved')
		first.letGo()
		await one
	})
})
