import {computed} from 'vue'
import {useSession} from '@/auth/session'
import {mayChangeTasks, useLists} from '@/client/queries/lists'
import type {Row} from '@/tasks/rows'

/**
 * For screens that show tasks of several lists together: the name of each
 * task's list (the inbox has none: it is where a task is when it is
 * nowhere else), and whether the person may check a task off.
 */
export function useListNames() {
	const {user} = useSession()
	const lists = useLists()
	const byId = computed(() => new Map((lists.data.value ?? []).map(list => [list.id, list])))
	const names = computed(() => new Map((lists.data.value ?? [])
		.filter(list => list.id !== user.value?.settings?.default_project_id)
		.map(list => [list.id, list.title ?? ''])))
	const mayCheck = (row: Row): boolean => mayChangeTasks(byId.value.get(row.task.project_id ?? 0))
	return {names, mayCheck}
}
