import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type InfiniteData, keepPreviousData, type QueryClient, useInfiniteQuery, useMutation, useQueryClient} from '@tanstack/vue-query'
import {criaTaskSchedulesList, criaTaskScheduleUpdate, patchTasksRead, projectTasksList, projectViewTasksList, taskLabelsBulkReplace, tasksCreate, tasksList, tasksPositionUpdate} from '@/client/generated/sdk.gen'
import {WEEK_FRESH_FOR} from '@/calendar/week'
import {changesTo} from '@/client/changes'
import type {Task as ApiTask, JsonPatchOp, LabelWritable, PaginatedTask, Schedule, UserWritable} from '@/client/generated/types.gen'
import {placeNew} from '@/client/queries/departments'
import {eventKey, foundKey, isFound, isLabelled, isOne, isUndated, labelledKey, oneKey, TASKS, UNDATED, weekKey} from '@/client/queries/keys'
import {LABELS, makeLabel} from '@/client/queries/labels'
import {settleBehind, taskChanged} from '@/client/queries/settling'
import {inItsTurn, type Owed, settle} from '@/client/queries/turns'
import {addDays, type Day, dueWithin, instantAt, startOfDay} from '@/tasks/days'
import {moved} from '@/tasks/rows'
import {type Sort, sortParams} from '@/tasks/sorts'
import {isTask, type Task} from '@/tasks/task'

// Tasks, as the screens list them: a page at a time, each with the
// schedules of its tasks (whether a due date has a time, and the repeat).

// Checks, moves and new tasks alike are counted together: the tasks are
// asked for again after the last of them (see changesTo). Not waited for
// by the change: what it did shows already.
const changes = changesTo(TASKS)

/**
 * A change began. `task` is the task it is to, when it is to what a
 * task is (its dates, its repeat, whether it is done) and not to where
 * it stands in a list.
 */
export function began(queries: QueryClient, task?: number): void {
	if (task !== undefined) {
		// An answer about its rule that is on its way is about the task as it was.
		taskChanged(queries, task)
	}
	changes.began(queries)
}

/**
 * `touched` is the key of the tasks the change could have changed: one
 * list's for a move, every list's for a check (a task is in its list and
 * in Today), null for a change that no list goes by.
 */
export function ended(queries: QueryClient, touched: readonly unknown[] | null = TASKS): void {
	void changes.ended(queries, touched)
}

/** The key of everything that is held of one list's tasks. */
export function ofList(list: number | undefined): readonly unknown[] {
	return [...TASKS, 'list', list]
}

/** One page of tasks. */
export interface TaskPage {
	tasks: Task[]
	schedules: Schedule[]
	page: number
	pages: number
}

/** How many tasks the server gives the schedules of in one request. */
const MOST_SCHEDULES = 250

/** The schedules of tasks: of as many as one request takes (a page of a list has fewer). */
async function schedulesOf(ids: number[]): Promise<Schedule[]> {
	if (!ids.length) {
		return []
	}
	// The server reads the ids as one value with commas between them ("1,2,3"),
	// not as the value given once for each, which is how the client writes a list
	// (issue #75: the API's description should say so, and this goes away).
	return (await criaTaskSchedulesList({
		query: {task_ids: ids},
		querySerializer: {array: {explode: false, style: 'form'}},
	})).data ?? []
}

async function pageOf(got: PaginatedTask): Promise<TaskPage> {
	const tasks = (got.items ?? []).filter(isTask)
	return {tasks, schedules: await schedulesOf(tasks.map(task => task.id)), page: got.page ?? 1, pages: got.total_pages ?? 1}
}

/**
 * Has the schedules an answer left unsettled asked for again behind it
 * (settling.ts), for a list's pages and a task's panel. Whatever reads
 * schedules calls this with its client.
 */
