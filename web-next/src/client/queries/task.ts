import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type QueryClient, useQuery, useQueryClient} from '@tanstack/vue-query'
import {criaTaskCalendarEvent, criaTaskScheduleRead, labelsCreate, patchCriaTaskScheduleRead, patchTasksRead, taskAssigneesCreate, taskAssigneesDelete, taskLabelsCreate, taskLabelsDelete, tasksDelete, tasksDuplicate, tasksRead, tasksRestore} from '@/client/generated/sdk.gen'
import type {Task as ApiTask, JsonPatchOp, Schedule} from '@/client/generated/types.gen'
import {ApiProblem} from '@/client/problem'
import {isKnownLabel, type KnownLabel, LABELS} from '@/client/queries/labels'
import type {Person} from '@/client/queries/people'
import {began, ended, inEveryPage, type One, oneKey, outOfEveryPage, scheduleEverywhere, TASKS} from '@/client/queries/tasks'
import {isTask, type Task} from '@/tasks/task'

// One task by itself, for its panel: read with its schedule, and changed
// a field at a time.

/** One task, with its schedule and what the person may do with it. */
export function useTask(id: MaybeRefOrGetter<number | undefined>) {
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
		// A task that isn't there, or isn't this person's to see, won't be on a second try.
		retry: (tries, error) => tries < 2 && !(error instanceof ApiProblem && error.status < 500),
	})
}

/** How often a task's event is asked for again while it is about to be written, and how many times. */
const EVENT_EVERY = 5000
const EVENT_TRIES = 12

/**
 * The state of a task's event in Google Calendar. While the event is
 * about to be written, it is asked for again until it is: for a minute,
 * not for as long as the panel is open. (To everyone but the task's
 * maker, an event that can't be written reads as about to be.)
 */
export function useTaskEvent(id: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean>) {
	return useQuery({
		queryKey: computed(() => [...oneKey(toValue(id)), 'event'] as const),
		queryFn: async ({queryKey: [, task]}) => (await criaTaskCalendarEvent({path: {task: task!}})).data,
		enabled: computed(() => toValue(id) !== undefined && toValue(wanted)),
		refetchInterval: query => query.state.data?.state === 'pending' && query.state.dataUpdateCount <= EVENT_TRIES ? EVENT_EVERY : false,
		retry: false,
	})
}

// The changes to one task go to the server one after the other, in the
// order they were made: two fields changed in a row each arrive, and the
// second isn't written from a task that hasn't the first yet. The task is
// asked for again after the last of them, which also puts back what the
// server refused.

interface Turns {
	last: Promise<unknown>
	waiting: number
}

const turns = new WeakMap<QueryClient, Map<number, Turns>>()

function turnsOf(queries: QueryClient, id: number): Turns {
	const all = turns.get(queries) ?? new Map<number, Turns>()
	turns.set(queries, all)
	const mine = all.get(id) ?? {last: Promise.resolve(), waiting: 0}
	all.set(id, mine)
	return mine
}

/**
 * Makes a change to a task in its turn. `show` puts it on screen ahead of
 * the server's answer; `send` takes it there.
 */
async function inTurn<Answer>(queries: QueryClient, id: number, show: () => void, send: () => Promise<Answer>): Promise<Answer> {
	const mine = turnsOf(queries, id)
	mine.waiting++
	began(queries)
	// An answer that is on its way was asked before this change: it mustn't undo what is shown.
	void queries.cancelQueries({queryKey: oneKey(id), exact: true})
	void queries.cancelQueries({queryKey: TASKS})
	show()
	const answer = mine.last.then(send)
	mine.last = answer.catch(() => undefined)
	try {
		return await answer
	} finally {
		mine.waiting--
		if (mine.waiting === 0) {
			void queries.invalidateQueries({queryKey: oneKey(id)})
		}
		ended(queries)
	}
}

/** The fields of a task that its panel changes with a patch. */
export type Fields = Partial<Pick<ApiTask, 'title' | 'description' | 'priority' | 'project_id' | 'due_date' | 'start_date' | 'end_date' | 'reminders'>>
	// A date that is taken away is sent as null.
	| {due_date?: string | null, start_date?: string | null, end_date?: string | null}

/** What of a task's schedule its panel changes: whether the due date has a time, and its time zone. */
export type Timing = Pick<Schedule, 'has_time' | 'timezone'>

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
		return inTurn(queries, id, () => {
			inEveryPage(queries, id, task => ({...task, ...held(fields)}))
			if (timing) {
				scheduleEverywhere(queries, id, schedule => ({...schedule, ...timing}))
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
			inEveryPage(queries, id, task => ({...task, ...now}))
		})
	}

	/** Puts a label on the task, or takes it off. */
	function label(id: number, which: KnownLabel, on: boolean): Promise<void> {
		return inTurn(queries, id, () => {
			inEveryPage(queries, id, task => ({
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
		const made = (await labelsCreate({body: {title}})).data
		if (!isKnownLabel(made)) {
			throw new Error('the answer is no label')
		}
		// Known at once, not when the labels have been asked for again.
		queries.setQueryData<KnownLabel[]>(LABELS, known => known ? [...known, made] : known)
		void queries.invalidateQueries({queryKey: LABELS})
		await label(id, made, true)
	}

	/** Gives the task to someone, or takes it from them. */
	function person(id: number, who: Person, on: boolean): Promise<void> {
		return inTurn(queries, id, () => {
			inEveryPage(queries, id, task => ({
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

	/** Makes a copy of the task, in the same list. */
	async function duplicate(id: number): Promise<Task | undefined> {
		began(queries)
		try {
			const copy = (await tasksDuplicate({path: {task: id}})).data.duplicated_task
			return copy && isTask(copy) ? copy : undefined
		} finally {
			ended(queries)
		}
	}

	/** Moves the task to the trash, from where it can come back. */
	function remove(id: number): Promise<void> {
		return inTurn(queries, id, () => outOfEveryPage(queries, id), async () => {
			await tasksDelete({path: {task: id}})
		})
	}

	/** Takes the task back out of the trash. */
	function restore(id: number): Promise<void> {
		return inTurn(queries, id, () => undefined, async () => {
			await tasksRestore({path: {task: id}})
		})
	}

	return {set, label, newLabel, person, duplicate, remove, restore}
}
