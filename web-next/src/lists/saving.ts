import {useRouter} from 'vue-router'
import {sayProblem} from '@/client/problem'
import {type Save, useSaveList} from '@/client/queries/lists'
import {useToasts} from '@/components/ui/toasts'
import {useScreen} from '@/layouts/screen'
import type {List} from '@/lists/tree'

/**
 * Saves a list and says so when that fails. Each call waits for its own
 * answer: of two saves one after the other, each hears whether it worked.
 */
export function useSavedList() {
	const save = useSaveList()
	const {show} = useToasts()
	return async function saved(change: Save, failed: string): Promise<boolean> {
		try {
			await save.mutateAsync(change)
			return true
		} catch (error) {
			show(sayProblem(error, failed), {problem: true})
			return false
		}
	}
}

/**
 * Archives a list, and offers to undo it. Says so when the server won't
 * have it. The answer is whether the list is archived now.
 */
export function useArchiveList() {
	const saved = useSavedList()
	const {show} = useToasts()
	return async function archive(list: List): Promise<boolean> {
		if (!await saved({list: {...list, is_archived: true}}, `“${list.title ?? ''}” couldn't be archived.`)) {
			return false
		}
		show(`“${list.title ?? ''}” is archived.`, {
			action: {
				label: 'Undo',
				run: () => void saved({list: {...list, is_archived: false}}, 'The list couldn\'t be brought back.'),
			},
		})
		return true
	}
}

/**
 * Leaves for all the lists when the list that is looked at is one of
 * those that are gone: a list that is gone can't stay open. Whoever looks
 * at something else by now is left where they are.
 */
export function useLeaveLists() {
	const router = useRouter()
	// The page that is looked at, also behind a task's panel.
	const screen = useScreen()
	return function leave(gone: readonly number[]): void {
		if (screen.value.name === 'list' && gone.includes(Number(screen.value.params.id))) {
			void router.replace({name: 'lists'})
		}
	}
}
