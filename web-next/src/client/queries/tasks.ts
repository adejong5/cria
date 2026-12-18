import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type InfiniteData, keepPreviousData, type QueryClient, useInfiniteQuery, useMutation, useQueryClient} from '@tanstack/vue-query'
import {criaTaskSchedulesList, criaTaskScheduleUpdate, patchTasksRead, projectTasksList, projectViewTasksList, tasksCreate, tasksList, tasksPositionUpdate} from '@/client/generated/sdk.gen'
import type {Task as ApiTask, JsonPatchOp, PaginatedTask, Schedule} from '@/client/generated/types.gen'
import {addDays, type Day, startOfDay} from '@/tasks/days'
import {moved} from '@/tasks/rows'
import {type Sort, sortParams} from '@/tasks/sorts'
import {isTask, type Task} from '@/tasks/task'

// Tasks, as the screens list them: a page at a time, each with the
// schedules of its tasks (whether a due date has a time, and the repeat).

const TASKS = ['tasks'] as const

// The changes to tasks that are on their way to the server: checks, moves
// and new tasks alike. The tasks are asked for again when the last of them
// has its answer. Asked for sooner, they would come back without the
// others, and those tasks would jump back and forth.
//
// Counted here and not asked of the query client (`isMutating`): two
// answers that arrive together each still see the other as on its way
// there, and then neither would ask.
const underway = new WeakMap<QueryClient, {count: number, touched: readonly unknown[] | null}>()

/** A change sets out. Called first thing, before anything is waited for. */
function began(queries: QueryClient): void {
	const now = underway.get(queries) ?? {count: 0, touched: null}
	underway.set(queries, {...now, count: now.count + 1})
}

/**
 * A change has its answer: the last one asks again for what the changes
 * touched. `touched` is the key of the tasks this one could have changed:
 * one list's for a move, every list's for a check (a task is in its list
 * and in Today). Not waited for by the change: what it did shows already.
 */
function ended(queries: QueryClient, touched: readonly unknown[] = TASKS): void {
	const now = underway.get(queries) ?? {count: 1, touched: null}
	// Changes to different lists: together they touched more than either key says.
	const all = now.touched === null || JSON.stringify(now.touched) === JSON.stringify(touched) ? touched : TASKS
	const left = Math.max(0, now.count - 1)
	underway.set(queries, {count: left, touched: left === 0 ? null : all})
	if (left === 0) {
		void queries.invalidateQueries({queryKey: all})
	}
}

/** The key of everything that is held of one list's tasks. */
function ofList(list: number | undefined): readonly unknown[] {
	return [...TASKS, 'list', list]
}

/** One page of tasks. */
export interface TaskPage {
	tasks: Task[]
	schedules: Schedule[]
	page: number
	pages: number
}

async function pageOf(got: PaginatedTask): Promise<TaskPage> {
	const tasks = (got.items ?? []).filter(isTask)
	// The server reads the ids as one value with commas between them ("1,2,3"),
	// not as the value given once for each, which is how the client writes a list
	// (issue #75: the API's description should say so, and this goes away).
	const schedules = tasks.length
		? (await criaTaskSchedulesList({
			query: {task_ids: tasks.map(task => task.id)},
			querySerializer: {array: {explode: false, style: 'form'}},
		})).data ?? []
		: []
	return {tasks, schedules, page: got.page ?? 1, pages: got.total_pages ?? 1}
}

function nextPage(last: TaskPage): number | undefined {
	return last.page < last.pages && last.tasks.length ? last.page + 1 : undefined
}

const OPEN = 'done = false'
const expand = ['comment_count'] as ['comment_count']

/**
 * A list's open tasks, in an order. The manual order is the list view's
 * own, so it is asked of that view; a list that has none (it can be
 * deleted in the classic app) falls back to the newest first, which is
 * where the manual order puts a new task too.
 */
