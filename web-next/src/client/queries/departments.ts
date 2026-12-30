import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type QueryClient, useQueries, useQuery, useQueryClient} from '@tanstack/vue-query'
import {
	criaDepartmentsCreate,
	criaDepartmentsDelete,
	criaDepartmentsList,
	criaDepartmentsOrder,
	criaDepartmentsSuggest,
	criaDepartmentsTasks,
	criaDepartmentsUpdate,
	criaTaskDepartmentDelete,
	criaTaskDepartmentRead,
	criaTaskDepartmentUpdate,
} from '@/client/generated/sdk.gen'
import type {CriaStoreDepartment} from '@/client/generated/types.gen'
import {everyPage} from '@/client/pages'
import {departmentsKey, isTaskDepartment, placedKey, taskDepartmentKey} from '@/client/queries/keys'

// A list with departments is a store: its tasks are what to buy, and its
// departments are in the order the store is walked.

/** A department of a store, as the screens hold it. */
export type Department = CriaStoreDepartment & {id: number, title: string}

/**
 * For how long a list's departments are taken as they were last told:
 * they change seldom, and every list asks whether it has any.
 */
const FRESH_FOR = 300_000

/** In no department. */
export const NO_DEPARTMENT = 0

/** What stands in for a department where an item is in none: under it, and to choose. */
export const NONE = {id: NO_DEPARTMENT, title: 'No department'} as const

function known(all: readonly CriaStoreDepartment[] | null | undefined): Department[] {
	return (all ?? [])
		.filter((each): each is Department => each.id !== undefined && each.title !== undefined)
		.sort((a, b) => (a.position ?? 0) - (b.position ?? 0))
}

async function ask(list: number): Promise<Department[]> {
	return known((await criaDepartmentsList({path: {project: list}})).data)
}

/** A list's departments, in walking order. None for a list that is no store. */
export function useDepartments(list: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: computed(() => departmentsKey(toValue(list))),
		queryFn: ({queryKey: [, id]}) => ask(id!),
		enabled: computed(() => toValue(list) !== undefined && toValue(wanted)),
		staleTime: FRESH_FOR,
	})
}

/**
 * Whether each of some lists is a store, by the list's id. A list that
 * isn't known of yet isn't in it; one that couldn't be asked about is
 * taken as none.
 */
export function useStores(lists: MaybeRefOrGetter<readonly number[]>) {
	const ids = computed(() => [...new Set(toValue(lists))].sort((a, b) => a - b))
	return useQueries({
		queries: computed(() => ids.value.map(id => ({
			queryKey: departmentsKey(id),
			queryFn: () => ask(id),
			staleTime: FRESH_FOR,
		}))),
		combine: answers => new Map(answers.flatMap((answer, index): [number, boolean][] =>
			answer.isPending || ids.value[index] === undefined ? [] : [[ids.value[index], (answer.data?.length ?? 0) > 0]])),
	})
}

/**
 * Which department each open task of a list is in, by the task's id: all
 * of them, in as few requests as the server has pages. Asked again when
 * the window is looked at again (someone else may have moved an item),
 * and when an item shows that it says nothing of yet (StoreTasks).
 */
export function usePlaced(list: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: computed(() => placedKey(toValue(list))),
		queryFn: async ({queryKey: [, id]}): Promise<Map<number, number>> => {
			const all = await everyPage(async page => (await criaDepartmentsTasks({path: {project: id!}, query: {page}})).data)
			// The server leaves out the tasks in no department. One can be written in here as in none (placeNew).
			return new Map(all.flatMap(each => each.task_id !== undefined && each.department_id ? [[each.task_id, each.department_id]] : []))
		},
		enabled: computed(() => toValue(list) !== undefined && toValue(wanted)),
	})
}

/** The department one task is in, for its panel. NO_DEPARTMENT: none. */
export function useTaskDepartment(task: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: computed(() => taskDepartmentKey(toValue(task))),
		queryFn: async ({queryKey: [, id]}): Promise<number> => (await criaTaskDepartmentRead({path: {task: id!}})).data.department_id ?? NO_DEPARTMENT,
		enabled: computed(() => toValue(task) !== undefined && toValue(wanted)),
	})
}

// A new task that is being placed (placeNew), for as long as that takes:
// how many times the person has put it somewhere themselves meanwhile,
// not counting the times that failed, and the request that places it
// once it is sent.
interface Placing {
	byHand: number
	sent?: Promise<void>
}
const placings = new WeakMap<QueryClient, Map<number, Placing>>()

