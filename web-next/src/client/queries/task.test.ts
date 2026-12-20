import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {defineComponent, h} from 'vue'
import {setupClient} from '@/client/http'
import {resetSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import {type Fields, useChangeTask} from '@/client/queries/task'
import {eventKey, oneKey} from '@/client/queries/keys'
import {type One} from '@/client/queries/tasks'
import {server, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const world = (): World => ({
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'House')],
	tasks: [{id: 5, title: 'Water the plants', project_id: 2}],
	labels: [{id: 7, title: 'Errands'}],
})

// What is held of tasks: the task's list, another list, Today, and the task by itself.
const HOUSE = ['tasks', 'list', 2, 'open', 'manual', 102]
const INBOX = ['tasks', 'list', 1, 'open', 'manual', 101]
const TODAY = ['tasks', 'due', 'on', '2026-12-18', 'UTC']

function setup(refuses?: World['refuses']) {
	const sent = server({...world(), refuses})
	const queries = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const page = (tasks: {id: number, title: string, project_id: number}[]) => ({pages: [{tasks, schedules: [], page: 1, pages: 1}], pageParams: [1]})
	queries.setQueryData(HOUSE, page([{id: 5, title: 'Water the plants', project_id: 2}]))
	queries.setQueryData(INBOX, page([]))
	queries.setQueryData(TODAY, page([]))
	queries.setQueryData<One>(oneKey(5), {task: {id: 5, title: 'Water the plants', project_id: 2}, schedule: {task_id: 5}, may: 2})
	let changes!: ReturnType<typeof useChangeTask>
	mount(defineComponent({
		setup() {
			changes = useChangeTask()
			return () => h('i')
		},
	}), {global: {plugins: [[VueQueryPlugin, {queryClient: queries}]]}})
	/** Which of what is held is to be asked for again. */
	const stale = () => [['house', HOUSE], ['inbox', INBOX], ['today', TODAY], ['task', oneKey(5)]]
		.filter(([, key]) => queries.getQueryState(key as unknown[])?.isInvalidated)
		.map(([name]) => name)
	return {sent, queries, changes, stale}
}

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
})

afterEach(() => vi.unstubAllGlobals())

