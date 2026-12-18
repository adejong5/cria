import type {QueryClient} from '@tanstack/vue-query'

// The changes to one task go to the server one after the other, in the
// order they were made. The server makes a change by reading the task
// and writing it back whole: two that arrive together can each be
// written from a task that hasn't the other yet, and one is lost.
// Whatever changes a task takes its turn here: its panel's fields, and a
// check from any list.

interface Turns {
	last: Promise<unknown>
	waiting: number
}

const turns = new WeakMap<QueryClient, Map<number, Turns>>()

/** Sends a change to a task after every change to it that was made before, whether those worked or not. */
export async function inItsTurn<Answer>(queries: QueryClient, task: number, send: () => Promise<Answer>): Promise<Answer> {
	const all = turns.get(queries) ?? new Map<number, Turns>()
	turns.set(queries, all)
	const mine = all.get(task) ?? {last: Promise.resolve(), waiting: 0}
	all.set(task, mine)
	mine.waiting++
	const answer = mine.last.then(send)
	mine.last = answer.catch(() => undefined)
	try {
		return await answer
	} finally {
		mine.waiting--
		if (mine.waiting === 0) {
			all.delete(task)
		}
	}
}

/** What can be asked for again after a task's changes: the task by itself, its event in the calendar. */
export type Owed = 'task' | 'event'

const owed = new WeakMap<QueryClient, Map<number, Set<Owed>>>()

/**
 * Notes what a change to a task leaves to be asked for again, and says
 * what is to be asked for now: everything that was noted, once none of
 * the task's changes are on their way, and nothing until then. So what
 * one change leaves to ask is asked by whichever ends last, also one that
 * leaves nothing itself.
 */
export function settle(queries: QueryClient, task: number, leaves: readonly Owed[]): Owed[] {
	const all = owed.get(queries) ?? new Map<number, Set<Owed>>()
	owed.set(queries, all)
	const mine = all.get(task) ?? new Set<Owed>()
	leaves.forEach(each => mine.add(each))
	if (turnsLeft(queries, task) > 0) {
		all.set(task, mine)
		return []
	}
	all.delete(task)
	return [...mine]
}

/** How many changes to a task are still on their way. */
export function turnsLeft(queries: QueryClient, task: number): number {
	return turns.get(queries)?.get(task)?.waiting ?? 0
}
