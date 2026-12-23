import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import AppLayout from '@/layouts/AppLayout.vue'
import {server, taskList} from '@/tasks/testServer'

// The panel's code can't be loaded: an update took the file away.
vi.mock('@/components/tasks/TaskPanel.vue', () => {
	throw new Error('Failed to fetch dynamically imported module')
})

enableAutoUnmount(afterEach)

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
})

afterEach(() => vi.unstubAllGlobals())

describe('a task\'s panel whose code can\'t be loaded', () => {
	it('says so in the panel\'s place, with a way on, and closes', async () => {
		server({inbox: 1, lists: [taskList(1, 'Inbox')], tasks: [{id: 5, title: 'Water the plants', project_id: 1}]})
		await startSession()
		await flushPromises()
		const Screen = {template: '<i />'}
		const router = createRouter({history: createMemoryHistory(), routes: [
			...['today', 'inbox', 'calendar', 'lists', 'more', 'about', 'login'].map(name => ({path: `/${name}`, name, component: Screen})),
			{path: '/about/look', name: 'look', component: Screen},
			{path: '/lists/:id', name: 'list', component: Screen},
			{path: '/labels', name: 'labels', component: Screen},
			{path: '/calendar', name: 'calendar', component: Screen},
			{path: '/settings/calendar', name: 'calendar-settings', component: Screen},
			{path: '/settings', name: 'settings', component: Screen},
			{path: '/notifications', name: 'notifications', component: Screen},
			{path: '/filters/:id', name: 'filter', component: Screen},
			{path: '/tasks/:id', name: 'task', component: Screen, meta: {needsPerson: true}},
		]})
		await router.push('/tasks/5')
		const wrapper = mount(AppLayout, {
			global: {plugins: [router, [VueQueryPlugin, {queryClient: new QueryClient({defaultOptions: {queries: {retry: false}}})}]]},
			attachTo: document.body,
		})
		await flushPromises()
		await vi.dynamicImportSettled()
		await flushPromises()

		const failed = wrapper.find('[data-task-panel="failed"]')
		expect(failed.find('[role="alert"]').text()).toContain('The task couldn\'t be opened')
		expect(failed.find('a').attributes('href')).toBe('/classic/tasks/5')
		expect(failed.findAll('button').map(button => button.text())).toEqual(['Reload', 'Close'])
		expect(failed.find('[role="alert"]').text()).toContain('a part of Cria didn\'t load')
		await failed.findAll('button')[1]!.trigger('click')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/today')
		expect(wrapper.find('[data-task-panel]').exists()).toBe(false)
	})
})