export function useListTasks(list: MaybeRefOrGetter<number | undefined>, sort: MaybeRefOrGetter<Sort>, view: MaybeRefOrGetter<number | undefined>) {
	return useInfiniteQuery({
		queryKey: computed(() => [...TASKS, 'list', toValue(list), 'open', toValue(sort), toValue(view)] as const),
		// What is asked is read from the key the answer is kept under, here and
		// below: an older key asked again gets its own answer, not the newest's.
		queryFn: async ({pageParam, queryKey: [, , project, , order, inView]}) => {
			if (project === undefined) {
				throw new Error('no list to ask for')
			}
			if (order === 'manual' && inView !== undefined) {
				return pageOf((await projectViewTasksList({path: {project, view: inView}, query: {page: pageParam, filter: OPEN, expand, ...sortParams('manual')}})).data)
			}
			const params = order === 'manual' ? {sort_by: ['id'], order_by: ['desc']} : sortParams(order)
			return pageOf((await projectTasksList({path: {project}, query: {page: pageParam, filter: OPEN, expand, ...params}})).data)
		},
		initialPageParam: 1,
		getNextPageParam: nextPage,
		enabled: computed(() => toValue(list) !== undefined),
	})
}

/** A list's finished tasks, the last finished first. Asked for only where they are shown. */
export function useDoneTasks(list: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean>) {
	return useInfiniteQuery({
		queryKey: computed(() => [...TASKS, 'list', toValue(list), 'done'] as const),
		queryFn: async ({pageParam, queryKey: [, , project]}) => {
			if (project === undefined) {
				throw new Error('no list to ask for')
			}
			return pageOf((await projectTasksList({
				path: {project},
				query: {page: pageParam, filter: 'done = true', expand, sort_by: ['done_at', 'id'], order_by: ['desc', 'desc']},
			})).data)
		},
		initialPageParam: 1,
		getNextPageParam: nextPage,
		enabled: computed(() => toValue(list) !== undefined && toValue(wanted)),
	})
}

/**
 * A task without a time is due on a day in its own time zone, and the
 * server compares instants: its stored instant can be up to this far from
 * the start or end of that day where the person is (zones span 26 hours).
 * So the server is asked for this much more, and the screen keeps what
 * falls on the right day.
 */
const ZONES_SPAN = 26 * 3_600_000

/**
 * Open tasks by when they are due, soonest first, in every list: `before`
 * a day (what is overdue), `on` it (Today), or `after` it (Upcoming).
 * Each is asked for by itself, so that what is due today doesn't wait
 * behind a long list of what is overdue.
 */
export function useDueTasks(which: 'before' | 'on' | 'after', day: MaybeRefOrGetter<Day>, zone: MaybeRefOrGetter<string>) {
	return useInfiniteQuery({
		queryKey: computed(() => [...TASKS, 'due', which, toValue(day), toValue(zone)] as const),
		queryFn: async ({pageParam, queryKey: [, , , ofDay, inZone]}) => {
			const start = startOfDay(ofDay, inZone).getTime()
			const end = startOfDay(addDays(ofDay, 1), inZone).getTime()
			const at = (instant: number) => `'${new Date(instant).toISOString()}'`
			const range = {
				before: `due_date < ${at(start + ZONES_SPAN)}`,
				on: `due_date >= ${at(start - ZONES_SPAN)} && due_date < ${at(end + ZONES_SPAN)}`,
				after: `due_date >= ${at(end - ZONES_SPAN)}`,
			}[which]
			return pageOf((await tasksList({query: {page: pageParam, filter: `${OPEN} && ${range}`, expand, sort_by: ['due_date', 'id'], order_by: ['asc', 'asc']}})).data)
		},
		initialPageParam: 1,
		getNextPageParam: nextPage,
		// The day and the time zone are part of the question: at midnight the
		// rows stay up, read for the new day, until the new answer is there.
		placeholderData: keepPreviousData,
	})
}

type Pages = InfiniteData<TaskPage, number>

/** Changes a task in every page that is held, wherever it is listed. */
function inEveryPage(queries: QueryClient, id: number, change: (task: Task) => Task): void {
	queries.setQueriesData<Pages>({queryKey: TASKS}, held => held && {
		...held,
		pages: held.pages.map(page => page.tasks.some(task => task.id === id)
			? {...page, tasks: page.tasks.map(task => task.id === id ? change(task) : task)}
			: page),
	})
}

/**
 * A task as held, with what the server answered to checking it off: only
 * what a check changes. The rest of that answer isn't the task as a list
 * has it: its position is 0 (the server sends one only through a view),
 * and it has no count of comments.
 */
export function afterCheck(held: Task, answer: ApiTask): Task {
	return {...held, ...checkFields(answer)}
}

