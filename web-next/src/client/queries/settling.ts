import {notifyManager, type QueryClient} from '@tanstack/vue-query'
import {onPersonChanged} from '@/auth/session'
import type {Schedule} from '@/client/generated/types.gen'

// Whether a rule still gives a next date takes the server a moment for
// each schedule: one request works out only so many, and leaves the rest
// unsettled. What was read is shown as it is. Here, the schedules an
// answer left unsettled are asked for again behind it, a few times and no
// more, and written where the task is held.
//
// It goes by what the client comes to hold, so an answer is always
// written into what it was asked for. One request is on its way at a
// time, for every task that waits: lists that have the same task don't
// each ask. Nothing of one person's tasks is asked for, or written, once
// another is signed in.

/** How often a schedule an answer left unsettled is asked for again. */
export const TRIES = 3

/** Whether the server hasn't yet said if a schedule's rule still gives a next date. */
export function unsettled(schedule: Schedule): boolean {
	return Boolean(schedule.rrule) && schedule.rule_stalled === undefined
}

/** Where the schedules are held, and how they are asked for. */
export interface Held {
	/** The schedules in what a query fetched; none for a query that holds no tasks. */
	schedulesIn(key: readonly unknown[], data: unknown): Schedule[]
	ask(tasks: number[]): Promise<Schedule[]>
	/** How many tasks one request may ask about. */
	most: number
	/** How long to wait after a request that failed before the next, in milliseconds. */
	pause: number
	/** Puts each held schedule of these tasks through `settle`, wherever it is held. */
	write(tasks: number[], settle: (held: Schedule) => Schedule): void
}

interface Asking {
	/** The tasks that wait for an answer, with how often each was asked about. */
	waiting: Map<number, number>
	/** Of the tasks being asked about now, those that weren't changed since. */
	same: Set<number>
	/**
	 * The tasks that had their tries without an answer. They aren't asked
	 * about again each time a list with them is read: only once the task
	 * is changed.
	 */
	givenUp: Set<number>
}

const askingOf = new WeakMap<QueryClient, Asking>()

// Counts the people who were signed in here, one after another. Heard
// once, for every client: no client is held on to for it. Each lets go of
// what was the last person's when it next looks.
let person = 0
onPersonChanged(() => {
	person++
})

/**
 * A task was changed: its due date maybe, which the answer goes by. An
 * answer about it that is on its way is about the task as it no longer
 * is, and is dropped.
 */
export function taskChanged(queries: QueryClient, task: number): void {
	const asking = askingOf.get(queries)
	asking?.same.delete(task)
	// Its rule may be another now, or give a next date: worth asking about again.
	asking?.givenUp.delete(task)
}

/**
 * Sets the asking up for a client. The first call does, the rest do
 * nothing: whatever reads schedules calls it, so no client is left
 * without.
 */
export function settleBehind(queries: QueryClient, held: Held): void {
	if (askingOf.has(queries)) {
		return
	}
	const state: Asking = {waiting: new Map(), same: new Set(), givenUp: new Set()}
	askingOf.set(queries, state)
	const {waiting} = state
	let mine = person
	/** Whether a round of asking is under way: there is one at a time. */
	let asking = false

	/** Lets go of what waited for the person before, once someone else is signed in. */
	function forNow(): void {
		if (mine !== person) {
			mine = person
			waiting.clear()
			state.same.clear()
			state.givenUp.clear()
		}
	}

	/** Counts a try for each task that still waits, and lets go of those that have had theirs. */
	function tried(tasks: number[]): void {
		for (const task of tasks) {
			const tries = waiting.get(task)
			if (tries === undefined) {
				continue
			}
			if (tries + 1 >= TRIES) {
				waiting.delete(task)
				state.givenUp.add(task)
			} else {
				waiting.set(task, tries + 1)
			}
		}
	}

	/**
	 * Asks until nothing waits. That one is under way is said, and unsaid,
	 * within it: where it ends, in the same breath, however it ends. A list
	 * that arrives right behind it finds that nothing is asking, and what
	 * it starts is not taken for ended by this one.
	 */
	async function rounds(): Promise<void> {
		asking = true
		try {
			for (;;) {
				forNow()
				if (!waiting.size) {
					return
				}
				// As many as one request takes: the rest wait for the next.
				const tasks = [...waiting.keys()].slice(0, held.most)
				state.same = new Set(tasks)
				const asker = person
				let now: Schedule[]
				try {
					now = await held.ask(tasks)
				} catch {
					// A try like any other, for the tasks that were asked about: a
					// request that keeps failing is given up, and a row and a panel
					// can do without the answer. Not when it failed for someone who
					// is gone: whoever is here now is still owed theirs.
					if (asker === person) {
						tried(tasks)
						// Not at once: whatever failed it (no network, a server
						// that is down) is likely still so.
						await new Promise(done => setTimeout(done, held.pause))
					}
					continue
				}
				// Asked for someone who is gone: the answer is nobody's here, and
				// the tasks that wait now are the next person's.
				if (asker !== person) {
					continue
				}
				// A task that was changed meanwhile is asked about again, as it is now.
				const answers = new Map(now.flatMap(each => each.task_id !== undefined && !unsettled(each) && state.same.has(each.task_id) ? [[each.task_id, each] as const] : []))
				// The server works out as many as it has the time for in one
				// request, and leaves the rest for the next: a round that settled
				// some is no try for the others. One that settled none is, so that
				// neither a rule the server never settles nor changes that keep
				// coming keep this asking.
				if (!answers.size) {
					tried(tasks)
					continue
				}
				answers.forEach((_answer, task) => waiting.delete(task))
				// Written once for all the answers. Only what was asked: not over a
				// repeat that was changed meanwhile. Whether a rule gives a next
				// date goes by where it counts from, too.
				notifyManager.batch(() => held.write([...answers.keys()], schedule => {
					const answer = schedule.task_id === undefined ? undefined : answers.get(schedule.task_id)
					return answer && schedule.rrule === answer.rrule && schedule.repeat_from === answer.repeat_from && unsettled(schedule)
						? {...schedule, rule_stalled: answer.rule_stalled}
						: schedule
				}))
			}
		} finally {
			asking = false
		}
	}

	queries.getQueryCache().subscribe(event => {
		// What was fetched, not what was written here (an answer of this, a change shown ahead).
		if (event.type !== 'updated' || event.action.type !== 'success' || event.action.manual) {
			return
		}
		forNow()
		for (const each of held.schedulesIn(event.query.queryKey, event.query.state.data)) {
			if (unsettled(each) && each.task_id !== undefined && !waiting.has(each.task_id) && !state.givenUp.has(each.task_id)) {
				waiting.set(each.task_id, 0)
			}
		}
		if (!asking && waiting.size) {
			void rounds()
		}
	})
}
