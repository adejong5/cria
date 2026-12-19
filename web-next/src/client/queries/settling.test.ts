import {describe, expect, it, vi} from 'vitest'
import {QueryClient} from '@tanstack/vue-query'
import type {Schedule} from '@/client/generated/types.gen'

const people = vi.hoisted(() => ({heard: [] as (() => void)[]}))
vi.mock('@/auth/session', () => ({
	onPersonChanged: (listener: () => void) => {
		people.heard.push(listener)
		return () => undefined
	},
}))

import {settleBehind, taskChanged, TRIES} from '@/client/queries/settling'

/** Someone else signs in. */
function nextPerson(): void {
	people.heard.forEach(listener => listener())
}

const rule = (task: number, stalled?: boolean): Schedule => ({task_id: task, rrule: 'FREQ=DAILY', repeat_from: 'due', has_time: false, timezone: 'UTC', ...(stalled === undefined ? {} : {rule_stalled: stalled})})

interface Request {
	tasks: number[]
	answer(schedules: Schedule[]): Promise<void>
	fail(): Promise<void>
}

/** A client whose lists are held under ['held', name], and what it was asked and made to write. */
function client(pause = 0) {
	const queries = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const asked: Request[] = []
	const wrote: Schedule[][] = []
	/** Something to do right after a writing. */
	const onWrite: {then?: () => void} = {}
	// Long enough for what follows an answer, a pause of no length included.
	const turn = async () => {
		await new Promise<void>(done => setTimeout(done))
		await new Promise<void>(done => setTimeout(done))
	}
	settleBehind(queries, {
		schedulesIn: (key, data) => key[0] === 'held' ? data as Schedule[] : [],
		most: 5,
		pause,
		ask: tasks => new Promise<Schedule[]>((answer, fail) => {
			asked.push({
				tasks,
				answer: async schedules => {
					answer(schedules)
					await turn()
				},
				fail: async () => {
					fail(new Error('no answer'))
					await turn()
				},
			})
		}),
		write(tasks, settle) {
			// As the lists do: every schedule that is held goes through it.
			const held = queries.getQueriesData<Schedule[]>({queryKey: ['held']}).flatMap(([, schedules]) => schedules ?? [])
			wrote.push(held.map(settle).filter((schedule, at) => schedule !== held[at]))
			expect(tasks).toEqual([...new Set(wrote.at(-1)!.map(schedule => schedule.task_id))])
			onWrite.then?.()
		},
	})
	const fetched = (name: string, schedules: Schedule[]) => queries.fetchQuery({queryKey: ['held', name], queryFn: () => schedules, staleTime: 0})
	return {queries, asked, wrote, fetched, onWrite}
}

