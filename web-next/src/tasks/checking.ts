import {sayProblem} from '@/client/problem'
import {useCheck} from '@/client/queries/tasks'
import {useToasts} from '@/components/ui/toasts'
import {dayLabel} from '@/tasks/days'
import {useNow} from '@/tasks/now'
import type {Row} from '@/tasks/rows'
import {dueOf, type Task} from '@/tasks/task'

/**
 * Checking a task off, the way every list does it: one tap, said in a toast
 * that can take it back. A repeating task isn't finished by it but moves
 * on to its next date, and the toast says which.
 */
export function useChecking() {
	const check = useCheck()
	const toasts = useToasts()
	const {zone, today} = useNow()

	function undo(task: Task, backTo?: Task): void {
		// Its own answer, whatever else is checked off meanwhile: what is passed
		// to `mutate` is only told about the last of several.
		check.mutateAsync({task, done: false, backTo}).catch((error: unknown) => {
			toasts.show(sayProblem(error, 'That couldn\'t be undone.'), {problem: true})
		})
	}

	async function set(row: Row, done: boolean): Promise<void> {
		const before = row.task
		let now: Task
		try {
			now = await check.mutateAsync({task: before, done})
		} catch (error) {
			toasts.show(sayProblem(error, done ? 'The task couldn\'t be checked off.' : 'The task couldn\'t be reopened.'), {problem: true})
			return
		}
		if (!done) {
			return
		}
		if (now.done) {
			toasts.show('Task completed', {action: {label: 'Undo', run: () => undo(now)}})
			return
		}
		// It repeats: the server moved it on and left it open.
		const next = dueOf(now, row.schedule, zone.value)
		toasts.show(next ? `Done. Next: ${dayLabel(next.day, today.value)}` : 'Done. It repeats.', {
			action: {label: 'Undo', run: () => undo(now, before)},
		})
	}

	return {set}
}
