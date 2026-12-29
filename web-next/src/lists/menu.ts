import {CAN_ADMIN, CAN_WRITE, takesTasks} from '@/client/queries/lists'
import type {List} from '@/lists/tree'

/** What a list's menu has wherever it is shown. */
export type ListAction = 'edit' | 'departments' | 'share' | 'completed' | 'archive' | 'delete'

export interface MenuEntry<Id extends string> {
	id: Id
	label: string
	danger?: boolean
}

/**
 * A list's menu, for what this person may do with it. Where the other
 * lists are in sight the menu has more: afterEdit comes after "Edit…" for
 * who may write, and moves before the sharing.
 */
export function menuEntries<More extends string = never>(
	list: List,
	more: {afterEdit?: MenuEntry<More>[], moves?: MenuEntry<More>[]} = {},
): MenuEntry<ListAction | More>[] {
	const may = list.max_permission ?? 0
	const items: MenuEntry<ListAction | More>[] = []
	if (may >= CAN_WRITE) {
		items.push({id: 'edit', label: 'Edit…'}, ...(more.afterEdit ?? []))
		if (takesTasks(list)) {
			items.push({id: 'departments', label: 'Departments…'})
		}
	}
	items.push(...(more.moves ?? []))
	// Whoever sees a list may see who else does; sharing it takes the say over it.
	if (may >= CAN_ADMIN) {
		items.push({id: 'share', label: 'Share…'})
	} else if (list.is_shared) {
		items.push({id: 'share', label: 'Shared with…'})
	}
	// Whoever may delete one of its tasks may delete the completed ones.
	if (may >= CAN_WRITE && takesTasks(list)) {
		items.push({id: 'completed', label: 'Delete completed tasks…', danger: true})
	}
	if (may >= CAN_ADMIN) {
		items.push({id: 'archive', label: 'Archive'}, {id: 'delete', label: 'Delete…', danger: true})
	}
	return items
}