export function settling(queries: QueryClient): void {
	settleBehind(queries, {
		schedulesIn(key, data) {
			if (key[0] === TASKS[0]) {
				return (data as Pages | undefined)?.pages.flatMap(page => page.schedules) ?? []
			}
			// The task itself, not what else is kept under its key (its calendar event).
			return isOne({queryKey: key}) && data ? [(data as One).schedule] : []
		},
		ask: schedulesOf,
		most: MOST_SCHEDULES,
		pause: 2000,
		write(tasks, settle) {
			// Into the lists that have one of the tasks, and no other.
			queries.setQueriesData<Pages>({queryKey: TASKS}, held => held?.pages.some(page => page.schedules.some(each => settle(each) !== each))
				? {...held, pages: held.pages.map(page => ({...page, schedules: page.schedules.map(settle)}))}
				: held)
			tasks.forEach(task => inOne(queries, task, one => ({...one, schedule: settle(one.schedule)})))
		},
	})
}

function nextPage(last: TaskPage): number | undefined {
	return last.page < last.pages && last.tasks.length ? last.page + 1 : undefined
}

const OPEN = 'done = false'

/**
 * What a list's tasks are narrowed to, as their key has it: a part with
 * a name, last in the key, so that it is found there whatever else the
 * key gets (goesBy).
 */
export interface NarrowQuery {
	/** More that must hold, in the server's filter language. Empty for all of the list. */
	narrowed: string
	/** The fields of a task that says something about, besides its dates: "labels", "assignees", "priority". */
	by: readonly string[]
}

const ALL_OF_IT: NarrowQuery = {narrowed: '', by: []}

function isNarrowed(part: unknown): part is NarrowQuery {
	return typeof part === 'object' && part !== null && 'narrowed' in part
}

/** Two filters that must both hold; the second may be empty. */
function both(filter: string, more: string): string {
	return more ? `${filter} && ${more}` : filter
}
const expand = ['comment_count'] as ['comment_count']

/**
 * A list's open tasks, in an order. The manual order is the list view's
 * own, so it is asked of that view; a list that has none (it can be
 * deleted in the classic app) falls back to the newest first, which is
 * where the manual order puts a new task too.
 */
export function useListTasks(
	list: MaybeRefOrGetter<number | undefined>,
	sort: MaybeRefOrGetter<Sort>,
	view: MaybeRefOrGetter<number | undefined>,
	/** What the list is narrowed to. */
	narrowed: MaybeRefOrGetter<NarrowQuery> = ALL_OF_IT,
) {
	settling(useQueryClient())
	return useInfiniteQuery({
		queryKey: computed(() => [...TASKS, 'list', toValue(list), 'open', toValue(sort), toValue(view), toValue(narrowed)] as const),
		// What is asked is read from the key the answer is kept under, here and
		// below: an older key asked again gets its own answer, not the newest's.
		queryFn: async ({pageParam, queryKey: [, , project, , order, inView, more]}) => {
			const filter = both(OPEN, more.narrowed)
			if (project === undefined) {
				throw new Error('no list to ask for')
			}
			if (order === 'manual' && inView !== undefined) {
				return pageOf((await projectViewTasksList({path: {project, view: inView}, query: {page: pageParam, filter, expand, ...sortParams('manual')}})).data)
			}
			const params = order === 'manual' ? {sort_by: ['id'], order_by: ['desc']} : sortParams(order)
			return pageOf((await projectTasksList({path: {project}, query: {page: pageParam, filter, expand, ...params}})).data)
		},
		initialPageParam: 1,
		getNextPageParam: nextPage,
		enabled: computed(() => toValue(list) !== undefined),
	})
}

/** A list's finished tasks, the last finished first. Asked for only where they are shown. */
export function useDoneTasks(list: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean>, narrowed: MaybeRefOrGetter<NarrowQuery> = ALL_OF_IT) {
	settling(useQueryClient())
	return useInfiniteQuery({
		queryKey: computed(() => [...TASKS, 'list', toValue(list), 'done', toValue(narrowed)] as const),
		queryFn: async ({pageParam, queryKey: [, , project, , more]}) => {
			if (project === undefined) {
				throw new Error('no list to ask for')
			}
			return pageOf((await projectTasksList({
				path: {project},
				query: {page: pageParam, filter: both('done = true', more.narrowed), expand, sort_by: ['done_at', 'id'], order_by: ['desc', 'desc']},
			})).data)
		},
		initialPageParam: 1,
		getNextPageParam: nextPage,
		enabled: computed(() => toValue(list) !== undefined && toValue(wanted)),
	})
}

