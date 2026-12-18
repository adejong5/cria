import {type QueryClient, useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {projectsCreate, projectsDelete, projectsList, projectsRestore, projectsUpdate} from '@/client/generated/sdk.gen'
import type {ProjectWritable} from '@/client/generated/types.gen'
import {everyPage} from '@/client/pages'
import {buildTree, findNode, inside, isList, type List, type Place} from '@/lists/tree'

/** The lists this person can see. The server calls them projects. */
const LISTS = ['lists'] as const
const ARCHIVED = ['lists', 'archived'] as const
const SAVING = ['lists', 'save'] as const

/**
 * Asks for the lists again, unless a change to one is still on its way to
 * the server: asked for then, they would come back without it, and that
 * list would jump back and forth. The last change to arrive asks.
 * `own` is 1 when the caller is itself such a change.
 */
function again(queries: QueryClient, own: 0 | 1): Promise<void> | undefined {
	return queries.isMutating({mutationKey: SAVING}) === own ? queries.invalidateQueries({queryKey: LISTS}) : undefined
}

/** What a person may do with a list, as the server counts it. */
export const CAN_WRITE = 1
export const CAN_ADMIN = 2

async function load(archived: boolean): Promise<List[]> {
	const all = await everyPage(async page => (await projectsList({
		query: {page, expand: 'permissions', ...(archived ? {is_archived: true} : {})},
	})).data)
	return all.filter(isList)
}

/** Every list and group in use. */
export function useLists() {
	return useQuery({queryKey: LISTS, queryFn: () => load(false)})
}

/** The archived ones, asked for only where they are shown. */
export function useArchivedLists(wanted: () => boolean) {
	return useQuery({
		queryKey: ARCHIVED,
		// The server sends the ones in use along with them.
		queryFn: async () => (await load(true)).filter(list => list.is_archived === true),
		enabled: wanted,
	})
}

/**
 * The fields of a list that can be sent back, and no others. Its group is
 * sent only with a change of group: left out, the server keeps the one it
 * has, so that a new name written from what this tab last saw doesn't undo
 * a move made elsewhere meanwhile. (The position can't be left out: the
 * server writes it with every change.)
 */
function writable(list: List, regroups: boolean): ProjectWritable {
	return {
		title: list.title,
		description: list.description,
		hex_color: list.hex_color,
		identifier: list.identifier,
		is_archived: list.is_archived,
		is_favorite: list.is_favorite,
		// 0 is the server's word for "in no group".
		...(regroups ? {parent_project_id: list.parent_project_id ?? 0} : {}),
		position: list.position,
	}
}

export interface NewList {
	title: string
	hex_color: string
	/** The group it goes into; null for none. */
	parent: number | null
}

export function useCreateList() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async (list: NewList) => (await projectsCreate({
			body: {title: list.title, hex_color: list.hex_color, parent_project_id: list.parent ?? 0},
		})).data,
		onSettled: () => again(queries, 0),
	})
}

/**
 * Saves a changed list. The change shows at once and is taken back if the
 * server refuses it: a list that is dragged shouldn't jump back and forth.
 */
/** Whether a save puts its list into another group than the one it was last seen in. */
const regrouping = new WeakMap<List, boolean>()

export function useSaveList() {
	const queries = useQueryClient()
	return useMutation({
		mutationKey: SAVING,
		mutationFn: async (list: List) => (await projectsUpdate({path: {id: list.id}, body: writable(list, regrouping.get(list) ?? false)})).data,
		onMutate: async (list: List) => {
			// Before anything is waited for: what is sent goes by this.
			const was = queries.getQueryData<List[]>(LISTS)?.find(each => each.id === list.id)
			regrouping.set(list, was !== undefined && (was.parent_project_id ?? 0) !== (list.parent_project_id ?? 0))
			await queries.cancelQueries({queryKey: LISTS})
			const before = queries.getQueryData<List[]>(LISTS)
			// What this change touches, as it was: only that is put back if
			// the server refuses, so that another change made meanwhile stays.
			let touched: List[] = []
			if (before) {
				// An archived group takes the lists inside it along, on the server too.
				const node = list.is_archived === true ? findNode(buildTree(before), list.id) : undefined
				const gone = new Set(node ? [list.id, ...inside(node).map(each => each.id)] : [])
				touched = before.filter(each => each.id === list.id || gone.has(each.id))
				queries.setQueryData<List[]>(LISTS, before
					.map(each => each.id === list.id ? list : each)
					.filter(each => !gone.has(each.id)))
			}
			return {touched}
		},
		onError: (_error, _list, context) => {
			const now = queries.getQueryData<List[]>(LISTS)
			if (now && context?.touched.length) {
				const back = new Map(context.touched.map(each => [each.id, each]))
				queries.setQueryData<List[]>(LISTS, [
					...now.filter(each => !back.has(each.id)),
					...back.values(),
				])
			}
		},
		// The lists are asked for again after the last of several changes:
		// asked for while another is still on its way, they would come back
		// without it, and that list would jump back and forth.
		onSettled: () => again(queries, 1),
	})
}

/** A list with a new place: in another group, or elsewhere among its neighbours. */
export function placed(list: List, place: Place): List {
	return {
		...list,
		// In another order only: the group is left as it is, seen or not.
		parent_project_id: place.stays ? list.parent_project_id : place.parent ?? 0,
		position: place.position,
	}
}

/** Moves a list and what is inside it to the trash, from where it can come back. */
export function useDeleteList() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async (id: number) => {
			await projectsDelete({path: {id}})
		},
		onSettled: () => again(queries, 0),
	})
}

export function useRestoreList() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async (id: number) => {
			await projectsRestore({path: {id}})
		},
		onSettled: () => again(queries, 0),
	})
}
