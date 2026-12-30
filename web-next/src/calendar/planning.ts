import {type Stretch} from '@/calendar/plan'
import {sayProblem} from '@/client/problem'
import {type Fields, type Timing, useChangeTask} from '@/client/queries/task'
import {useToasts} from '@/components/ui/toasts'
import type {Row} from '@/tasks/rows'
import {instantOf} from '@/tasks/task'

/**
 * Giving a task a time in the week, or another one: it is due at the
 * start, until the end, which is what the server makes its event in
 * Google Calendar from. Said in a toast that can take it back.
 */
export function usePlanning() {
	const changes = useChangeTask()
	const toasts = useToasts()

	/** `said` is what the toast says. A time is meant in `zone`, unless the task has one already: then its own time zone stays. Fails when the server refuses. */
	return async function give(row: Row, {start, end}: Stretch, zone: string, said: string): Promise<void> {
		const {task, schedule} = row
		const timed = schedule?.has_time === true
		// As it was, for taking it back.
		const before: Fields = {due_date: instantOf(task.due_date)?.toISOString() ?? null, end_date: instantOf(task.end_date)?.toISOString() ?? null}
		const timing: Timing | undefined = timed ? undefined : {has_time: false, timezone: schedule?.timezone ?? ''}
		await changes.set(task.id, {due_date: start.toISOString(), end_date: end.toISOString()}, timed ? undefined : {has_time: true, timezone: zone})
		toasts.show(said, {action: {label: 'Undo', run: () => {
			changes.set(task.id, before, timing).catch((error: unknown) => {
				toasts.show(sayProblem(error, 'That couldn\'t be undone.'), {problem: true})
			})
		}}})
	}
}

/** Starts dragging a task to a time in the week. */
export function startDrag(event: DragEvent, task: number): void {
	if (!event.dataTransfer) {
		return
	}
	// Some browsers drag nothing that has no data. Not as text: a field it is let go over would take it.
	event.dataTransfer.setData('application/x-cria-task', String(task))
	event.dataTransfer.effectAllowed = 'move'
}
