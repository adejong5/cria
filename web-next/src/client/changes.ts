import type {QueryClient} from '@tanstack/vue-query'

// The changes that are on their way to the server, counted for each kind
// of thing (tasks, lists). What was changed is asked for again when the
// last of them has its answer. Asked for sooner, it would come back
// without the others, and those would jump back and forth.
//
// Counted here and not asked of the query client (`isMutating`): two
// answers that arrive together each still see the other as on its way
// there, and then neither would ask.

type Key = readonly unknown[]

interface Underway {
	count: number
	/** What the changes that have their answer touched, together; null while that is nothing. */
	touched: Key | null
}

const underway = new WeakMap<QueryClient, Map<string, Underway>>()

function held(queries: QueryClient, all: Key): Underway {
	return underway.get(queries)?.get(JSON.stringify(all)) ?? {count: 0, touched: null}
}

function hold(queries: QueryClient, all: Key, now: Underway): void {
	const kinds = underway.get(queries) ?? new Map<string, Underway>()
	kinds.set(JSON.stringify(all), now)
	underway.set(queries, kinds)
}

export interface Changes {
	/** A change sets out. Called first thing, before anything is waited for. */
	began: (queries: QueryClient) => void
	/**
	 * A change has its answer: the last one asks again for what the changes
	 * touched. `touched` is the key of what this one could have changed,
	 * everything of the kind when it isn't said, and null when it is
	 * nothing that is listed: it is counted, so that nothing is asked for
	 * while it is on its way, and adds nothing to what is asked for. The
	 * promise is the asking again: a caller whose change shows already
	 * need not wait for it.
	 */
	ended: (queries: QueryClient, touched?: Key | null) => Promise<void> | undefined
	/**
	 * Asks again for everything of the kind, unless a change is on its way:
	 * the last of those asks. For what changes the answer without being
	 * shown ahead of it.
	 */
	again: (queries: QueryClient) => Promise<void> | undefined
}

/** The changes to one kind of thing: `all` is the key of everything held of it. */
export function changesTo(all: Key): Changes {
	return {
		began(queries) {
			const now = held(queries, all)
			hold(queries, all, {...now, count: now.count + 1})
		},
		ended(queries, touched = all) {
			const now = held(queries, all)
			// Changes to different parts: together they touched more than either key says.
			const both = touched === null || now.touched === null
				? touched ?? now.touched
				: JSON.stringify(now.touched) === JSON.stringify(touched) ? touched : all
			const left = Math.max(0, now.count - 1)
			hold(queries, all, {count: left, touched: left === 0 ? null : both})
			return left === 0 && both !== null ? queries.invalidateQueries({queryKey: both}) : undefined
		},
		again(queries) {
			return held(queries, all).count === 0 ? queries.invalidateQueries({queryKey: all}) : undefined
		},
	}
}