/**
 * Open tasks by when they are due, soonest first, in every list: `before`
 * a day (what is overdue) or `on` it (Today).
 * Each is asked for by itself, so that what is due today doesn't wait
 * behind a long list of what is overdue.
 */
export function useDueTasks(which: 'before' | 'on', day: MaybeRefOrGetter<Day>, zone: MaybeRefOrGetter<string>) {
	settling(useQueryClient())
	return useInfiniteQuery({
		queryKey: computed(() => [...TASKS, 'due', which, toValue(day), toValue(zone)] as const),
		queryFn: async ({pageParam, queryKey: [, , , ofDay, inZone]}) => {
			const range = {
				before: () => dueWithin(null, addDays(ofDay, -1), inZone),
				on: () => dueWithin(ofDay, ofDay, inZone),
			}[which]()
			return pageOf((await tasksList({query: {page: pageParam, filter: `${OPEN} && ${range}`, expand, sort_by: ['due_date', 'id'], order_by: ['asc', 'asc']}})).data)
		},
		initialPageParam: 1,
		getNextPageParam: nextPage,
		// The day and the time zone are part of the question: at midnight the
		// rows stay up, read for the new day, until the new answer is there.
		placeholderData: keepPreviousData,
	})
}

/**
 * The open tasks due in the week that starts on a day, in every list,
 * soonest first: a page at a time, as every list of tasks is held. The
 * week view asks for the pages that follow by itself.
 */
export function useWeekTasks(week: MaybeRefOrGetter<Day>, zone: MaybeRefOrGetter<string>) {
	settling(useQueryClient())
	return useInfiniteQuery({
		queryKey: computed(() => weekKey(toValue(week), toValue(zone))),
		queryFn: async ({pageParam, queryKey: [, , ofWeek, inZone]}) => pageOf((await tasksList({query: {
			page: pageParam,
			filter: `${OPEN} && ${dueWithin(ofWeek, addDays(ofWeek, 6), inZone)}`,
			expand,
			sort_by: ['due_date', 'id'],
			order_by: ['asc', 'asc'],
		}})).data),
		initialPageParam: 1,
		getNextPageParam: nextPage,
		// A week that was looked at a moment ago isn't asked for again on coming back to it.
		// A change to a task made here asks for it again whatever its age, as for every list.
		staleTime: WEEK_FRESH_FOR,
	})
}

/**
 * The open tasks without a date, in every list, the most urgent first and
 * then the newest: a page at a time. The server's filter has no word for
 * "none": it is asked for what is due before there was anything to do,
 * and for what has no date with it. The same goes for the assignees: with
 * `person`, a username, it is their tasks and those of nobody. The tasks
 * of the lists in `without` are left out. All by the server, so that a page
 * isn't filled with what isn't shown. As long as `without` is undefined,
 * nothing is asked.
 */
export function useUndatedTasks(without: MaybeRefOrGetter<readonly number[] | undefined>, person: MaybeRefOrGetter<string | undefined>) {
	settling(useQueryClient())
	return useInfiniteQuery({
		queryKey: computed(() => [...UNDATED, toValue(without) ?? [], toValue(person)] as const),
		queryFn: async ({pageParam, queryKey: [, , lists, who]}) => pageOf((await tasksList({query: {
			page: pageParam,
			filter: [
				OPEN,
				'due_date < \'1971-01-01T00:00:00Z\'',
				...(who ? [`assignees in ${who}`] : []),
				...(lists.length ? [`project not in ${lists.join(',')}`] : []),
			].join(' && '),
			filter_include_nulls: true,
			expand,
			sort_by: ['priority', 'id'],
			order_by: ['desc', 'desc'],
		}})).data),
		initialPageParam: 1,
		getNextPageParam: nextPage,
		enabled: computed(() => toValue(without) !== undefined),
	})
}