function placingsOf(queries: QueryClient): Map<number, Placing> {
	const held = placings.get(queries) ?? new Map<number, Placing>()
	placings.set(queries, held)
	return held
}

/**
 * Puts a task that was just made where the store remembers its name
 * going: "milk" under the department milk was last put in. For a name
 * the store hasn't seen, a server with a language model has it pick
 * one of the store's departments, which takes some seconds. Nothing is
 * done in a list that is no store, or without a suggestion. Not waited
 * for by what makes the task: it shows at once, and under its
 * department when the answer is there. A failure leaves it in no
 * department.
 *
 * What the person chooses meanwhile stands. A task they have placed
 * before the suggestion came is left alone; when the suggestion is
 * already being sent, their choice is sent after it has arrived
 * (usePutInDepartment), so the server has theirs last.
 */
export async function placeNew(queries: QueryClient, list: number, task: number, title: string): Promise<void> {
	const underway = placingsOf(queries)
	const mine: Placing = {byHand: 0}
	underway.set(task, mine)
	try {
		// Where which item is in which is held, the new one is said to be in none
		// for now: it needn't be asked about when it shows (StoreTasks).
		queries.setQueryData<Map<number, number>>(placedKey(list), held => held && new Map(held).set(task, NO_DEPARTMENT))
		// Whether the list is a store is asked at most once in a while: most lists aren't.
		const all = await queries.fetchQuery({queryKey: departmentsKey(list), queryFn: () => ask(list), staleTime: FRESH_FOR})
		if (!all.length) {
			return
		}
		const {department} = (await criaDepartmentsSuggest({path: {project: list}, query: {title}})).data
		if (department?.id === undefined || mine.byHand > 0) {
			return
		}
		const to = department.id
		const sent = criaTaskDepartmentUpdate({path: {task}, body: {department_id: to}})
		mine.sent = sent.then(() => undefined, () => undefined)
		await sent
		if (mine.byHand > 0) {
			// Placed by hand while this was sent: it shows where the person put it, and that is sent now.
			return
		}
		// Which is in which has changed by this one: written where it is held. An answer
		// that is on its way may be from before, and is given up.
		await Promise.all([
			queries.cancelQueries({queryKey: placedKey(list), exact: true}),
			queries.cancelQueries({queryKey: taskDepartmentKey(task), exact: true}),
		])
		if (mine.byHand > 0) {
			return
		}
		queries.setQueryData<Map<number, number>>(placedKey(list), held => held && new Map(held).set(task, to))
		// A panel that is open on the task shows it too.
		if (queries.getQueryState(taskDepartmentKey(task))) {
			queries.setQueryData<number>(taskDepartmentKey(task), to)
		}
	} finally {
		// Only if it is still this one: the same task isn't placed twice, but nothing here relies on that.
		if (underway.get(task) === mine) {
			underway.delete(task)
		}
	}
}

// How many moves are on their way, for each list: counted together for
// everything that moves an item (its row, its panel).
const moves = new WeakMap<QueryClient, Map<number, number>>()

/**
 * Putting a task in a department, or in none. It shows at once. The
 * store remembers the department for the task's name: that is the
 * server's doing.
 */
export function usePutInDepartment() {
	const queries = useQueryClient()
	const underway = moves.get(queries) ?? new Map<number, number>()
	moves.set(queries, underway)
	return async function put(task: number, list: number, department: number): Promise<void> {
		// A new task that is still being placed by suggestion: the person's choice stands.
		const placing = placingsOf(queries).get(task)
		if (placing) {
			placing.byHand++
		}
		underway.set(list, (underway.get(list) ?? 0) + 1)
		// An answer on its way is about the task where it was.
		await Promise.all([
			queries.cancelQueries({queryKey: placedKey(list), exact: true}),
			queries.cancelQueries({queryKey: taskDepartmentKey(task), exact: true}),
		])
		queries.setQueryData<Map<number, number>>(placedKey(list), held => {
			if (!held) {
				return held
			}
			const now = new Map(held)
			if (department === NO_DEPARTMENT) {
				now.delete(task)
			} else {
				now.set(task, department)
			}
			return now
		})
		// Where a panel asks for it: also one that has no answer yet, or whose asking failed.
		if (queries.getQueryState(taskDepartmentKey(task))) {
			queries.setQueryData<number>(taskDepartmentKey(task), department)
		}
		try {
			// One write after the other: the server takes them in the order they arrive, which
			// is not the order they were sent in. The suggestion that is on its way arrives first.
			await placing?.sent
			if (department === NO_DEPARTMENT) {
				await criaTaskDepartmentDelete({path: {task}})
			} else {
				await criaTaskDepartmentUpdate({path: {task}, body: {department_id: department}})
			}
		} catch (error) {
			// Back to what the server has. This choice didn't hold: unless another of
			// the person's does, a suggestion still may.
			if (placing) {
				placing.byHand--
			}
			void queries.invalidateQueries({queryKey: taskDepartmentKey(task), exact: true})
			throw error
		} finally {
			// Which is in which is asked again after the last move: it was put back when it
			// failed, and may have been asked meanwhile (an item was checked off) and answered as it was before.
			const left = (underway.get(list) ?? 1) - 1
			underway.set(list, left)
			if (left === 0) {
				void queries.invalidateQueries({queryKey: placedKey(list), exact: true})
			}
		}
	}
}

