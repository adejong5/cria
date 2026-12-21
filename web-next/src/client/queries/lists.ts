import {type QueryClient, useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {criaGroupsCreate, criaGroupsList, criaGroupsMake, projectsCreate, projectsDelete, projectsList, projectsRestore, projectsUpdate} from '@/client/generated/sdk.gen'
import type {Project, ProjectWritable} from '@/client/generated/types.gen'
import {changesTo} from '@/client/changes'
import {everyPage} from '@/client/pages'
import {buildTree, findNode, inside, isList, type List, type Listed, type Place} from '@/lists/tree'

/** The lists this person can see. The server calls them projects. */
const LISTS = ['lists'] as const
const ARCHIVED = ['lists', 'archived'] as const

const changes = changesTo(LISTS)

/**
 * Asks for the lists again, unless a change that shows ahead of its answer
 * (a save) is still on its way to the server: asked for then, they would
 * come back without it, and that list would jump back and forth. The last
 * such change to have its answer asks.
 */
export function again(queries: QueryClient): Promise<void> | undefined {
	return changes.again(queries)
}

/** What a person may do with a list, as the server counts it. */
export const CAN_WRITE = 1
export const CAN_ADMIN = 2

/** Whether tasks can be added to a list: it is in use and no group, and the person may write to it. */
export function takesTasks(list: Pick<List, 'is_archived' | 'max_permission' | 'is_group'>): boolean {
	return list.is_group !== true && mayWrite(list)
}

function mayWrite(list: Pick<List, 'is_archived' | 'max_permission'>): boolean {
	return list.is_archived !== true && (list.max_permission ?? 0) >= CAN_WRITE
}

/**
 * Whether the person may change the tasks of a list (check one off, take
 * a subtask out), for every screen that shows tasks of several lists.
 * The server refuses it in a list that is read only or archived. A list
 * that isn't known (not loaded yet) is left to the server to refuse.
 */
export function mayChangeTasks(list: Pick<List, 'is_archived' | 'max_permission'> | undefined): boolean {
	return list === undefined || mayWrite(list)
}

/** How many projects the server is asked about at a time. */
const ASKED_TOGETHER = 250

/** Which of these projects are groups. */
async function groupsAmong(ids: number[]): Promise<Set<number>> {
	const asked: Promise<number[]>[] = []
	for (let from = 0; from < ids.length; from += ASKED_TOGETHER) {
		// The ids go as one value with commas between them, as for a task's schedules (issue #75).
		asked.push(criaGroupsList({
			query: {project_ids: ids.slice(from, from + ASKED_TOGETHER)},
			querySerializer: {array: {explode: false, style: 'form'}},
		}).then(answer => (answer.data ?? []).map(group => group.project_id ?? 0)))
	}
	return new Set((await Promise.all(asked)).flat())
}

async function load(archived: boolean): Promise<Listed[]> {
	const projects: Project[] = await everyPage(async page => (await projectsList({
		query: {page, expand: 'permissions', ...(archived ? {is_archived: true} : {})},
	})).data)
	const groups = await groupsAmong(projects.filter(isList).map(project => project.id))
	return projects.map(project => groups.has(project.id ?? 0) ? {...project, is_group: true} : project)
}

/**
 * Everything the server lists as a project, in one answer: the lists and
 * groups in use, and with ids below 1 what isn't a list (the saved
 * filters, queries/filters.ts). Held once; each reader takes its part.
 */
const everything = {queryKey: LISTS, queryFn: () => load(false)} as const

const listsOnly = (all: Listed[]): List[] => all.filter(isList)

/** Every list and group in use. */
export function useLists() {
	return useQuery({...everything, select: listsOnly})
}

/**
 * Adds what the server has just made to what is held, ahead of asking
 * for it all again: its screen can be opened at once.
 */
export function nowListed(queries: QueryClient, made: Listed): void {
	queries.setQueryData<Listed[]>(LISTS, held => held && [...held.filter(each => each.id !== made.id), made])
}

/** All of it, for what reads the part that isn't lists. */
export function useEverything() {
	return useQuery(everything)
}

/** The archived ones, asked for only where they are shown. */
export function useArchivedLists(wanted: () => boolean) {
	return useQuery({
		queryKey: ARCHIVED,
		// The server sends the ones in use along with them.
		queryFn: async () => listsOnly(await load(true)).filter(list => list.is_archived === true),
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
		onSettled: () => again(queries),
	})
}

export interface NewGroup {
	title: string
	hex_color: string
}

/** Makes a group: it holds lists, and is shown at once, as one. */
export function useCreateGroup() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async (group: NewGroup): Promise<Listed> => ({
			...(await criaGroupsCreate({body: {title: group.title, ...(group.hex_color ? {hex_color: group.hex_color} : {})}})).data,
			is_group: true,
		}),
		onSuccess: made => nowListed(queries, made),
		onSettled: () => again(queries),
	})
}