/** Of a task, what a check changes: the only part that one copy of a task hands to another. */
function checkFields(from: ApiTask): Partial<ApiTask> {
	const changed: Partial<ApiTask> = {}
	for (const field of ['done', 'done_at', 'due_date', 'start_date', 'end_date', 'reminders', 'updated'] as const) {
		if (field in from) {
			Object.assign(changed, {[field]: from[field]})
		}
	}
	return changed
}

/** What checking a task off, or taking that back, asks for. */
export interface Check {
	task: Task
	done: boolean
	/**
	 * Taking back the check of a repeating task: the server moved it on to
	 * its next date and left it open, so its dates and reminders are put back.
	 */
	backTo?: Task
}

/**
 * Checks a task off, or takes that back. It shows at once and is put back
 * if the server refuses. The answer is the task as it now is: a repeating
 * one comes back open, on its next date.
 */
export function useCheck() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async ({task, done, backTo}: Check): Promise<Task> => {
			const body: JsonPatchOp[] = [{op: 'replace', path: '/done', value: done}]
			if (backTo) {
				// "add" sets a field whether or not the task has it now.
				for (const field of ['due_date', 'start_date', 'end_date', 'reminders'] as const) {
					body.push({op: 'add', path: `/${field}`, value: backTo[field] ?? null})
				}
			}
			return afterCheck(task, (await patchTasksRead({path: {task: task.id}, body})).data)
		},
		onMutate: async ({task, done, backTo}: Check) => {
			began(queries)
			await queries.cancelQueries({queryKey: TASKS})
			// Only what a check changes goes from one copy of the task to the others:
			// the copy at hand may be Today's, which has no place in a manual order.
			inEveryPage(queries, task.id, held => ({...held, ...(backTo ? checkFields(backTo) : {}), done}))
		},
		onSuccess: answer => inEveryPage(queries, answer.id, held => afterCheck(held, answer)),
		// Refused: back to the task as it was when it was checked.
		onError: (_error, {task}) => inEveryPage(queries, task.id, held => afterCheck(held, task)),
		onSettled: () => ended(queries),
	})
}

/** What a new task is given: a list and a title, and for Today the day it is due. */
export interface Added {
	list: number
	title: string
	due?: {day: Day, zone: string}
}

/**
 * Makes a task. One that is due on a day has no time: its schedule says
 * which time zone the day is meant in, so that it stays that day wherever
 * it is read. Quick add does the rest of what a task can have.
 *
 * The schedule is a second request. When it fails the task is there all
 * the same, and reads as due that day for as long as the person's time
 * zone stays what it is: the answer says so (`pinned` is false), and the
 * task is not made again.
 */
export function useAddTask() {
	const queries = useQueryClient()
	return useMutation({
		onMutate: () => began(queries),
		mutationFn: async ({list, title, due}: Added) => {
			const made = (await tasksCreate({
				path: {project: list},
				body: {title, ...(due ? {due_date: startOfDay(due.day, due.zone).toISOString()} : {})},
			})).data
			let pinned = true
			if (due && made.id !== undefined) {
				try {
					await criaTaskScheduleUpdate({path: {task: made.id}, body: {has_time: false, timezone: due.zone, rrule: '', repeat_from: 'due'}})
				} catch {
					pinned = false
				}
			}
			return {task: made, pinned}
		},
		// A task with a date is on Today or Upcoming too.
		onSettled: (_made, _error, {list, due}) => ended(queries, due ? TASKS : ofList(list)),
	})
}

/**
 * Moves a task in its list's manual order. It shows at once; the tasks
 * are asked for again after the last of several changes, which also puts
 * a refused move back.
 */
export function useMoveTask(list: MaybeRefOrGetter<number | undefined>, view: MaybeRefOrGetter<number | undefined>) {
	const queries = useQueryClient()
	const key = () => [...TASKS, 'list', toValue(list), 'open', 'manual'] as const
	return useMutation({
		mutationFn: async ({task, position}: {task: number, position: number}) =>
			(await tasksPositionUpdate({path: {task}, body: {position, project_view_id: toValue(view)!}})).data,
		onMutate: async ({task, position}) => {
			began(queries)
			await queries.cancelQueries({queryKey: key()})
			queries.setQueriesData<Pages>({queryKey: key()}, held => held && {...held, pages: moved(held.pages, task, position)})
		},
		onSettled: () => ended(queries, ofList(toValue(list))),
	})
}
