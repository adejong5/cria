import {type QueryClient, useQueryClient} from '@tanstack/vue-query'
import {criaProjectCompletedCount, criaProjectCompletedDelete} from '@/client/generated/sdk.gen'
import {isOne, TASKS} from '@/client/queries/keys'

// A list's completed tasks, to delete them all at once: an import brings
// years of them.

/** How many completed tasks a list itself has: what deleting them all deletes. */
export async function countCompleted(list: number): Promise<number> {
	return (await criaProjectCompletedCount({path: {project: list}})).data?.count ?? 0
}

/**
 * Deletes a list's completed tasks, as many at once as the server takes,
 * until none is left. `sofar` hears how many are gone after each round.
 * Resolves with how many were deleted; when a round fails, the error has
 * what the server said, and what was deleted before it stays deleted.
 */
async function deleteAll(list: number, sofar: (deleted: number) => void): Promise<number> {
	let deleted = 0
	for (;;) {
		const round = (await criaProjectCompletedDelete({path: {project: list}})).data
		deleted += round?.deleted ?? 0
		sofar(deleted)
		// A round that deletes nothing ends it too: nothing is asked for ever.
		if (!round?.left || !round.deleted) {
			return deleted
		}
	}
}

function tasksAgain(queries: QueryClient): void {
	void queries.invalidateQueries({queryKey: TASKS})
	void queries.invalidateQueries({predicate: isOne})
}

/** Deleting a list's completed tasks. Whatever came of it, the tasks that are held are asked for again. */
export function useDeleteCompleted() {
	const queries = useQueryClient()
	return async (list: number, sofar: (deleted: number) => void): Promise<number> => {
		try {
			return await deleteAll(list, sofar)
		} finally {
			tasksAgain(queries)
		}
	}
}