/** The orders of one list's departments that are on their way: the last request, and how many were asked for. */
interface Turn {
	sending: Promise<unknown>
	asked: number
}

// A list's orders are sent one after the other, so that the server ends
// on the last one asked for, and only the answer to that one is shown:
// an earlier answer would put back what was moved since. Kept for each
// list, for everything that orders departments (the dialog is in the
// sidebar and on the list's page).
const turns = new WeakMap<QueryClient, Map<number, Turn>>()

/** Adding, renaming, deleting and ordering a list's departments. The server wants write access to the list. */
export function useDepartmentChanges(list: MaybeRefOrGetter<number>) {
	const queries = useQueryClient()
	const key = () => departmentsKey(toValue(list))
	const hold = (change: (held: Department[]) => Department[]) => queries.setQueryData<Department[]>(key(), held => change(held ?? []))

	/** The new one comes last. */
	async function add(title: string): Promise<Department> {
		const [made] = known([(await criaDepartmentsCreate({path: {project: toValue(list)}, body: {title}})).data])
		if (!made) {
			throw new Error('The server made a department without saying which.')
		}
		hold(held => [...held.filter(each => each.id !== made.id), made])
		return made
	}

	async function rename(department: Department, title: string): Promise<void> {
		const saved = (await criaDepartmentsUpdate({path: {project: toValue(list), department: department.id}, body: {title}})).data
		hold(held => held.map(each => each.id === department.id ? {...each, ...saved, id: each.id, title: saved.title ?? title} : each))
	}

	/** Its tasks are left without a department. */
	async function remove(department: Department): Promise<void> {
		await criaDepartmentsDelete({path: {project: toValue(list), department: department.id}})
		hold(held => held.filter(each => each.id !== department.id))
		// Which task is in which, too: for the list, and for each task whose panel holds it.
		void queries.invalidateQueries({queryKey: placedKey(toValue(list))})
		void queries.invalidateQueries({predicate: isTaskDepartment})
	}

	const orders = turns.get(queries) ?? new Map<number, Turn>()
	turns.set(queries, orders)

	/**
	 * Puts them in this order, by their ids. It shows at once, and is put
	 * back when the server refuses the last order asked for: that is when
	 * this fails.
	 */
	async function order(ids: readonly number[]): Promise<void> {
		const project = toValue(list)
		const turn = orders.get(project) ?? {sending: Promise.resolve(), asked: 0}
		orders.set(project, turn)
		const mine = ++turn.asked
		await queries.cancelQueries({queryKey: departmentsKey(project), exact: true})
		queries.setQueryData<Department[]>(departmentsKey(project), held => ids.flatMap(id => (held ?? []).filter(each => each.id === id)))
		const sent = turn.sending.catch(() => undefined).then(() => criaDepartmentsOrder({path: {project}, body: {department_ids: [...ids]}}))
		turn.sending = sent
		try {
			const now = known((await sent).data)
			if (mine === turn.asked) {
				queries.setQueryData<Department[]>(departmentsKey(project), now)
			}
		} catch (error) {
			// A later order is on its way: that one says how it ends, and this one failing isn't the person's news.
			if (mine !== turn.asked) {
				return
			}
			// As the server has them: this order isn't there, and an earlier one may be.
			await queries.invalidateQueries({queryKey: departmentsKey(project), exact: true})
			throw error
		}
	}

	return {add, rename, remove, order}
}
