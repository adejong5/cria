import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {useQuery, useQueryClient} from '@tanstack/vue-query'
import {filtersCreate, filtersDelete, filtersRead, filtersUpdate} from '@/client/generated/sdk.gen'
import type {Project, SavedFilter} from '@/client/generated/types.gen'
import {filterKey, foundKey} from '@/client/queries/keys'
import {again, nowListed, useEverything} from '@/client/queries/lists'
import {byTitle} from '@/lists/byTitle'

/**
 * A saved filter as the sidebar shows it: its own id, its name, and the
 * id the server lists it under. The server sends saved filters among the
 * lists, with ids below -1: filter 3 is "list" -4.
 */
export interface FilterEntry {
	id: number
	title: string
	project: number
	/** Its list view, which has the order the classic app shows it in. None where that view was deleted. */
	view: number | undefined
	/**
	 * Whether its views are known. Not for a moment after it is made: it
	 * is listed at once, and the server is asked for it whole behind that.
	 * Its tasks wait for it, so that they are asked for once, in one order.
	 */
	settled: boolean
}

/**
 * The id a saved filter's tasks are asked for under, as for a list's.
 * It goes both ways: from that id, the filter's own.
 */
export function projectOfFilter(filter: number): number {
	return -filter - 1
}

function asFilter(project: Project): FilterEntry[] {
	return typeof project.id === 'number' && project.id < -1
		? [{
			id: projectOfFilter(project.id),
			title: project.title ?? '',
			project: project.id,
			view: project.views?.find(each => each.view_kind === 'list')?.id,
			settled: project.views !== undefined,
		}]
		: []
}

/**
 * The person's saved filters, by name. They come with the lists, in the
 * same answer: nothing more is asked for.
 */
export function useSavedFilters() {
	const everything = useEverything()
	const filters = computed(() => (everything.data.value ?? []).flatMap(asFilter).sort(byTitle))
	return {filters, isSuccess: everything.isSuccess, isError: everything.isError, error: everything.error}
}

/** What is kept of a saved filter: its name and what it asks. */
export interface FilterText {
	title: string
	/** In the server's filter language. */
	query: string
}

/** One saved filter whole, with what it asks. Asked for only once it is `wanted`. */
export function useSavedFilter(filter: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: computed(() => filterKey(toValue(filter))),
		queryFn: async ({queryKey: [, id]}): Promise<SavedFilter> => (await filtersRead({path: {filter: id!}})).data,
		enabled: computed(() => toValue(filter) !== undefined && toValue(wanted)),
	})
}

/**
 * Making, changing and deleting a saved filter. The server reads what a
 * filter asks before it keeps it, and refuses one it can't read, saying
 * why. The lists are asked for again after: the filters come with them.
 */
export function useFilterChanges() {
	const queries = useQueryClient()

	async function create({title, query}: FilterText): Promise<number | undefined> {
		const made = (await filtersCreate({body: {title, filters: {filter: query}}})).data
		if (made.id !== undefined) {
			// Listed at once, without its views, so that its screen has it. The lists are asked for again
			// behind that (or after a change to a list that is on its way): its views come with them.
			nowListed(queries, {id: projectOfFilter(made.id), title: made.title ?? title})
		}
		void again(queries)
		return made.id
	}

	/** Its name and what it asks are changed; how it is sorted, and whatever else the classic app set, stays. */
	async function save(held: SavedFilter & {id: number}, {title, query}: FilterText): Promise<void> {
		const saved = (await filtersUpdate({
			path: {filter: held.id},
			body: {title, description: held.description, is_favorite: held.is_favorite, filters: {...held.filters, filter: query}},
		})).data
		// As the server has it now: the next change starts from this.
		queries.setQueryData<SavedFilter>(filterKey(held.id), saved)
		// What it finds may be other tasks now.
		void queries.invalidateQueries({queryKey: foundKey(projectOfFilter(held.id))})
		await again(queries)
	}

	async function remove(id: number): Promise<void> {
		await filtersDelete({path: {filter: id}})
		queries.removeQueries({queryKey: filterKey(id), exact: true})
		await again(queries)
		// Its tasks too, once no screen shows them: it is gone from the lists by now, and its screen with it.
		queries.removeQueries({queryKey: foundKey(projectOfFilter(id)), type: 'inactive'})
	}

	return {create, save, remove}
}
