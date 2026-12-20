import {useQueryClient} from '@tanstack/vue-query'
import {tasksRelationsCreate, tasksRelationsDelete} from '@/client/generated/sdk.gen'
import {oneKey, TASKS} from '@/client/queries/keys'
import {askAgain, began, ended, scheduleHeld, taskEverywhere, useAddTask} from '@/client/queries/tasks'
import {inItsTurn} from '@/client/queries/turns'
import {isTask, type Task} from '@/tasks/task'

// Tasks under a task. The server keeps that as a relation between the two
// ("parenttask" as the subtask has it, "subtask" as the parent does), and
// sends each task with its parents and its subtasks. A relation is made
// and taken away from the subtask's side: that asks for the right to
// change the subtask, and only to see the parent.

/** A task as another holds it among its parents or subtasks: without relations of its own. */
function brief(task: Task): Task {
	const rest = {...task}
	delete rest.related_tasks
	return rest
}

function without(task: Task, kind: 'parenttask' | 'subtask', other: number): Task {
	const related = {...task.related_tasks, [kind]: (task.related_tasks?.[kind] ?? []).filter(each => each.id !== other)}
	return {...task, related_tasks: related}
}

function withTask(task: Task, kind: 'parenttask' | 'subtask', other: Task): Task {
	const cleared = without(task, kind, other.id)
	return {...cleared, related_tasks: {...cleared.related_tasks, [kind]: [...(cleared.related_tasks?.[kind] ?? []), brief(other)]}}
}

/** Thrown when a task was made but couldn't be put under its parent: it is there, at the top of its list. */
export class NotUnder extends Error {
	constructor(why: unknown) {
		super('The task was added to the list, but couldn\'t be made a subtask.', {cause: why})
	}
}

/**
 * Thrown when a move was done in part: its steps are requests of their
 * own, and one that the server has taken isn't undone when a later one
 * fails. The message says where the task is now; `cause` is why the rest
 * failed.
 */
export class Partly extends Error {
	constructor(now: string, why: unknown) {
		super(now, {cause: why})
	}
}

export function useSubtasks() {
	const queries = useQueryClient()
	const adding = useAddTask()

	/**
	 * Puts a task under another (`to`), out from under those it is under
	 * (`from`), or both. It shows at once. The tasks are asked for again
	 * after it, which also puts back what the server refused: a task can't
	 * go under one that is under it.
	 *
	 * The new parent is given first and the old ones are given up after: a
	 * task that can't go under its new parent stays where it was. Where a
	 * later step fails, the task is left as far as it got, and that is
	 * what is thrown (Partly).
	 */
	async function put(child: Task, to: Task | null, from: readonly Task[]): Promise<void> {
		const leaves = from.filter(each => each.id !== to?.id)
		const joins = to && !from.some(each => each.id === to.id) ? to : null
		if (!leaves.length && !joins) {
			return
		}
		const touched = [child, ...leaves, ...(joins ? [joins] : [])]
		began(queries)
		// An answer that is on its way was asked before this: it mustn't undo what is shown.
		const shown = Promise.all([
			queries.cancelQueries({queryKey: TASKS}),
			...touched.map(each => queries.cancelQueries({queryKey: oneKey(each.id), exact: true})),
		]).then(() => {
			for (const each of leaves) {
				taskEverywhere(queries, child.id, task => without(task, 'parenttask', each.id))
				taskEverywhere(queries, each.id, task => without(task, 'subtask', child.id))
			}
			if (joins) {
				taskEverywhere(queries, child.id, task => withTask(task, 'parenttask', joins))
				taskEverywhere(queries, joins.id, task => withTask(task, 'subtask', child))
			}
		})
		try {
			// In its turn among the subtask's other changes (turns.ts).
			await inItsTurn(queries, child.id, async () => {
				await shown
				if (joins) {
					await tasksRelationsCreate({path: {task: child.id}, body: {other_task_id: joins.id, relation_kind: 'parenttask'}})
				}
				const still = [...leaves]
				try {
					for (const each of leaves) {
						await tasksRelationsDelete({path: {task: child.id, relationKind: 'parenttask', otherTask: each.id}})
						still.shift()
					}
				} catch (error) {
					// Nothing was done yet: it is where it was, and the failure says so by itself.
					if (!joins && still.length === leaves.length) {
						throw error
					}
					const under = still.map(each => each.title).join(', ')
					throw new Partly(joins
						? `${child.title} is now a subtask of ${joins.title}, and still a subtask of ${under} too.`
						: `${child.title} is still a subtask of ${under}.`, error)
				}
			})
		} finally {
			// Each of them by itself too: a panel has its task from nowhere else.
			touched.forEach(each => askAgain(queries, each.id, ['task']))
			ended(queries, TASKS)
		}
	}

	/** Makes a task in its parent's list, and puts it under the parent. */
	async function add(parent: Task, title: string): Promise<Task> {
		if (parent.project_id === undefined) {
			throw new Error('The task\'s list isn\'t known.')
		}
		const {task: made} = await adding.mutateAsync({list: parent.project_id, title})
		if (!isTask(made)) {
			throw new Error('The server made no task.')
		}
		try {
			await put(made, parent, [])
		} catch (error) {
			throw new NotUnder(error)
		}
		return made
	}

	/**
	 * A subtask's schedule, as far as a list or its own panel has loaded
	 * it: a parent is sent its subtasks without theirs.
	 */
	const scheduleOf = (task: number) => scheduleHeld(queries, task)

	return {put, add, scheduleOf}
}
