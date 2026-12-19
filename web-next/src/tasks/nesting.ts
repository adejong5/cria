import {useFolded} from '@/tasks/folded'
import {type Nested, nested} from '@/tasks/nest'
import type {Row} from '@/tasks/rows'

/** A row in its place among subtasks and parents, with what its TaskRow is given (`bind`). */
export interface Placed {
	row: Row
	bind: {
		row: Row
		depth: number
		parent: Nested['parent']
		under: number
		folded: boolean
		onFold: (to: boolean) => void
	}
}

/**
 * Subtasks under their parents, the way every list shows them: `nest`
 * puts rows that are shown together in that order. It is for a computed
 * value: the tree is built once for the rows, not each time they are
 * drawn.
 */
export function useNesting() {
	const {folded, set} = useFolded()
	const nest = (rows: readonly Row[]): Placed[] => nested(rows, folded.value).map(item => ({
		row: item.row,
		bind: {
			row: item.row,
			depth: item.depth,
			parent: item.parent,
			under: item.children,
			folded: item.folded,
			onFold: (to: boolean) => set(item.row.task.id, to),
		},
	}))
	return {nest}
}
