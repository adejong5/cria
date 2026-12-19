import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type InfiniteData, keepPreviousData, notifyManager, type QueryClient, useInfiniteQuery, useMutation, useQueryClient} from '@tanstack/vue-query'
import {criaTaskSchedulesList, criaTaskScheduleUpdate, patchTasksRead, projectTasksList, projectViewTasksList, taskLabelsBulkReplace, tasksCreate, tasksList, tasksPositionUpdate} from '@/client/generated/sdk.gen'
import {onPersonChanged} from '@/auth/session'
import {changesTo} from '@/client/changes'
import type {Task as ApiTask, JsonPatchOp, LabelWritable, PaginatedTask, Schedule, UserWritable} from '@/client/generated/types.gen'
import {LABELS, makeLabel} from '@/client/queries/labels'
import {inItsTurn, type Owed, settle} from '@/client/queries/turns'
import {addDays, type Day, instantAt, startOfDay} from '@/tasks/days'
import {moved} from '@/tasks/rows'
import {type Sort, sortParams} from '@/tasks/sorts'
import {isTask, type Task} from '@/tasks/task'

// Tasks, as the screens list them: a page at a time, each with the
// schedules of its tasks (whether a due date has a time, and the repeat).

/** The key of every page of tasks that is held. */
export const TASKS = ['tasks'] as const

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
		const all = changed.get(queries) ?? new Map<number, number>()
		changed.set(queries, all)
		all.set(task, (all.get(task) ?? 0) + 1)
	}
	changes.began(queries)
}

// How many changes to each task were begun: what was asked about a task
// before one may be about the task as it no longer is.
const changed = new WeakMap<QueryClient, Map<number, number>>()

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

/** The schedules of tasks. */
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

/** How often a schedule an answer left unsettled is asked for again. */
const STALLED_TRIES = 3

/** Whether the server hasn't yet said if a schedule's rule still gives a next date. */
function unsettled(schedule: Schedule): boolean {
	return Boolean(schedule.rrule) && schedule.rule_stalled === undefined
}

// The tasks whose schedules are being asked for again, with how often each was.
const unsettledOf = new WeakMap<QueryClient, Map<number, number>>()

// Counts the people who were signed in here, one after another. Heard
// once, for every client: a client is not held on to for it, and lets go
// of what was the last person's when it next looks (see settling).
let person = 0
onPersonChanged(() => {
	person++
})

/**
 * Whether a rule still gives a next date takes the server a moment for
 * each: one request works out only so many, and leaves the rest out.
 * What was read is shown as it is. Whatever reads schedules calls this
 * with its client (the first call sets it up, the rest do nothing, so
 * no client is left without): from then on, the schedules an answer
 * left unsettled are asked for again behind it, a few times and no
 * more, and written where the task is held: a list's page, the task's
 * panel.
 *
 * It goes by what the client comes to hold, so an answer is always
 * written into what it was asked for. One request is on its way at a
 * time, for every task that waits: lists that have the same task don't
 * each ask.
 */
