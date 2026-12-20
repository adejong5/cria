import {describe, expect, it} from 'vitest'
import {QueryClient} from '@tanstack/vue-query'
import {eventKey, isOne, oneKey, TASKS} from '@/client/queries/keys'

describe('the keys tasks are held under', () => {
	it('tell a task by itself from its event and from the pages of tasks', async () => {
		const queries = new QueryClient()
		queries.setQueryData(oneKey(4), {})
		queries.setQueryData(eventKey(4), {})
		queries.setQueryData([...TASKS, 'list', 2], {})
		await queries.invalidateQueries({predicate: isOne})
		const stale = queries.getQueryCache().getAll().filter(query => query.state.isInvalidated).map(query => query.queryKey)
		expect(stale).toEqual([oneKey(4)])
	})
})
