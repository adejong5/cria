import type {Query} from '@tanstack/vue-query'

// The keys that tasks are held under, apart from what asks for them: what
// changes something else that tasks hold a copy of (a label) asks for them
// again by these, without reading the module that reads it.

/** The key of every page of tasks that is held. */
export const TASKS = ['tasks'] as const

/** The key of everything held of one task by itself. */
export function oneKey(id: number | undefined): readonly ['task', number | undefined] {
	return ['task', id]
}

/** The key of a task's event in the calendar, as its panel holds it: under the task's own. */
export function eventKey(id: number | undefined) {
	return [...oneKey(id), 'event'] as const
}

/** Whether a query is a task by itself: not what else is held under its key (its event). */
export function isOne(query: Pick<Query, 'queryKey'>): boolean {
	return query.queryKey[0] === oneKey(undefined)[0] && query.queryKey.length === 2
}
