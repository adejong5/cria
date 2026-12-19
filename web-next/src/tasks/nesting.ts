import {useFolded} from '@/tasks/folded'
import {type Nested, nested, type Tree} from '@/tasks/nest'
import type {Row} from '@/tasks/rows'

/** A row in its place among subtasks and parents, with what its TaskRow is given of that place (`bind`). */
export interface Placed {
	row: Row
	bind: {
		depth: number
		parent: Nested['parent']
		under: number
		folded: boolean
	}
}

/**
 * Subtasks under their parents, the way every list shows them: `nest`
 * puts rows that are shown together in that order (by their `tree`,
 * where the list has built it already). It is for a computed value: the
 * tree is built once for the rows, not each time they are drawn. `fold`
 * is what a row's `fold` is answered with: one function for all rows, so
 * that folding one doesn't draw the others again.
 */
export function useNesting() {
	const {folded, set} = useFolded()
	const nest = (rows: readonly Row[], tree?: Tree): Placed[] => nested(rows, folded.value, tree).map(item => ({
		row: item.row,
		bind: {
			depth: item.depth,
			parent: item.parent,
			under: item.children,
			folded: item.folded,
		},
	}))
	return {nest, fold: set}
}