/**
 * The tasks a saved filter finds: all of them, finished ones too where
 * the filter doesn't leave them out. Asked as the classic app asks, so
 * that both show the same tasks in the same order: of the filter's list
 * view, in that view's own order (then the filter's). The server keeps a
 * saved filter as a list with an id below -1. One whose list view is
 * gone is asked for in the filter's order alone.
 */
export function useFilterTasks(project: MaybeRefOrGetter<number | undefined>, view: MaybeRefOrGetter<number | undefined>) {
	settling(useQueryClient())
	return useInfiniteQuery({
		queryKey: computed(() => foundKey(toValue(project), toValue(view))),
		queryFn: async ({pageParam, queryKey: [, , id, inView]}) => {
			if (id === undefined) {
				throw new Error('no filter to ask for')
			}
			if (inView !== undefined) {
				return pageOf((await projectViewTasksList({path: {project: id, view: inView}, query: {page: pageParam, expand, ...sortParams('manual')}})).data)
			}
			return pageOf((await projectTasksList({path: {project: id}, query: {page: pageParam, expand}})).data)
		},
		initialPageParam: 1,
		getNextPageParam: nextPage,
		enabled: computed(() => toValue(project) !== undefined),
	})
}

/** Among the fields goesBy is asked about: the task was just made, and has no date. */
const NEW = 'new'

/**
 * Whether a screen that shows now lists tasks by one of these fields,
 * besides a task's list, its dates and whether it is done: a saved
 * filter (which can go by any field), a label's tasks (by their labels),
 * the tasks without a date (by their priority, whose they are, and that
 * one is NEW), or a list that is narrowed to one of them. Only
 * what shows counts: what is merely kept from an earlier screen is asked
 * for again when it is looked at next.
 */
export function goesBy(queries: QueryClient, fields: readonly string[]): boolean {
	const any = (among: readonly string[]) => among.some(field => fields.includes(field))
	return queries.getQueryCache().findAll({queryKey: TASKS, type: 'active'}).some(({queryKey: key}) =>
		isFound(key)
		|| (isUndated(key) && any([NEW, 'priority', 'assignees']))
		|| (isLabelled(key) && any(['labels']))
		|| key.some(part => isNarrowed(part) && any(part.by)))
}

/** Tasks that were found, as they are asked for a page at a time: a saved filter's, or a label's. */
export type FoundTasks = ReturnType<typeof useFilterTasks>

/** The open tasks with a label, in every list, the soonest due first. */
export function useLabelTasks(label: MaybeRefOrGetter<number | undefined>): FoundTasks {
	settling(useQueryClient())
	return useInfiniteQuery({
		queryKey: computed(() => labelledKey(toValue(label))),
		queryFn: async ({pageParam, queryKey: [, , id]}) => {
			if (id === undefined) {
				throw new Error('no label to ask for')
			}
			return pageOf((await tasksList({query: {page: pageParam, filter: `${OPEN} && labels in ${id}`, expand, sort_by: ['due_date', 'id'], order_by: ['asc', 'asc']}})).data)
		},
		initialPageParam: 1,
		getNextPageParam: nextPage,
		enabled: computed(() => toValue(label) !== undefined),
	})
}

type Pages = InfiniteData<TaskPage, number>

/**
 * One task by itself, as its panel has it: with its schedule, and what
 * the person may do with it (as the server counts it: 0 read, 1 write).
 * Kept apart from the pages of tasks, under a key of its own.
 */
export interface One {
	task: Task
	schedule: Schedule
	may: number
}

/**
 * After a change to a task: asks again for the task by itself (its panel
 * has it from nowhere else) and for its event in the calendar, as far as
 * this change or an earlier one leaves them to ask, once none of the
 * task's changes are on their way (turns.ts). Whatever takes a turn among
 * a task's changes calls this when it ends, also with nothing to ask
 * itself: it may be the last. For a task that is `gone` (in the trash)
 * nothing is asked, and nothing is left to ask.
 */
