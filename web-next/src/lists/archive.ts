import {sayProblem} from '@/client/problem'
import {useSaveList} from '@/client/queries/lists'
import {useToasts} from '@/components/ui/toasts'
import type {List} from '@/lists/tree'

/**
 * Archives a list, and offers to undo it. Says so when the server won't
 * have it. The answer is whether the list is archived now.
 */
export function useArchiveList() {
	const save = useSaveList()
	const {show} = useToasts()

	async function saved(list: List, failed: string): Promise<boolean> {
		try {
			await save.mutateAsync({list})
			return true
		} catch (error) {
			show(sayProblem(error, failed), {problem: true})
			return false
		}
	}

	return async function archive(list: List): Promise<boolean> {
		if (!await saved({...list, is_archived: true}, `“${list.title ?? ''}” couldn't be archived.`)) {
			return false
		}
		show(`“${list.title ?? ''}” is archived.`, {
			action: {
				label: 'Undo',
				run: () => void saved({...list, is_archived: false}, 'The list couldn\'t be brought back.'),
			},
		})
		return true
	}
}
