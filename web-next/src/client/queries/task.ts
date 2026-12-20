import {computed, type MaybeRefOrGetter, toValue, watch} from 'vue'
import {type QueryClient, useQuery, useQueryClient} from '@tanstack/vue-query'
import {criaTaskCalendarEvent, criaTaskScheduleRead, patchCriaTaskScheduleRead, patchTasksRead, taskAssigneesCreate, taskAssigneesDelete, taskLabelsCreate, taskLabelsDelete, tasksDelete, tasksDuplicate, tasksRead, tasksRestore} from '@/client/generated/sdk.gen'
import type {Task as ApiTask, JsonPatchOp, Schedule} from '@/client/generated/types.gen'
import {ApiProblem} from '@/client/problem'
import {type KnownLabel, makeLabel} from '@/client/queries/labels'
import type {Person} from '@/client/queries/people'
import {eventKey, oneKey, TASKS} from '@/client/queries/keys'
import {askAgain, began, ended, goesBy, taskEverywhere, settling, ofList, type One, outOfEveryPage, scheduleEverywhere} from '@/client/queries/tasks'
import {inItsTurn} from '@/client/queries/turns'
import {isTask, type Task} from '@/tasks/task'

// One task by itself, for its panel: read with its schedule, and changed
// a field at a time.

/** One task, with its schedule and what the person may do with it. */
export function useTask(id: MaybeRefOrGetter<number | undefined>) {
	const queries = useQueryClient()
	// Whether the task's rule still gives a next date may not be worked out yet: asked again behind the answer.
	settling(queries)
	// Tried again as often as anything else this client asks for, 3 times where that isn't said.
	const tries = queries.getDefaultOptions().queries?.retry
	const most = tries === false ? 0 : typeof tries === 'number' ? tries : 3
	return useQuery({
		queryKey: computed(() => oneKey(toValue(id))),
		queryFn: async ({queryKey: [, task]}): Promise<One> => {
			if (task === undefined) {
				throw new Error('no task to ask for')
			}
			const [read, schedule] = await Promise.all([
				tasksRead({path: {task}}),
				criaTaskScheduleRead({path: {task}}),
			])
			const may = read.data.max_permission ?? 0
			if (!isTask(read.data)) {
				throw new Error('the answer is no task')
			}
			return {task: read.data, schedule: schedule.data, may}
		},
		enabled: computed(() => toValue(id) !== undefined),
		// But a task that isn't there, or isn't this person's to see, won't be on a second try.
		retry: (failed, error) => failed < most && !(error instanceof ApiProblem && error.status < 500),
	})
}

/** How often a task's event is asked for again while it is about to be written, and for how long. */
const EVENT_EVERY = 5000
const EVENT_FOR = 60_000

/**
 * The state of a task's event in Google Calendar. While the event is
 * about to be written, it is asked for again until it is: for a minute
 * from when the task last changed (`changed` is anything that is another
 * value then), not for as long as the panel is open. (To everyone but the
 * task's maker, an event that can't be written reads as about to be.)
 */
export function useTaskEvent(id: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean>, changed: MaybeRefOrGetter<unknown>) {
	/** When the event was first seen about to be written, since the task last changed. */
	let since: number | undefined
	watch([() => toValue(id), () => toValue(changed)], () => {
		since = undefined
	})
	return useQuery({
		queryKey: computed(() => eventKey(toValue(id))),
		queryFn: async ({queryKey: [, task]}) => (await criaTaskCalendarEvent({path: {task: task!}})).data,
		enabled: computed(() => toValue(id) !== undefined && toValue(wanted)),
		refetchInterval: query => {
			if (query.state.data?.state !== 'pending') {
				since = undefined
				return false
			}
			since ??= Date.now()
			return Date.now() - since < EVENT_FOR ? EVENT_EVERY : false
		},
		retry: false,
	})
}

/**
 * Makes a change to a task in its turn (turns.ts): two fields changed in
 * a row each arrive, and the second isn't written from a task that
 * hasn't the first yet. `show` puts the change on screen ahead of the
 * server's answer; `send` takes it there. The task is asked for again
 * after the last of its changes, which also puts back what the server
 * refused.
 *
 * `touched` is the key of the lists of tasks that are asked for again
 * after it: the ones the change can put the task into or out of, or
 * order it differently in; null for none. What a list shows of the task
 * itself is changed where it is held (`show`), and needs no asking,
 * unless the server refuses the change.
 *
 * The task by itself is asked for again after the last of its changes:
 * the panel has it from nowhere else, and the answer brings what the
 * server works out from a change (when a reminder is, the event's state)
 * and what others changed meanwhile. `again: false` leaves that out for a
 * change whose answer says all there is to know, unless it was refused:
 * asking again is what puts a refused change back. The task's event in
 * the calendar is asked for only after a change that `event` says shows
 * there. What a change leaves to ask is asked by the last of the task's
 * changes, whichever that is (askAgain).
 *
 * `inLists: false` is for a change no list shows anything of: a list
 * that is loading is then left to load. `gone` is for the change that
 * puts the task in the trash: unless it is refused, nothing of the task
 * is asked for again, by this change or for an earlier one. `dated` is
 * for a change to when the task is due or how it repeats: an answer
 * about its rule that is on its way is then about the task as it was
 * (see began). A title or notes that are saved leave that answer good.
 */
