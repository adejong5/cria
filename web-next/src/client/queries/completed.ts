import {type Query, useQueryClient} from '@tanstack/vue-query'
import {criaProjectCompletedCount, criaProjectCompletedDelete} from '@/client/generated/sdk.gen'
import {isOne} from '@/client/queries/keys'
import {began, ended, type One} from '@/client/queries/tasks'

// A list's completed tasks, to delete them all at once: an import brings
// years of them.

/** How many completed tasks a list itself has: what deleting them all deletes. */
export async function countCompleted(list: number): Promise<number> {
	return (await criaProjectCompletedCount({path: {project: list}})).data?.count ?? 0
}

/** What came of deleting a list's completed tasks: how many went, and how many are still there. */
export interface Deleted {
	deleted: number
	left: number
}

/**
 * Deletes a list's completed tasks, as many at once as the server takes,
 * until none is left. `sofar` hears how many are gone after each round.
 * A round that deletes nothing ends it too, with tasks left: those it
 * picked were opened again or moved meanwhile, and nothing is asked for
 * ever. When a round fails, the error has what the server said, and what
 * was deleted before it stays deleted.
 */
async function deleteAll(list: number, sofar: (deleted: number) => void): Promise<Deleted> {
	let deleted = 0
	for (;;) {
		const round = (await criaProjectCompletedDelete({path: {project: list}})).data
		const left = round?.left ?? 0
		deleted += round?.deleted ?? 0
		sofar(deleted)
		if (!left || !round?.deleted) {
			return {deleted, left}
		}
	}
}

/** Whether a query holds, by itself, a completed task of the list: the tasks that deleting them takes, and no other. */
function doneOf(list: number): (query: Query) => boolean {
	return query => {
		if (!isOne(query)) {
			return false
		}
		const task = (query.state.data as One | undefined)?.task
		return task?.project_id === list && task.done === true
	}
}

/** Deleting a list's completed tasks. Whatever came of it, the tasks that are held are asked for again. */
export function useDeleteCompleted() {
	const queries = useQueryClient()
	return async (list: number, sofar: (deleted: number) => void): Promise<Deleted> => {
		// As every change to tasks: what is read again waits for the changes that are still on their way.
		began(queries)
		try {
			return await deleteAll(list, sofar)
		} finally {
			ended(queries)
			// A completed task of the list that is held by itself may be gone.
			void queries.invalidateQueries({predicate: doneOf(list)})
		}
	}
}