export function askAgain(queries: QueryClient, id: number, leaves: readonly Owed[], gone = false): void {
	for (const each of settle(queries, id, leaves)) {
		if (gone) {
			continue
		}
		if (each === 'task') {
			void queries.invalidateQueries({queryKey: oneKey(id), exact: true})
		} else {
			void queries.invalidateQueries({queryKey: eventKey(id)})
		}
	}
}

/** Changes a task where it is held by itself. */
function inOne(queries: QueryClient, id: number, change: (one: One) => One): void {
	queries.setQueryData<One>(oneKey(id), held => held && change(held))
}

/** Changes every page that is held and lists a task. */
function inPagesWith(queries: QueryClient, id: number, change: (page: TaskPage) => TaskPage): void {
	queries.setQueriesData<Pages>({queryKey: TASKS}, held => held && {
		...held,
		pages: held.pages.map(page => page.tasks.some(task => task.id === id) ? change(page) : page),
	})
}

/**
 * The ids of the tasks that hold a copy of a task: its parents and
 * subtasks, as any held copy of it says. A task that is held nowhere
 * itself (a subtask in another list, seen only in its parent's panel)
 * is looked for in the others.
 */
function relatedTo(queries: QueryClient, id: number): Set<number> {
	const lists = queries.getQueriesData<Pages>({queryKey: TASKS})
	const copies = [
		queries.getQueryData<One>(oneKey(id))?.task,
		...lists.flatMap(([, held]) => held?.pages.map(page => page.tasks.find(task => task.id === id)) ?? []),
	].filter(copy => copy !== undefined)
	const ids = new Set<number>()
	if (!copies.length) {
		for (const [, held] of lists) {
			for (const task of held?.pages.flatMap(page => page.tasks) ?? []) {
				if (Object.values(task.related_tasks ?? {}).some(kind => kind?.some(each => each.id === id))) {
					ids.add(task.id)
				}
			}
		}
		return ids
	}
	for (const copy of copies) {
		for (const kind of Object.values(copy?.related_tasks ?? {})) {
			kind?.forEach(each => each.id !== undefined && ids.add(each.id))
		}
	}
	return ids
}

/**
 * Changes a task wherever it is held: in every page that lists it, by
 * itself (its panel), and as its parents and subtasks hold it, which is
 * where a parent's count of what is done comes from.
 */
export function taskEverywhere(queries: QueryClient, id: number, change: (task: Task) => Task): void {
	// Who holds a copy is read before the change: in the lists only those are gone to, not every task there is.
	const holders = relatedTo(queries, id)
	inOne(queries, id, one => ({...one, task: change(one.task)}))
	// Of what a related task holds of it, only what was changed: its own
	// parents and subtasks, say, are not held there.
	const asRelated = (task: Task): Task => ({
		...task,
		related_tasks: Object.fromEntries(Object.entries(task.related_tasks ?? {}).map(([kind, tasks]) => [kind, tasks === null ? null : tasks.map(each => {
			if (each.id !== id || !isTask(each)) {
				return each
			}
			return {...change(each), related_tasks: each.related_tasks}
		})])),
	})
	// The lists are gone through once, for the task and for those that hold a
	// copy alike. One that has none of them is left as it is held, and isn't
	// drawn again.
	const inList = (task: Task): Task => task.id === id ? change(task) : holders.has(task.id) ? asRelated(task) : task
	queries.setQueriesData<Pages>({queryKey: TASKS}, held => {
		if (!held?.pages.some(page => page.tasks.some(task => task.id === id || holders.has(task.id)))) {
			return held
		}
		return {...held, pages: held.pages.map(page => page.tasks.some(task => task.id === id || holders.has(task.id)) ? {...page, tasks: page.tasks.map(inList)} : page)}
	})
	// The tasks held by themselves are few (the panels that were opened), and
	// one of them can be the only place the task is held at all: a subtask
	// in its parent's panel. Each is looked at.
	queries.setQueriesData<One>({predicate: isOne}, held => {
		const holds = held && Object.values(held.task.related_tasks ?? {}).some(kind => kind?.some(each => each.id === id))
		return holds ? {...held, task: asRelated(held.task)} : held
	})
}