describe('what is asked for again after a change to a task', () => {
	it('is its event in the calendar after a change that shows there, and not after its notes', async () => {
		for (const [change, asked] of [
			[(changes: ReturnType<typeof useChangeTask>) => changes.set(5, {description: '<p>The fern too</p>'}), false],
			[(changes: ReturnType<typeof useChangeTask>) => changes.set(5, {priority: 3}), false],
			[(changes: ReturnType<typeof useChangeTask>) => changes.set(5, {title: 'Water the fern'}), true],
			[(changes: ReturnType<typeof useChangeTask>) => changes.set(5, {due_date: '2026-12-18T15:00:00Z'}, {has_time: true, timezone: 'UTC'}), true],
		] as const) {
			const {changes, queries} = setup()
			queries.setQueryData(eventKey(5), {state: 'synced'})
			await change(changes)
			await flushPromises()
			expect(queries.getQueryState(eventKey(5))?.isInvalidated).toBe(asked)
		}
	})

	it('is nothing for its notes, which are saved at every pause, unless the server refuses them', async () => {
		const {changes, stale} = setup()
		await changes.set(5, {description: '<p>The fern too</p>'})
		await flushPromises()
		expect(stale()).toEqual([])

		const refused = setup(() => true)
		await expect(refused.changes.set(5, {description: '<p>The fern too</p>'})).rejects.toThrow()
		await flushPromises()
		expect(refused.stale()).toContain('task')
	})

	it('is still the task when its notes are saved after another change that was on its way', async () => {
		const {changes, stale} = setup()
		// The title is on its way when the notes are saved: the notes end last, and ask for nothing themselves.
		await Promise.all([changes.set(5, {title: 'Water the fern'}), changes.set(5, {description: '<p>The fern too</p>'})])
		await flushPromises()
		expect(stale()).toEqual(['house', 'task'])
	})

	it('is still the task when a copy is made after another change that was on its way', async () => {
		const {changes, stale} = setup()
		await Promise.all([changes.set(5, {title: 'Water the fern'}), changes.duplicate(5)])
		await flushPromises()
		expect(stale()).toContain('task')
	})

	it('is not the task when it goes to the trash after another change that was on its way', async () => {
		const {changes, stale} = setup()
		await Promise.all([changes.set(5, {title: 'Water the fern'}), changes.remove(5)])
		await flushPromises()
		expect(stale()).toEqual(['house', 'inbox', 'today'])
	})

	it('is the task after its notes when a reading of it was given up for them', async () => {
		const {changes, stale, queries} = setup()
		// The task is being read (it came back into view, or an earlier change asked) when the notes are saved.
		vi.spyOn(queries, 'isFetching').mockImplementation(filter => (filter as {queryKey?: readonly unknown[]} | undefined)?.queryKey?.[0] === 'task' ? 1 : 0)
		await changes.set(5, {description: '<p>The fern too</p>'})
		await flushPromises()
		expect(stale()).toEqual(['task'])
	})

	it('leaves a list that is loading to load when only the notes are saved', async () => {
		const {changes, queries} = setup()
		vi.spyOn(queries, 'isFetching').mockReturnValue(1)
		const givenUp = vi.spyOn(queries, 'cancelQueries')
		const keys = () => givenUp.mock.calls.map(([filter]) => filter?.queryKey)
		await changes.set(5, {description: '<p>The fern too</p>'})
		expect(keys()).toEqual([oneKey(5)])
		givenUp.mockClear()
		await changes.set(5, {title: 'Water the fern'})
		expect(keys()).toEqual([oneKey(5), ['tasks']])
	})

	it('is the task alone for a label, who has it, or a reminder: no list orders tasks by those', async () => {
		const {changes, stale, queries} = setup()
		const asked = vi.spyOn(queries, 'invalidateQueries')
		await changes.set(5, {reminders: []})
		// Once, not once for the task and once more for its lists.
		expect(asked.mock.calls.map(([filter]) => typeof filter === 'function' ? filter().queryKey : filter?.queryKey)).toEqual([oneKey(5)])
		await changes.label(5, {id: 7, title: 'Errands'}, true)
		await changes.person(5, {id: 1, username: 'robin'}, true)
		await changes.set(5, {reminders: []})
		await flushPromises()
		expect(stale()).toEqual(['task'])
	})

	it('is the task\'s list too for its title or priority: a list can be sorted by those', async () => {
		const {changes, stale} = setup()
		await changes.set(5, {title: 'Water the fern'})
		await flushPromises()
		expect(stale()).toEqual(['house', 'task'])
	})

	it('is every list, and not the task, for the trash: the task would only be said to be there', async () => {
		const {changes, stale} = setup()
		await changes.remove(5)
		await flushPromises()
		expect(stale()).toEqual(['house', 'inbox', 'today'])
	})

	it('is every list for its dates and its list: those say which screens it is on', async () => {
		for (const change of [
			(changes: ReturnType<typeof useChangeTask>) => changes.set(5, {due_date: '2026-12-18T00:00:00Z'}, {has_time: false, timezone: 'UTC'}),
			(changes: ReturnType<typeof useChangeTask>) => changes.set(5, {project_id: 1}),
		]) {
			const {changes, stale} = setup()
			await change(changes)
			await flushPromises()
			expect(stale()).toEqual(['house', 'inbox', 'today', 'task'])
		}
	})

	it('is every list when the server refuses the change: it was shown in each that has the task', async () => {
		const {changes, stale, queries} = setup(() => true)
		await expect(changes.set(5, {description: '<p>The fern too</p>'})).rejects.toThrow('Forbidden')
		await flushPromises()
		expect(stale()).toEqual(['house', 'inbox', 'today', 'task'])
		// Shown ahead of the answer, and still there until the lists are back.
		expect(queries.getQueryData<{pages: {tasks: {description?: string}[]}[]}>(HOUSE)!.pages[0]!.tasks[0]!.description).toBe('<p>The fern too</p>')
	})

	it('shows the change in the list at once, without asking', async () => {
		const {changes, queries} = setup()
		await changes.set(5, {description: '<p>The fern too</p>'})
		expect(queries.getQueryData<{pages: {tasks: {description?: string}[]}[]}>(HOUSE)!.pages[0]!.tasks[0]!.description).toBe('<p>The fern too</p>')
	})

	it('doesn\'t type-check a field that isn\'t the task\'s kind', () => {
		// @ts-expect-error a title is text, with a date beside it or not
		const wrong: Fields = {title: 42, due_date: null}
		expect(wrong).toBeDefined()
	})
})
