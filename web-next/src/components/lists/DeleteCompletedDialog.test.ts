// @vitest-environment jsdom
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {setupClient} from '@/client/http'
import {oneKey, TASKS} from '@/client/queries/keys'
import {json, problem} from '@/client/testAnswers'
import DeleteCompletedDialog from '@/components/lists/DeleteCompletedDialog.vue'
import {useToasts} from '@/components/ui/toasts'
import {standInDialogs} from '@/lists/testServer'
import type {List} from '@/lists/tree'

enableAutoUnmount(afterEach)

const house = {id: 7, title: 'House'} as List

/** A server whose list 7 has so many completed tasks, and deletes `atOnce` of them in a round. */
function server(has: number, atOnce: number, fails: (round: number) => boolean = () => false, countFails: (rounds: number) => boolean = () => false) {
	/** `stuckAt`: with so many left, a round deletes none. */
	const state = {left: has, rounds: 0, asked: [] as string[], stuckAt: -1}
	vi.stubGlobal('fetch', vi.fn(async (input: Request) => {
		const path = new URL(input.url).pathname.replace('/api/v2', '')
		state.asked.push(`${input.method} ${path}`)
		if (path !== '/projects/7/completed-tasks') {
			return problem(404, 'Not found')
		}
		if (input.method === 'GET') {
			if (countFails(state.rounds)) {
				return problem(500, 'Internal server error')
			}
			return json({count: state.left})
		}
		state.rounds++
		if (fails(state.rounds)) {
			return problem(500, 'Internal server error')
		}
		const deleted = state.left === state.stuckAt ? 0 : Math.min(atOnce, state.left)
		state.left -= deleted
		return json({deleted, left: state.left})
	}))
	return state
}

async function dialog(queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})) {
	const wrapper = mount(DeleteCompletedDialog, {
		props: {list: house, open: true},
		global: {plugins: [[VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return wrapper
}

beforeEach(() => {
	setupClient()
	standInDialogs()
	const {toasts, dismiss} = useToasts()
	toasts.value.forEach(toast => dismiss(toast.id))
})

afterEach(() => vi.unstubAllGlobals())

describe('deleting a list\'s completed tasks', () => {
	it('says how many tasks are about to be deleted, before anything is', async () => {
		const state = server(18540, 100)
		const wrapper = await dialog()

		expect(wrapper.find('[data-completed-count]').text()).toContain('18,540 completed tasks are about to be deleted')
		expect(wrapper.find('[data-completed-delete]').text()).toBe('Delete 18,540 completed tasks')
		expect(state.asked).toEqual(['GET /projects/7/completed-tasks'])
		expect(state.left).toBe(18540)
	})

	it('says so of one task as of one', async () => {
		server(1, 100)
		const wrapper = await dialog()
		expect(wrapper.find('[data-completed-count]').text()).toContain('1 completed task is about to be deleted')
	})

	it('has nothing to delete where the list has no completed tasks', async () => {
		server(0, 100)
		const wrapper = await dialog()
		expect(wrapper.text()).toContain('This list has no completed tasks.')
		expect(wrapper.find('[data-completed-delete]').exists()).toBe(false)
	})

	it('deletes round after round until none is left, then says how many went, and asks for the tasks again', async () => {
		const state = server(250, 100)
		const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
		// Tasks that are held by themselves: a completed one of this list, an open one, and a completed one of another list.
		queryClient.setQueryData(oneKey(1), {task: {id: 1, project_id: 7, done: true}})
		queryClient.setQueryData(oneKey(2), {task: {id: 2, project_id: 7, done: false}})
		queryClient.setQueryData(oneKey(3), {task: {id: 3, project_id: 8, done: true}})
		const again = vi.spyOn(queryClient, 'invalidateQueries')
		const wrapper = await dialog(queryClient)

		await wrapper.find('[data-completed-delete]').trigger('click')
		await flushPromises()

		expect([1, 2, 3].map(id => queryClient.getQueryState(oneKey(id))?.isInvalidated)).toEqual([true, false, false])
		expect(state.rounds).toBe(3)
		expect(state.left).toBe(0)
		expect(wrapper.props('open')).toBe(true)
		expect(wrapper.emitted('update:open')).toEqual([[false]])
		expect(useToasts().toasts.value.map(toast => toast.text)).toEqual(['250 completed tasks of “House” are in the trash.'])
		expect(again).toHaveBeenCalledWith({queryKey: TASKS})
	})

	it('says what was deleted when a round fails, and counts what is left', async () => {
		const state = server(250, 100, round => round === 2)
		const wrapper = await dialog()

		await wrapper.find('[data-completed-delete]').trigger('click')
		await flushPromises()

		expect(state.left).toBe(150)
		expect(wrapper.find('[role="alert"]').text()).toContain('100 completed tasks were deleted before that.')
		expect(wrapper.find('[data-completed-count]').text()).toContain('150 completed tasks are about to be deleted')
		expect(wrapper.emitted('update:open')).toBeUndefined()
	})

	it('stays open and counts again when a round deletes nothing while tasks are left', async () => {
		// The server deletes a hundred, then none of the fifty that are left.
		const state = server(150, 100)
		const wrapper = await dialog()
		state.stuckAt = 50

		await wrapper.find('[data-completed-delete]').trigger('click')
		await flushPromises()

		expect(state.rounds).toBe(2)
		expect(wrapper.emitted('update:open')).toBeUndefined()
		expect(wrapper.find('[role="alert"]').text()).toContain('100 completed tasks were deleted. Some tasks changed meanwhile')
		expect(wrapper.find('[data-completed-count]').text()).toContain('50 completed tasks are about to be deleted')
		expect(useToasts().toasts.value).toEqual([])
	})

	it('still says what was deleted when the tasks can\'t be counted after a round failed', async () => {
		// Once a round has run, the count fails too.
		server(250, 100, round => round === 2, rounds => rounds > 0)
		const wrapper = await dialog()

		await wrapper.find('[data-completed-delete]').trigger('click')
		await flushPromises()

		const said = wrapper.find('[role="alert"]').text()
		expect(said).toContain('100 completed tasks were deleted before that.')
		// And what went wrong with the count, after it.
		expect(said).toMatch(/deleted before that\. \S/)
	})

	it('says so when the tasks can\'t be counted', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => problem(500, 'Internal server error')))
		const wrapper = await dialog()
		expect(wrapper.find('[role="alert"]').exists()).toBe(true)
		expect(wrapper.find('[data-completed-delete]').exists()).toBe(false)
	})
})