/** A task's schedule as it is held, in a list's page or with the task by itself; undefined when it is in neither. */
export function scheduleHeld(queries: QueryClient, id: number): Schedule | undefined {
	const one = queries.getQueryData<One>(oneKey(id))
	if (one) {
		return one.schedule
	}
	for (const [, held] of queries.getQueriesData<Pages>({queryKey: TASKS})) {
		const found = held?.pages.flatMap(page => page.schedules).find(each => each.task_id === id)
		if (found) {
			return found
		}
	}
	return undefined
}

/** Changes a task's schedule wherever the task is held. */
export function scheduleEverywhere(queries: QueryClient, id: number, change: (schedule: Schedule) => Schedule): void {
	inPagesWith(queries, id, page => ({
		...page,
		schedules: [...page.schedules.filter(each => each.task_id !== id), change(page.schedules.find(each => each.task_id === id) ?? {task_id: id})],
	}))
	inOne(queries, id, one => ({...one, schedule: change(one.schedule)}))
}

/** Takes a task out of every page that lists it. */
export function outOfEveryPage(queries: QueryClient, id: number): void {
	inPagesWith(queries, id, page => ({...page, tasks: page.tasks.filter(task => task.id !== id)}))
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
			// In its turn among the task's other changes (turns.ts): a title that
			// is on its way from the task's panel isn't written over by the check.
			return afterCheck(task, (await inItsTurn(queries, task.id, () => patchTasksRead({path: {task: task.id}, body}))).data)
		},
		onMutate: async ({task, done, backTo}: Check) => {
			began(queries, task.id)
			// An answer on its way was read before the check: it mustn't put the
			// task back, in a list or in the task's panel.
			await Promise.all([
				queries.cancelQueries({queryKey: TASKS}),
				queries.cancelQueries({queryKey: oneKey(task.id), exact: true}),
			])
			// Only what a check changes goes from one copy of the task to the others:
			// the copy at hand may be Today's, which has no place in a manual order.
			taskEverywhere(queries, task.id, held => ({...held, ...(backTo ? checkFields(backTo) : {}), done}))
		},
		onSuccess: answer => taskEverywhere(queries, answer.id, held => afterCheck(held, answer)),
		// Refused: back to the task as it was when it was checked.
		onError: (_error, {task}) => taskEverywhere(queries, task.id, held => afterCheck(held, task)),
		onSettled: (_answer, _error, {task}) => {
			// As after any other change to the task (task.ts). Its event in the
			// calendar too: a task that is done is marked there.
			askAgain(queries, task.id, ['task', 'event'])
			ended(queries)
		},
	})
}

/**
 * What a new task is given: a list and a title, and whatever else was
 * said of it. A day that is due is meant in a time zone; with `minutes`
 * (after midnight) it has a time on that day. A time that was said as a
 * moment ("in two hours") is that moment (`instant`), not the day and
 * minutes worked back into one: on the night the clocks go back an hour
 * comes twice.
 */
export interface Added {
	list: number
	title: string
	due?: {day: Day, zone: string, minutes?: number | null, instant?: Date | null}
	/** When it ends: only with a time of day it is due at, which is when it starts. */
	end?: Date
	/** How it repeats, as the server takes a rule ("FREQ=WEEKLY"). Only with a day it is due. */
	repeat?: string
	/** As the server counts it: 1 (low) to 5. */
	priority?: number
	/** The ids of the people it is given to. */
	people?: number[]
	/** The labels it gets: the id of one that there is, the title of one to make. */
	labels?: (number | string)[]
	/** Its notes, as the server keeps them (HTML). */
	notes?: string
	/** Its reminders, each as seconds before it is due. Only with a day it is due. */
	reminders?: number[]
}

/** What of a new task couldn't be saved, though the task was made. */
export type Missed = 'day' | 'labels'

// The API's description leaves the id out of a person or a label that is
// written, and the server tells them apart by nothing else. This cast goes
// when the description is right (#76).
const byId = <Written>(id: number) => ({id}) as Written