async function inTurn<Answer>(queries: QueryClient, id: number, touched: readonly unknown[] | null, show: () => void, send: () => Promise<Answer>, {again = true, event = false, inLists = true, gone = false, dated = false}: {again?: boolean, event?: boolean, inLists?: boolean, gone?: boolean, dated?: boolean} = {}): Promise<Answer> {
	began(queries, dated ? id : undefined)
	// An answer that is on its way was asked before this change: it mustn't
	// undo what is shown. A list that was being loaded is given up, and so
	// every list is asked for again after the change, whatever it touched.
	const loading = inLists && queries.isFetching({queryKey: TASKS}) > 0
	// The same for the task by itself: a reading of it that is given up here
	// is made again after the change, also when the change asks for none.
	const reading = queries.isFetching({queryKey: oneKey(id), exact: true}) > 0
	// Giving up puts back what was held before the asking, a moment later:
	// the change is shown after that, not under it.
	const shown = Promise.all([
		queries.cancelQueries({queryKey: oneKey(id), exact: true}),
		loading ? queries.cancelQueries({queryKey: TASKS}) : undefined,
	]).then(show)
	let refused = false
	try {
		// Its turn is taken now, in the order the changes were made.
		return await inItsTurn(queries, id, async () => {
			await shown
			return send()
		})
	} catch (error) {
		refused = true
		throw error
	} finally {
		askAgain(queries, id, [...(again || refused || reading ? ['task' as const] : []), ...(event ? ['event' as const] : [])], gone && !refused)
		// A change that was refused shows in every list that has the task: all
		// of them are asked for again, which puts it back.
		ended(queries, loading || refused ? TASKS : touched)
	}
}

/**
 * Whether a change shows in the task's event in the calendar, so that the
 * event is asked for again: its title, when it is, and the list it is in
 * (an event is kept only while its owner can read the task). Notes are in
 * the event too, but they are saved at every pause in the writing, and
 * the panel shows of the event only that it is there.
 */
function inEvent(fields: Fields, timing?: Timing): boolean {
	return timing !== undefined || (['title', 'due_date', 'end_date', 'project_id'] as const).some(field => field in fields)
}

/**
 * Whether a change is to the notes and nothing else. Notes are saved at
 * every pause in the writing, and the answer to that is all of the
 * change: the task isn't asked for again each time. No list shows
 * anything of them either.
 */
function notesAlone(fields: Fields, timing?: Timing): boolean {
	return timing === undefined && Object.keys(fields).every(field => field === 'description')
}

/** The list a task is in, as far as is held of it. */
function listOf(queries: QueryClient, id: number): number | undefined {
	return queries.getQueryData<One>(oneKey(id))?.task.project_id
}

/** The fields of a task that its panel changes with a patch. A date that is taken away is sent as null. */
export type Fields = Partial<Pick<ApiTask, 'title' | 'description' | 'priority' | 'project_id' | 'reminders' | 'repeat_after' | 'repeat_mode'>>
	& {due_date?: string | null, start_date?: string | null, end_date?: string | null}

/**
 * The lists of tasks to ask for again after fields were set. Its list and
 * its dates say which screens a task is on; its title and priority, where
 * it comes in its list when that is sorted by them. The usual screens
 * list a task by nothing else. A saved filter, a label's tasks and a
 * narrowed list can (tasks.ts, goesBy): while one shows that goes by
 * what was set, everything is asked for again. Not after the notes
 * alone: they are saved at every pause in typing, and the tasks would
 * be asked for at each.
 */
function touchedBy(queries: QueryClient, id: number, fields: Fields, timing: Timing | undefined): readonly unknown[] | null {
	const set = Object.keys(fields)
	if (timing || set.some(field => field === 'project_id' || field.endsWith('_date')) || (!notesAlone(fields, timing) && goesBy(queries, set))) {
		return TASKS
	}
	return set.includes('title') || set.includes('priority') ? ofList(listOf(queries, id)) : null
}

/** What of a task's schedule its panel changes: whether the due date has a time, its time zone, and how it repeats. */
export type Timing = Pick<Schedule, 'has_time' | 'timezone' | 'rrule' | 'repeat_from'>

const NO_DATE = '0001-01-01T00:00:00Z'

function ops(fields: object): JsonPatchOp[] {
	// "add" sets a field whether or not the task has it now.
	return Object.entries(fields).map(([field, value]) => ({op: 'add', path: `/${field}`, value}))
}

/** The fields as a task has them: the server's "no date" for one taken away. */
function held(fields: Fields): Partial<ApiTask> {
	return Object.fromEntries(Object.entries(fields).map(([field, value]) => [field, value ?? (field.endsWith('_date') ? NO_DATE : value)]))
}

