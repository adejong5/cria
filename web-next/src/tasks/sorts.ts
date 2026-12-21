import {ref} from 'vue'

/** The orders a list can be shown in. */
export type Sort = 'manual' | 'title' | 'due' | 'priority' | 'department'

export const sorts: readonly {value: Sort, label: string}[] = [
	{value: 'manual', label: 'Manual'},
	{value: 'title', label: 'A to Z'},
	{value: 'due', label: 'Due date'},
	{value: 'priority', label: 'Priority'},
	// Only for a list that has departments: a store (ListTasks).
	{value: 'department', label: 'Department'},
]

export const DEFAULT_SORT: Sort = 'manual'

/**
 * How the server is asked for an order. Each ends on the id, so that two
 * tasks alike in what they are sorted by keep their places from page to
 * page. Manual is the list view's own order (`position`), and asked of the
 * view. By department, the server is asked by title: the departments
 * are put together here (StoreTasks), and within one the items are A to Z.
 */
export function sortParams(sort: Sort): {sort_by: string[], order_by: string[]} {
	switch (sort) {
		case 'title':
		case 'department':
			return {sort_by: ['title', 'id'], order_by: ['asc', 'asc']}
		case 'due':
			return {sort_by: ['due_date', 'id'], order_by: ['asc', 'asc']}
		case 'priority':
			return {sort_by: ['priority', 'due_date', 'id'], order_by: ['desc', 'asc', 'asc']}
		default:
			return {sort_by: ['position', 'id'], order_by: ['asc', 'asc']}
	}
}

// Each list remembers its order, for each person who uses this browser.

export const SORTS_KEY = 'cria.tasks.sorts'

type Stored = Record<string, Sort>

function read(): Stored {
	try {
		const value: unknown = JSON.parse(localStorage.getItem(SORTS_KEY) ?? '{}')
		if (typeof value !== 'object' || value === null || Array.isArray(value)) {
			return {}
		}
		const known = new Set<string>(sorts.map(each => each.value))
		return Object.fromEntries(Object.entries(value).filter(([, sort]) => typeof sort === 'string' && known.has(sort))) as Stored
	} catch {
		// Not ours, cut short, or storage is off: every list has the usual order.
		return {}
	}
}

const stored = ref<Stored>(read())

function keyOf(user: number, list: number): string {
	return `${user}:${list}`
}

/** The order a person has chosen for a list, or the usual one. */
export function sortOf(user: number | undefined, list: number): Sort {
	return (user === undefined ? undefined : stored.value[keyOf(user, list)]) ?? DEFAULT_SORT
}

export function setSort(user: number | undefined, list: number, sort: Sort): void {
	if (user === undefined) {
		return
	}
	const next = {...stored.value}
	if (sort === DEFAULT_SORT) {
		delete next[keyOf(user, list)]
	} else {
		next[keyOf(user, list)] = sort
	}
	stored.value = next
	try {
		localStorage.setItem(SORTS_KEY, JSON.stringify(next))
	} catch {
		// Kept for this visit only.
	}
}

/** For tests: as it is read from storage now. */
export function resetSorts(): void {
	stored.value = read()
}
