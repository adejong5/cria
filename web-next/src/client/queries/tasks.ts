import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type InfiniteData, type QueryClient, useInfiniteQuery, useMutation, useQueryClient} from '@tanstack/vue-query'
import {criaTaskSchedulesList, criaTaskScheduleUpdate, patchTasksRead, projectTasksList, projectViewTasksList, tasksCreate, tasksList, tasksPositionUpdate} from '@/client/generated/sdk.gen'
import type {Task as ApiTask, JsonPatchOp, PaginatedTask, Schedule} from '@/client/generated/types.gen'
import {addDays, type Day, startOfDay} from '@/tasks/days'
import {moved} from '@/tasks/rows'
import {type Sort, sortParams} from '@/tasks/sorts'
import {isTask, type Task} from '@/tasks/task'

// Tasks, as the screens list them: a page at a time, each with the
// schedules of its tasks (whether a due date has a time, and the repeat).

const TASKS = ['tasks'] as const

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
	// not as the value given once for each, which is how the client writes a list.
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
		queryFn: async ({pageParam}) => {
			const project = toValue(list)!
			const order = toValue(sort)
			const inView = toValue(view)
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
		queryFn: async ({pageParam}) => pageOf((await projectTasksList({
			path: {project: toValue(list)!},
			query: {page: pageParam, filter: 'done = true', expand, sort_by: ['done_at', 'id'], order_by: ['desc', 'desc']},
		})).data),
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
		queryFn: async ({pageParam}) => {
			const start = startOfDay(toValue(day), toValue(zone)).getTime()
			const end = startOfDay(addDays(toValue(day), 1), toValue(zone)).getTime()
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
	const changed: Partial<ApiTask> = {}
	for (const field of ['done', 'done_at', 'due_date', 'start_date', 'end_date', 'reminders', 'updated'] as const) {
		if (field in answer) {
			Object.assign(changed, {[field]: answer[field]})
		}
	}
	return {...held, ...changed}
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
			await queries.cancelQueries({queryKey: TASKS})
			inEveryPage(queries, task.id, held => ({...held, ...(backTo ?? {}), done}))
			return {before: task}
		},
		onSuccess: answer => inEveryPage(queries, answer.id, held => afterCheck(held, answer)),
		onError: (_error, {task}, context) => inEveryPage(queries, task.id, held => ({...held, ...(context?.before ?? {})})),
		// Asked for again after the last of several: a task checked off while
		// another is on its way would come back unchecked from an early answer.
		onSettled: () => queries.isMutating({mutationKey: CHECKING}) === 1
			? queries.invalidateQueries({queryKey: TASKS})
			: undefined,
		mutationKey: CHECKING,
	})
}

const CHECKING = ['tasks', 'check'] as const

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
		onSettled: () => queries.invalidateQueries({queryKey: TASKS}),
	})
}

const MOVING = ['tasks', 'move'] as const

/**
 * Moves a task in its list's manual order. It shows at once; the list is
 * asked for again after the last of several moves, which also puts a
 * refused one back.
 */
export function useMoveTask(list: MaybeRefOrGetter<number | undefined>, view: MaybeRefOrGetter<number | undefined>) {
	const queries = useQueryClient()
	const key = () => [...TASKS, 'list', toValue(list), 'open', 'manual'] as const
	return useMutation({
		mutationKey: MOVING,
		mutationFn: async ({task, position}: {task: number, position: number}) =>
			(await tasksPositionUpdate({path: {task}, body: {position, project_view_id: toValue(view)!}})).data,
		onMutate: async ({task, position}) => {
			await queries.cancelQueries({queryKey: key()})
			queries.setQueriesData<Pages>({queryKey: key()}, held => held && {...held, pages: moved(held.pages, task, position)})
		},
		onSettled: () => queries.isMutating({mutationKey: MOVING}) === 1
			? queries.invalidateQueries({queryKey: key()})
			: undefined,
	})
}