/**
 * Changes to a task from its panel. Each sends only what it changes: a
 * change someone else made to another field meanwhile stays. Each shows
 * at once; one that the server refuses throws, and what was shown is put
 * back when the task is asked for again.
 */
export function useChangeTask() {
	const queries = useQueryClient()

	/**
	 * Sets fields of the task, and of its schedule with them. The two are
	 * requests of their own: when the second is refused the first stays,
	 * and the task shows as the server then has it.
	 */
	function set(id: number, fields: Fields, timing?: Timing): Promise<void> {
		// Whether a rule gives a next date goes by the rule, by when the task
		// is due and by the time zone that is in. After a change to any of
		// them it is the server's to say again.
		const dated = Boolean(timing) || 'due_date' in fields
		return inTurn(queries, id, touchedBy(queries, id, fields, timing), () => {
			taskEverywhere(queries, id, task => ({...task, ...held(fields)}))
			if (dated) {
				// What the server said before is no longer shown.
				scheduleEverywhere(queries, id, schedule => ({...schedule, ...timing, rule_stalled: undefined}))
			}
		}, async () => {
			if (timing) {
				await patchCriaTaskScheduleRead({path: {task: id}, body: ops(timing)})
			}
			if (Object.keys(fields).length === 0) {
				return
			}
			const answer = (await patchTasksRead({path: {task: id}, body: ops(fields)})).data
			// What was sent, as the server now has it, and what it works out from
			// that: when a reminder that counts from a date is. The rest of the
			// answer isn't the task as a list has it (see afterCheck).
			const now: Partial<ApiTask> = {}
			for (const field of [...Object.keys(fields), 'reminders', 'updated'] as (keyof ApiTask)[]) {
				if (field in answer) {
					Object.assign(now, {[field]: answer[field]})
				}
			}
			taskEverywhere(queries, id, task => ({...task, ...now}))
		}, {event: inEvent(fields, timing), again: !notesAlone(fields, timing), inLists: !notesAlone(fields, timing), dated})
	}

	/** Puts a label on the task, or takes it off. A label's page, a narrowed list and a saved filter go by a task's labels: asked for again while one shows. */
	function label(id: number, which: KnownLabel, on: boolean): Promise<void> {
		return inTurn(queries, id, goesBy(queries, ['labels']) ? TASKS : null, () => {
			taskEverywhere(queries, id, task => ({
				...task,
				labels: [...(task.labels ?? []).filter(each => each.id !== which.id), ...(on ? [which] : [])],
			}))
		}, async () => {
			if (on) {
				await taskLabelsCreate({path: {task: id}, body: {label_id: which.id}})
			} else {
				await taskLabelsDelete({path: {task: id, label: which.id}})
			}
		})
	}

	/** Makes a label and puts it on the task. */
	async function newLabel(id: number, title: string): Promise<void> {
		const made = await makeLabel(queries, title)
		await label(id, made, true)
	}

	/** Gives the task to someone, or takes it from them. A narrowed list and a saved filter go by who has a task: asked for again while one shows. */
	function person(id: number, who: Person, on: boolean): Promise<void> {
		return inTurn(queries, id, goesBy(queries, ['assignees']) ? TASKS : null, () => {
			taskEverywhere(queries, id, task => ({
				...task,
				assignees: [...(task.assignees ?? []).filter(each => each.id !== who.id), ...(on ? [who] : [])],
			}))
		}, async () => {
			if (on) {
				await taskAssigneesCreate({path: {task: id}, body: {user_id: who.id}})
			} else {
				await taskAssigneesDelete({path: {task: id, user: who.id}})
			}
		})
	}

	/**
	 * Makes a copy of the task, in the same list. In its turn among the
	 * task's changes: a title or notes still on their way are in the copy.
	 */
	async function duplicate(id: number): Promise<Task | undefined> {
		began(queries)
		try {
			const copy = (await inItsTurn(queries, id, () => tasksDuplicate({path: {task: id}}))).data.duplicated_task
			return copy && isTask(copy) ? copy : undefined
		} finally {
			// Nothing of this task changed, but an earlier change may have left
			// it to be asked for again by whichever ends last.
			askAgain(queries, id, [])
			ended(queries)
		}
	}

	/**
	 * Moves the task to the trash, from where it can come back. The task by
	 * itself isn't asked for again: the answer would be that it is in the
	 * trash.
	 */
	function remove(id: number): Promise<void> {
		return inTurn(queries, id, TASKS, () => outOfEveryPage(queries, id), async () => {
			await tasksDelete({path: {task: id}})
		}, {gone: true})
	}

	/** Takes the task back out of the trash. */
	function restore(id: number): Promise<void> {
		return inTurn(queries, id, TASKS, () => undefined, async () => {
			await tasksRestore({path: {task: id}})
		})
	}

	return {set, label, newLabel, person, duplicate, remove, restore}
}
