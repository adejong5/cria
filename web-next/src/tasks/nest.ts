import type {Row} from '@/tasks/rows'
import type {Task} from '@/tasks/task'

// Subtasks in a list: a task that is under another shows indented below
// it, wherever both are among the rows shown together. A task whose
// parent isn't among them (it is in another list, or finished, or not
// loaded yet) shows at the top, and names its parent.

/** A task's parents and subtasks, as far as the server sent them with it. */
export function parentsOf(task: Task): Task[] {
	return (task.related_tasks?.parenttask ?? []).filter((each): each is Task => each.id !== undefined)
}

export function subtasksOf(task: Task): Task[] {
	return (task.related_tasks?.subtask ?? []).filter((each): each is Task => each.id !== undefined)
}

/** The parent a task names where none of its parents is shown above it: an open one before a finished one. */
export function namedParent(task: Task): Task | null {
	const parents = parentsOf(task)
	return parents.find(each => !each.done) ?? parents[0] ?? null
}

/** Which row each row is under, among the rows given, and what is under each. */
export interface Tree {
	/** The id of the row a row is under; null for one at the top. */
	parentOf: Map<number, number | null>
	/** The rows under a row (by its id), or at the top (null), in the order given. */
	childrenOf: Map<number | null, Row[]>
}

/**
 * Sorts rows into a tree. A task with several parents goes under the
 * first that is among the rows. The server refuses a task that would be
 * its own ancestor; should some arrive all the same, the first of them
 * is put at the top, with the others under it.
 */
export function treeOf(rows: readonly Row[]): Tree {
	const here = new Set(rows.map(row => row.task.id))
	const parentOf = new Map<number, number | null>()
	for (const row of rows) {
		parentOf.set(row.task.id, parentsOf(row.task).find(parent => parent.id !== row.task.id && here.has(parent.id))?.id ?? null)
	}
	// A row that comes round to itself by its parents is cut loose, which
	// opens the ring. One that is merely under such a ring stays under it.
	for (const row of rows) {
		const seen = new Set<number>()
		for (let at = parentOf.get(row.task.id) ?? null; at !== null && !seen.has(at); at = parentOf.get(at) ?? null) {
			if (at === row.task.id) {
				parentOf.set(row.task.id, null)
				break
			}
			seen.add(at)
		}
	}
	const childrenOf = new Map<number | null, Row[]>([[null, []]])
	for (const row of rows) {
		const under = parentOf.get(row.task.id) ?? null
		const children = childrenOf.get(under)
		if (children) {
			children.push(row)
		} else {
			childrenOf.set(under, [row])
		}
	}
	return {parentOf, childrenOf}
}

/** Whether `under` is a task below `task` in a tree, at any depth. */
export function isBelow(tree: Tree, under: number, task: number): boolean {
	for (let at = tree.parentOf.get(under) ?? null; at !== null; at = tree.parentOf.get(at) ?? null) {
		if (at === task) {
			return true
		}
	}
	return false
}

/** A row as its list shows it: how deep, and what it has under it. */
export interface Nested {
	row: Row
	/** 0 at the top. */
	depth: number
	/** A parent that isn't shown above the row here: the row names it. */
	parent: Task | null
	/** How many rows are under it here, shown or folded away. */
	children: number
	/** Whether what is under it is folded away. */
	folded: boolean
}

/**
 * Rows in the order they are shown: each followed by what is under it,
 * unless that is folded away. Among the same parent, rows keep the order
 * they were given in: that of the list, however it is sorted. `tree` is
 * the rows' tree where that is built already.
 */
export function nested(rows: readonly Row[], folded: ReadonlySet<number> = new Set(), tree: Tree = treeOf(rows)): Nested[] {
	const shown: Nested[] = []
	const show = (row: Row, depth: number): void => {
		const children = tree.childrenOf.get(row.task.id) ?? []
		// At the top with a parent: that one isn't here. As the task holds it,
		// so that a row is given the same one each time and isn't drawn again.
		const parent = depth === 0 ? namedParent(row.task) : null
		const isFolded = children.length > 0 && folded.has(row.task.id)
		shown.push({
			row,
			depth,
			parent,
			children: children.length,
			folded: isFolded,
		})
		if (!isFolded) {
			children.forEach(child => show(child, depth + 1))
		}
	}
	tree.childrenOf.get(null)!.forEach(row => show(row, 0))
	return shown
}