/**
 * Puts labels on a task, making the ones that aren't there yet. One that
 * can't be made doesn't keep the others off the task: they are put on,
 * and then it is said that not all of them were.
 */
async function label(queries: QueryClient, task: number, wanted: (number | string)[]): Promise<void> {
	const made = await Promise.allSettled(wanted.map(async each => {
		if (typeof each === 'number') {
			return each
		}
		return (await makeLabel(queries, each)).id
	}))
	const ids = made.map(each => each.status === 'fulfilled' ? each.value : undefined).filter(id => id !== undefined)
	if (ids.length) {
		await taskLabelsBulkReplace({path: {task}, body: {labels: ids.map(id => byId<LabelWritable>(id))}})
	}
	if (ids.length < wanted.length) {
		throw new Error('Not every label could be made.')
	}
}

/**
 * Makes a task. Whether its due date has a time is in its schedule, with
 * the time zone the date was meant in: a task without a time stays on its
 * day wherever it is read.
 *
 * The schedule and the labels are requests of their own, after the task
 * is made. When one fails the task is there all the same, and it is not
 * made again: the answer says what is missing (`missed`). Without its
 * schedule a task reads as due on its day, without a time, for as long as
 * the person's time zone stays what it is.
 */
export function useAddTask() {
	const queries = useQueryClient()
	return useMutation({
		onMutate: () => began(queries),
		mutationFn: async ({list, title, due, end, repeat, priority, people, labels, notes, reminders}: Added) => {
			const timed = due?.minutes !== undefined && due.minutes !== null
			const made = (await tasksCreate({
				path: {project: list},
				body: {
					title,
					...(due ? {due_date: (timed ? due.instant ?? instantAt(due.day, due.minutes!, due.zone) : startOfDay(due.day, due.zone)).toISOString()} : {}),
					...(timed && end ? {end_date: end.toISOString()} : {}),
					...(priority ? {priority} : {}),
					...(people?.length ? {assignees: people.map(id => byId<UserWritable>(id))} : {}),
					...(notes ? {description: notes} : {}),
					...(due && reminders?.length ? {reminders: reminders.map(seconds => ({relative_to: 'due_date' as const, relative_period: -seconds}))} : {}),
				},
			})).data
			const missed: Missed[] = []
			if (made.id !== undefined) {
				const id = made.id
				const [day, labelled] = await Promise.allSettled([
					due ? criaTaskScheduleUpdate({path: {task: id}, body: {has_time: timed, timezone: due.zone, rrule: repeat ?? '', repeat_from: 'due'}}) : undefined,
					labels?.length ? label(queries, id, labels) : undefined,
				])
				// In a store: under the department its name was last put in. Not waited for,
				// and left where it is when that fails.
				placeNew(queries, list, id, title).catch(() => undefined)
				if (day.status === 'rejected') {
					missed.push('day')
				}
				if (labelled.status === 'rejected') {
					missed.push('labels')
				}
			}
			return {task: made, missed}
		},
		onSettled: (_made, _error, {list, due, priority, people, labels}) => {
			if (labels?.some(each => typeof each === 'string')) {
				void queries.invalidateQueries({queryKey: LABELS})
			}
			// A task with a date is on Today or the calendar too. And it is added from any screen: one
			// that shows now may list it by what it was given (a label's tasks, a saved filter).
			const given = [NEW, ...(labels?.length ? ['labels'] : []), ...(people?.length ? ['assignees'] : []), ...(priority ? ['priority'] : [])]
			ended(queries, due || goesBy(queries, given) ? TASKS : ofList(list))
		},
	})
}

/**
 * For adding several tasks one after the other: from `hold()` until the
 * function it returns is called, the lists are asked for again once, when
 * the last of the tasks has its answer, and not after each.
 */
export function useAddingSeveral(): {hold: () => () => void} {
	const queries = useQueryClient()
	return {
		hold() {
			began(queries)
			// Counted and nothing more: what is asked for again is what the tasks themselves touched.
			return () => void ended(queries, null)
		},
	}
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
