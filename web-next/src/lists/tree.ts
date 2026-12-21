import type {Project} from '@/client/generated/types.gen'

/**
 * Lists and groups. Every task lives in a list; a group is a collection of
 * lists and holds no tasks. The server knows both as projects with a parent
 * and a position among their neighbours, and marks the ones that are
 * groups; this turns that flat list into the tree the sidebar shows, and
 * works out where a list that is moved ends up.
 *
 * A list goes into a group or stands on its own. Lists made before groups
 * were told apart may still have lists inside them: those are shown where
 * they are and can be moved out, and nothing new is put into a list.
 */

/**
 * What the server lists as a project, with what Cria knows about it on top:
 * whether it is a group.
 */
export type Listed = Project & {
	/** A group: it holds lists, and no tasks of its own. */
	is_group?: boolean
}

/** A list or a group as the server sends it, with the id it always has there. */
export type List = Listed & {id: number}

export interface ListNode {
	list: List
	children: ListNode[]
}

/** A row of the tree as it is shown: folded groups hide what is inside them. */
export interface ListRow {
	node: ListNode
	/** How deep inside groups: 0 at the top. */
	depth: number
	folded: boolean
}

/** Where a list goes: into which group (null: none), and where among the lists there. */
export interface Place {
	/** The group it is shown in (null: the top). */
	parent: number | null
	position: number
	/**
	 * It stays in the group it is in. That matters at the top, where a
	 * shared list stands whose group this person can't see: put in another
	 * order there, it must not be taken out of its owner's group.
	 */
	stays: boolean
}

/** The room left between two neighbours when a list goes to an end. */
const STEP = 2 ** 16

/**
 * A saved list of the person's own. The server sends other things in the
 * same shape, with ids below 1 (saved filters, favourites): not lists.
 */
export function isList(project: Listed): project is List {
	return typeof project.id === 'number' && project.id > 0
}

/** Whether a row is a group: a collection of lists. */
export function isGroup(node: ListNode): boolean {
	return node.list.is_group === true
}

function byPosition(a: ListNode, b: ListNode): number {
	return (a.list.position ?? 0) - (b.list.position ?? 0) || a.list.id - b.list.id
}

/**
 * Builds the tree. A list whose group this person can't see (it wasn't
 * shared with them) stands at the top. Neighbours are in the order of their
 * positions.
 */
export function buildTree(projects: readonly Listed[]): ListNode[] {
	const nodes = new Map<number, ListNode>()
	for (const project of projects) {
		if (isList(project)) {
			nodes.set(project.id, {list: project, children: []})
		}
	}
	const top: ListNode[] = []
	for (const node of nodes.values()) {
		const parent = nodes.get(node.list.parent_project_id ?? 0)
		// Inside itself, by whatever way round: not a tree. At the top, then.
		if (parent && parent !== node && !isInside(parent, node.list.id, nodes)) {
			parent.children.push(node)
		} else {
			top.push(node)
		}
	}
	for (const node of nodes.values()) {
		node.children.sort(byPosition)
	}
	return top.sort(byPosition)
}

/** Whether `node` is `id` or lies inside it, going by the parents the server names. */
function isInside(node: ListNode, id: number, nodes: Map<number, ListNode>): boolean {
	const seen = new Set<number>()
	for (let at: ListNode | undefined = node; at && !seen.has(at.list.id); at = nodes.get(at.list.parent_project_id ?? 0)) {
		if (at.list.id === id) {
			return true
		}
		seen.add(at.list.id)
	}
	return false
}

/**
 * The tree without the Inbox, which has its own place at the top of the
 * navigation. It stays when it is used as a group, or is inside one: then
 * it is a list like the others too.
 */
export function withoutInbox(tree: readonly ListNode[], inbox: number | undefined): readonly ListNode[] {
	return tree.filter(node => node.list.id !== inbox || node.children.length > 0)
}

/** The rows to show, top to bottom. */
export function rowsOf(tree: readonly ListNode[], folded: ReadonlySet<number>, depth = 0): ListRow[] {
	return tree.flatMap(node => {
		const isFolded = (node.children.length > 0 || isGroup(node)) && folded.has(node.list.id)
		return [{node, depth, folded: isFolded}, ...(isFolded ? [] : rowsOf(node.children, folded, depth + 1))]
	})
}

export function findNode(tree: readonly ListNode[], id: number): ListNode | undefined {
	for (const node of tree) {
		const found = node.list.id === id ? node : findNode(node.children, id)
		if (found) {
			return found
		}
	}
	return undefined
}

/** Every list inside a group, however deep. */
export function inside(node: ListNode): List[] {
	return node.children.flatMap(child => [child.list, ...inside(child)])
}

/** The lists next to `id`, itself among them, and the group they are in (null: the top). */
function neighbours(tree: readonly ListNode[], id: number, parent: ListNode | null = null): {among: readonly ListNode[], parent: ListNode | null} | undefined {
	if (tree.some(node => node.list.id === id)) {
		return {among: tree, parent}
	}
	for (const node of tree) {
		const found = neighbours(node.children, id, node)
		if (found) {
			return found
		}
	}
	return undefined
}