export function settling(queries: QueryClient): void {
	if (unsettledOf.has(queries)) {
		return
	}
	const waiting = new Map<number, number>()
	unsettledOf.set(queries, waiting)
	// Whose tasks these are. Nothing of one person's is asked for, or kept
	// count of, once another is signed in.
	let mine = person
	function samePerson(): boolean {
		if (mine === person) {
			return true
		}
		mine = person
		waiting.clear()
		changed.delete(queries)
		return false
	}
	/** Whether a round of asking is under way: there is one at a time. */
	let asking = false

	/** Counts a try for each task, and lets go of those that have had theirs. */
	function tried(ids: number[]): void {
		for (const id of ids) {
			const tries = (waiting.get(id) ?? 0) + 1
			if (tries >= STALLED_TRIES) {
				waiting.delete(id)
			} else {
				waiting.set(id, tries)
			}
		}
	}

	async function ask(): Promise<void> {
		asking = true
		try {
			await rounds()
		} finally {
			asking = false
		}
	}

	async function rounds(): Promise<void> {
		while (waiting.size) {
			const ids = [...waiting.keys()]
			const before = new Map(ids.map(id => [id, changed.get(queries)?.get(id)]))
			let now: Schedule[]
			try {
				now = await schedulesOf(ids)
			} catch {
				// A row and a panel can do without the answer.
				waiting.clear()
				return
			}
			// Asked for someone who is gone: the answer is nobody's here.
			if (!samePerson()) {
				continue
			}
			// A task that was changed meanwhile (its due date maybe, which the
			// answer goes by) is asked about again, as it is now. That is a try
			// like any other: changes that keep coming don't keep this asking.
			const same = (id: number) => changed.get(queries)?.get(id) === before.get(id)
			const answers = new Map(now.flatMap(each => each.task_id !== undefined && !unsettled(each) && same(each.task_id) ? [[each.task_id, each] as const] : []))
			tried(ids.filter(id => !answers.has(id)))
			answers.forEach((_answer, id) => waiting.delete(id))
			if (!answers.size) {
				continue
			}
			// Only what was asked: not over a repeat that was changed meanwhile.
			// Whether a rule gives a next date goes by where it counts from, too.
			const settledIn = (held: Schedule): Schedule => {
				const answer = held.task_id === undefined ? undefined : answers.get(held.task_id)
				return answer && held.rrule === answer.rrule && held.repeat_from === answer.repeat_from && unsettled(held)
					? {...held, rule_stalled: answer.rule_stalled}
					: held
			}
			// Written once for all the answers, into the lists that have one of the tasks.
			notifyManager.batch(() => {
				queries.setQueriesData<Pages>({queryKey: TASKS}, held => held?.pages.some(page => page.schedules.some(each => settledIn(each) !== each))
					? {...held, pages: held.pages.map(page => ({...page, schedules: page.schedules.map(settledIn)}))}
					: held)
				answers.forEach((_answer, id) => inOne(queries, id, one => ({...one, schedule: settledIn(one.schedule)})))
			})
		}
	}

	queries.getQueryCache().subscribe(event => {
		// What was fetched, not what was written here (an answer of this, a change shown ahead).
		if (event.type !== 'updated' || event.action.type !== 'success' || event.action.manual) {
			return
		}
		const [kind, , more] = event.query.queryKey as readonly unknown[]
		const held: unknown = event.query.state.data
		let schedules: Schedule[] = []
		if (kind === TASKS[0]) {
			schedules = (held as Pages | undefined)?.pages.flatMap(page => page.schedules) ?? []
		} else if (kind === oneKey(undefined)[0] && more === undefined) {
			schedules = held ? [(held as One).schedule] : []
		}
		samePerson()
		for (const each of schedules) {
			if (unsettled(each) && each.task_id !== undefined && !waiting.has(each.task_id)) {
				waiting.set(each.task_id, 0)
			}
		}
		if (!asking && waiting.size) {
			void ask()
		}
	})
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
	settling(useQueryClient())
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
	settling(useQueryClient())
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
	settling(useQueryClient())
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

/** The key of everything held of one task by itself. */
export function oneKey(id: number | undefined): readonly ['task', number | undefined] {
	return ['task', id]
}

/** The key of a task's event in the calendar, as its panel holds it: under the task's own. */
export function eventKey(id: number | undefined) {
	return [...oneKey(id), 'event'] as const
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

/** Changes a task wherever it is held: in every page that lists it, and by itself (its panel). */
export function taskEverywhere(queries: QueryClient, id: number, change: (task: Task) => Task): void {
	inPagesWith(queries, id, page => ({...page, tasks: page.tasks.map(task => task.id === id ? change(task) : task)}))
	inOne(queries, id, one => ({...one, task: change(one.task)}))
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
	/** As the server counts it: 1 (low) to 5. */
	priority?: number
	/** The ids of the people it is given to. */
	people?: number[]
	/** The labels it gets: the id of one that there is, the title of one to make. */
	labels?: (number | string)[]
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
		mutationFn: async ({list, title, due, priority, people, labels}: Added) => {
			const timed = due?.minutes !== undefined && due.minutes !== null
			const made = (await tasksCreate({
				path: {project: list},
				body: {
					title,
					...(due ? {due_date: (timed ? due.instant ?? instantAt(due.day, due.minutes!, due.zone) : startOfDay(due.day, due.zone)).toISOString()} : {}),
					...(priority ? {priority} : {}),
					...(people?.length ? {assignees: people.map(id => byId<UserWritable>(id))} : {}),
				},
			})).data
			const missed: Missed[] = []
			if (made.id !== undefined) {
				const id = made.id
				const [day, labelled] = await Promise.allSettled([
					due ? criaTaskScheduleUpdate({path: {task: id}, body: {has_time: timed, timezone: due.zone, rrule: '', repeat_from: 'due'}}) : undefined,
					labels?.length ? label(queries, id, labels) : undefined,
				])
				if (day.status === 'rejected') {
					missed.push('day')
				}
				if (labelled.status === 'rejected') {
					missed.push('labels')
				}
			}
			return {task: made, missed}
		},
		onSettled: (_made, _error, {list, due, labels}) => {
			if (labels?.some(each => typeof each === 'string')) {
				void queries.invalidateQueries({queryKey: LABELS})
			}
			// A task with a date is on Today or Upcoming too.
			ended(queries, due ? TASKS : ofList(list))
		},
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