/**
 * Makes a group of a list that has lists inside it, from before groups
 * were told apart. The server refuses one that has tasks.
 */
export function useMakeGroup() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async (id: number) => {
			await criaGroupsMake({path: {project: id}})
		},
		onSettled: () => again(queries),
	})
}

/**
 * A list to save. `regroups` says that the save puts it into another group
 * (or out of one): only then is its group sent (see writable).
 */
export interface Save {
	list: List
	regroups?: boolean
}

/**
 * Saves a changed list. The change shows at once and is taken back if the
 * server refuses it: a list that is dragged shouldn't jump back and forth.
 */
export function useSaveList() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async ({list, regroups}: Save) => (await projectsUpdate({path: {id: list.id}, body: writable(list, regroups === true)})).data,
		onMutate: async ({list}: Save) => {
			changes.began(queries)
			await queries.cancelQueries({queryKey: LISTS})
			// What is held is everything the server lists: the saved filters among it stay as they are.
			const before = queries.getQueryData<Listed[]>(LISTS)
			// What this change touches, as it was: only that is put back if
			// the server refuses, so that another change made meanwhile stays.
			let touched: Listed[] = []
			if (before) {
				// An archived group takes the lists inside it along, on the server too.
				const node = list.is_archived === true ? findNode(buildTree(before), list.id) : undefined
				const gone = new Set(node ? [list.id, ...inside(node).map(each => each.id)] : [])
				const isGone = (each: Listed) => each.id !== undefined && gone.has(each.id)
				touched = before.filter(each => each.id === list.id || isGone(each))
				queries.setQueryData<Listed[]>(LISTS, before
					.map(each => each.id === list.id ? list : each)
					.filter(each => !isGone(each)))
			}
			return {touched}
		},
		onError: (_error, _list, context) => {
			const now = queries.getQueryData<Listed[]>(LISTS)
			if (now && context?.touched.length) {
				const back = new Map(context.touched.map(each => [each.id, each]))
				queries.setQueryData<Listed[]>(LISTS, [
					...now.filter(each => !back.has(each.id)),
					...back.values(),
				])
			}
		},
		// The lists are asked for again after the last of several changes:
		// asked for while another is still on its way, they would come back
		// without it, and that list would jump back and forth.
		onSettled: () => changes.ended(queries),
	})
}

/** A list with a new place: in another group, or elsewhere among its neighbours. */
export function placed(list: List, place: Place): Save {
	return {
		list: {
			...list,
			// In another order only: the group is left as it is, seen or not.
			parent_project_id: place.stays ? list.parent_project_id : place.parent ?? 0,
			position: place.position,
		},
		regroups: !place.stays,
	}
}

/** Moves a list and what is inside it to the trash, from where it can come back. */
export function useDeleteList() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async (id: number) => {
			await projectsDelete({path: {id}})
		},
		onSettled: () => again(queries),
	})
}

export function useRestoreList() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async (id: number) => {
			await projectsRestore({path: {id}})
		},
		onSettled: () => again(queries),
	})
}