describe('the schedules an answer left unsettled', () => {
	it('are asked for again in one request, and only as often as that is worth', async () => {
		const {queries, asked, wrote, fetched} = client()
		await fetched('a', [rule(1), rule(2, false), {task_id: 3, rrule: '', repeat_from: 'due', has_time: false, timezone: 'UTC'}])
		// Another list with the same task, while the first is asked about: no second request.
		await fetched('b', [rule(1), rule(4)])
		expect(asked.map(each => each.tasks)).toEqual([[1]])

		await asked[0]!.answer([rule(1, true)])
		expect(wrote).toEqual([[rule(1, true), rule(1, true)]])
		// The task that came to wait meanwhile is asked about next, and then until it has had its tries.
		for (let round = 1; round <= TRIES; round++) {
			expect(asked.map(each => each.tasks)).toHaveLength(round + 1)
			expect(asked.at(-1)!.tasks).toEqual([4])
			await asked.at(-1)!.answer([rule(4)])
		}
		expect(asked).toHaveLength(TRIES + 1)
		expect(wrote).toHaveLength(1)

		// The list is read again, as after any change: a task that had its tries isn't asked about each time.
		await fetched('b', [rule(1, true), rule(4)])
		expect(asked).toHaveLength(TRIES + 1)
		// It is once the task itself is changed.
		taskChanged(queries, 4)
		await fetched('b', [rule(1, true), rule(4)])
		expect(asked.at(-1)!.tasks).toEqual([4])
		expect(asked).toHaveLength(TRIES + 2)
	})

	it('are asked for as long as each request settles some: the server does as many as it has the time for', async () => {
		const {asked, wrote, fetched} = client()
		const all = Array.from({length: 5}, (_each, at) => at + 1)
		await fetched('a', all.map(task => rule(task)))
		// One at a time: five requests, more than a task has tries.
		for (let round = 0; round < 5; round++) {
			expect(asked.at(-1)!.tasks).toEqual(all.slice(round))
			await asked.at(-1)!.answer(all.slice(round).map((task, at) => at < 1 ? rule(task, task % 2 === 0) : rule(task)))
		}
		expect(asked).toHaveLength(5)
		expect(wrote.flat().map(schedule => schedule.task_id)).toEqual(all)
	})

	it('are asked for when their list arrives just as a round of asking ends', async () => {
		const {queries, asked, wrote, fetched, onWrite} = client()
		await fetched('a', [rule(1)])
		await fetched('b', [])
		// The next list lands right behind the last answer's writing: the round has ended, and nothing has gone on since.
		const next = queries.getQueryCache().find<Schedule[]>({queryKey: ['held', 'b']})!
		onWrite.then = () => queueMicrotask(() => next.setData([rule(2)]))
		await asked[0]!.answer([rule(1, false)])
		expect(asked.map(each => each.tasks)).toEqual([[1], [2]])
		onWrite.then = undefined
		// The round that started there is the one under way: another list waits for it.
		await fetched('c', [rule(3)])
		expect(asked).toHaveLength(2)
		await asked[1]!.answer([rule(2, true)])
		expect(wrote.at(-1)).toEqual([rule(2, true)])
		expect(asked.map(each => each.tasks)).toEqual([[1], [2], [3]])
	})

	it('are asked for again when the task was changed meanwhile, and its answer dropped', async () => {
		const {queries, asked, wrote, fetched} = client()
		await fetched('a', [rule(1), rule(2)])
		taskChanged(queries, 1)
		await asked[0]!.answer([rule(1, true), rule(2, false)])
		expect(wrote).toEqual([[rule(2, false)]])
		expect(asked.map(each => each.tasks)).toEqual([[1, 2], [1]])
		await asked[1]!.answer([rule(1, false)])
		expect(wrote[1]).toEqual([rule(1, false)])
	})

	it('are given up when the request keeps failing: a failure is a try for the tasks it asked about', async () => {
		const {asked, wrote, fetched} = client()
		await fetched('a', [rule(1)])
		await fetched('b', [rule(1), rule(2)])
		for (let round = 0; round < TRIES + 1; round++) {
			await asked.at(-1)!.fail()
		}
		// The task that came to wait later has a try more to go.
		expect(asked.map(each => each.tasks)).toEqual([[1], [1, 2], [1, 2], [2]])
		expect(wrote).toEqual([])
		// And then nothing is asked each time a list is read again.
		await fetched('b', [rule(1), rule(2)])
		expect(asked).toHaveLength(TRIES + 1)
	})

	it('are asked for again after a failure only once a while has passed', async () => {
		const {asked, fetched} = client(40)
		await fetched('a', [rule(1)])
		await asked[0]!.fail()
		expect(asked).toHaveLength(1)
		await new Promise(done => setTimeout(done, 80))
		expect(asked).toHaveLength(2)
	})

	it('are asked for in requests of as many as the server takes in one', async () => {
		const {asked, wrote, fetched} = client()
		const all = Array.from({length: 12}, (_each, at) => at + 1)
		await fetched('a', all.map(task => rule(task)))
		for (const part of [all.slice(0, 5), all.slice(5, 10), all.slice(10)]) {
			expect(asked.at(-1)!.tasks).toEqual(part)
			await asked.at(-1)!.answer(part.map(task => rule(task, false)))
		}
		expect(asked).toHaveLength(3)
		expect(wrote.flat()).toHaveLength(12)
	})

	it('are nobody\'s once someone else signs in while they are asked for', async () => {
		const {queries, asked, wrote, fetched} = client()
		await fetched('a', [rule(1), rule(2)])
		expect(asked.map(each => each.tasks)).toEqual([[1, 2]])

		// Someone else signs in: what was held is dropped (main.ts), and their list arrives.
		nextPerson()
		queries.clear()
		await fetched('a', [rule(7)])
		// One request at a time, also now.
		expect(asked).toHaveLength(1)

		// The answer for the person before says nothing of one task, and is written nowhere.
		await asked[0]!.answer([rule(1, true)])
		expect(wrote).toEqual([])
		// Their tasks aren't asked about again: only the tasks of whoever is here.
		expect(asked.map(each => each.tasks)).toEqual([[1, 2], [7]])
		await asked[1]!.answer([rule(7, true)])
		expect(wrote).toEqual([[rule(7, true)]])
		expect(asked).toHaveLength(2)
	})

	it('are still asked for when the request of the person before fails', async () => {
		const {queries, asked, wrote, fetched} = client()
		await fetched('a', [rule(1)])
		nextPerson()
		queries.clear()
		await fetched('a', [rule(7)])
		await asked[0]!.fail()
		expect(asked.map(each => each.tasks)).toEqual([[1], [7]])
		await asked[1]!.answer([rule(7, false)])
		expect(wrote).toEqual([[rule(7, false)]])
	})
})