/** Where a list is: its group (null: the top), its neighbours with itself among them, and its place there. */
export interface Where {
	parent: ListNode | null
	among: readonly ListNode[]
	index: number
}

/** Where every list of the tree is, found in one pass over it. */
export function whereAll(tree: readonly ListNode[], parent: ListNode | null = null, all = new Map<number, Where>()): Map<number, Where> {
	tree.forEach((node, index) => {
		all.set(node.list.id, {parent, among: tree, index})
		whereAll(node.children, node, all)
	})
	return all
}

/**
 * The steps a list can take from where it is, each with the group it then
 * lands in (null: the top). The same steps as placeAfterStep takes, without
 * working out the positions: for menus, which are built for every list.
 */
export function stepsFrom(where: Where, all: ReadonlyMap<number, Where>): {step: Step, into: ListNode | null}[] {
	const steps: {step: Step, into: ListNode | null}[] = []
	if (where.index > 0) {
		steps.push({step: 'up', into: where.parent})
	}
	if (where.index < where.among.length - 1) {
		steps.push({step: 'down', into: where.parent})
	}
	// Into the group above it, when it is a list: a group stays where groups are.
	const above = where.among[where.index - 1]
	if (above && isGroup(above) && !isGroup(where.among[where.index]!)) {
		steps.push({step: 'into', into: above})
	}
	if (where.parent) {
		steps.push({step: 'out', into: all.get(where.parent.list.id)?.parent ?? null})
	}
	return steps
}

/** A position between two neighbours; either may be missing at an end. */
export function positionBetween(before: number | undefined, after: number | undefined): number {
	if (before === undefined && after === undefined) {
		return STEP
	}
	if (before === undefined) {
		return after! / 2
	}
	if (after === undefined) {
		return before + STEP
	}
	return before + (after - before) / 2
}

/**
 * Where list `id` ends up when it is put into group `parent` (null: the
 * top) as its `index`-th list, counting the lists that are there without
 * `id` itself. Null when that can't be: only a group takes lists, and a
 * group goes into nothing. What is inside a list from before groups were
 * told apart can still be put in another order there.
 */
export function placeAt(tree: readonly ListNode[], id: number, parent: number | null, index: number): Place | null {
	const moved = findNode(tree, id)
	if (!moved) {
		return null
	}
	let among: readonly ListNode[] = tree
	if (parent !== null) {
		const group = findNode(tree, parent)
		if (!group || parent === id || findNode(moved.children, parent)) {
			return null
		}
		among = group.children
		const comes = !among.includes(moved)
		if (comes && (!isGroup(group) || isGroup(moved))) {
			return null
		}
	}
	const others = among.filter(node => node.list.id !== id)
	const at = Math.max(0, Math.min(index, others.length))
	return {
		parent,
		position: positionBetween(others[at - 1]?.list.position, others[at]?.list.position),
		stays: others.length < among.length,
	}
}

/** Where a list is now: its group, and its place among the others there. */
function whereIs(tree: readonly ListNode[], id: number): {parent: ListNode | null, others: readonly ListNode[], index: number} | undefined {
	const found = neighbours(tree, id)
	if (!found) {
		return undefined
	}
	return {
		parent: found.parent,
		others: found.among.filter(node => node.list.id !== id),
		index: found.among.findIndex(node => node.list.id === id),
	}
}

/** The four moves the keyboard has. */
export type Step = 'up' | 'down' | 'into' | 'out'

/**
 * Where a step takes a list. Up and down stay among the neighbours; `into`
 * goes to the end of the group above it; `out`
 * leaves the group, to just below it. Null when there is nowhere to go.
 */
export function placeAfterStep(tree: readonly ListNode[], id: number, step: Step): Place | null {
	const here = whereIs(tree, id)
	if (!here) {
		return null
	}
	const parent = here.parent?.list.id ?? null
	switch (step) {
		case 'up':
			return here.index > 0 ? placeAt(tree, id, parent, here.index - 1) : null
		case 'down':
			return here.index < here.others.length ? placeAt(tree, id, parent, here.index + 1) : null
		case 'into': {
			const above = here.others[here.index - 1]
			return above ? placeAt(tree, id, above.list.id, above.children.length) : null
		}
		case 'out': {
			if (!here.parent) {
				return null
			}
			const outer = whereIs(tree, here.parent.list.id)
			return outer ? placeAt(tree, id, outer.parent?.list.id ?? null, outer.index + 1) : null
		}
	}
}

/** Which part of a row something is dropped on: its upper edge, the row itself, its lower edge. */
export type Zone = 'before' | 'into' | 'after'

/** Where a list ends up when it is dropped on a zone of another list's row. */
export function placeByDrop(tree: readonly ListNode[], id: number, target: number, zone: Zone): Place | null {
	if (id === target) {
		return null
	}
	if (zone === 'into') {
		const group = findNode(tree, target)
		return group ? placeAt(tree, id, target, group.children.filter(node => node.list.id !== id).length) : null
	}
	const found = neighbours(tree, target)
	if (!found) {
		return null
	}
	// Counted without the moved list, as placeAt wants it.
	const at = found.among.filter(node => node.list.id !== id).findIndex(node => node.list.id === target)
	return placeAt(tree, id, found.parent?.list.id ?? null, zone === 'before' ? at : at + 1)
}
