import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import {resetFolded} from '@/lists/folded'
import {list, server, standInDialogs, type Stored} from '@/lists/testServer'
import ListsPage from '@/pages/ListsPage.vue'

enableAutoUnmount(afterEach)

const page = {render: () => null}

async function lists(stored: Stored[]) {
	const sent = server({lists: stored})
	await startSession()
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{path: '/lists', name: 'lists', component: page}, {path: '/lists/:id', name: 'list', component: page}],
	})
	await router.push('/lists')
	const wrapper = mount(ListsPage, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient: new QueryClient({defaultOptions: {queries: {retry: false}}})}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent}
}

beforeEach(() => {
	standInDialogs()
	localStorage.clear()
	resetFolded()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
})

afterEach(() => vi.unstubAllGlobals())

describe('ListsPage', () => {
	const some = (): Stored[] => [
		list(2, 'Planning', 100),
		{...list(3, 'Christmas', 200), is_archived: true},
		{...list(4, 'Old work', 300), is_archived: true},
		{...list(5, 'Old clients', 100, 4), is_archived: true},
		{...list(6, 'Someone else\'s', 400, 0, 1), is_archived: true},
	]

	/** The archived lists as shown, each with what can be done with it. */
	function archived(wrapper: Awaited<ReturnType<typeof lists>>['wrapper']): string[] {
		return wrapper.findAll('[data-archived]').map(row => row.findAll('span, button').map(each => each.text()).join(' | '))
	}

	it('asks for the archived lists only when they are wanted', async () => {
		const {wrapper, sent} = await lists(some())
		const asked = () => sent.asked.filter(address => address.includes('is_archived=true')).length
		expect(asked()).toBe(0)
		expect(wrapper.find('[data-archived]').exists()).toBe(false)

		await wrapper.find('input[type="checkbox"]').setValue(true)
		await flushPromises()
		expect(asked()).toBe(1)
	})

	it('brings an archived list back, where the person may and the list isn\'t in an archived group', async () => {
		const {wrapper, sent} = await lists(some())
		await wrapper.find('input[type="checkbox"]').setValue(true)
		await flushPromises()

		expect(archived(wrapper)).toEqual([
			'Christmas | Bring back',
			'Old work | Bring back',
			// Comes back with its group, not before it.
			'Old clients | in “Old work”',
			// Not this person's to bring back.
			'Someone else\'s',
		])

		await wrapper.findAll('[data-archived]')[0]!.find('button').trigger('click')
		await flushPromises()
		expect(sent[0]).toMatchObject({method: 'PUT', path: '/projects/3', body: {title: 'Christmas', is_archived: false}})
		expect(sent[0]!.body).not.toHaveProperty('parent_project_id')
		await vi.waitFor(() => expect(archived(wrapper)).toHaveLength(3))
		expect(wrapper.findAll('li[data-list] a').map(each => each.text())).toEqual(['Planning', 'Christmas'])
	})
})
