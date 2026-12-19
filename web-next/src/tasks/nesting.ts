import {useFolded} from '@/tasks/folded'
import {type Nested, nested} from '@/tasks/nest'
import type {Row} from '@/tasks/rows'

/**
 * Subtasks under their parents, the way every list shows them: `nest`
 * puts rows that are shown together in that order, and `bind` is what a
 * row of them is given (TaskRow).
 */
export function useNesting() {
	const {folded, set} = useFolded()
	const nest = (rows: readonly Row[]): Nested[] => nested(rows, folded.value)
	const bind = (item: Nested) => ({
		row: item.row,
		depth: item.depth,
		parent: item.parent,
		under: item.children,
		folded: item.folded,
		onFold: (to: boolean) => set(item.row.task.id, to),
	})
	return {nest, bind}
}
