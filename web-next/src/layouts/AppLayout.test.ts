// @vitest-environment jsdom
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {defineComponent, h} from 'vue'
import {createMemoryHistory, createRouter, useRoute} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import AppLayout from '@/layouts/AppLayout.vue'
import {setNow} from '@/tasks/now'
import {server, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const home = (): World => ({
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'House')],
	tasks: [{id: 5, title: 'Water the plants', project_id: 2}, {id: 6, title: 'Feed the cat', project_id: 2}],
})

// A screen that says which it is, by the address it is shown for, and how often it was made.
let made = 0
const Screen = defineComponent({
	setup() {
		made++
		const route = useRoute()
		return () => h('p', {'data-screen': ''}, `${String(route.name)} ${route.fullPath}`)
	},
})

async function open(path: string) {
	server(home())
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes: [
		{path: '/today', name: 'today', component: Screen, meta: {needsPerson: true}},
		{path: '/inbox', name: 'inbox', component: Screen},
		{path: '/upcoming', name: 'upcoming', component: Screen},
		{path: '/calendar', name: 'calendar', component: Screen},
		{path: '/settings/calendar', name: 'calendar-settings', component: Screen},
		{path: '/settings', name: 'settings', component: Screen},
		{path: '/notifications', name: 'notifications', component: Screen},
		{path: '/lists', name: 'lists', component: Screen},
		{path: '/lists/:id', name: 'list', component: Screen},
		{path: '/labels', name: 'labels', component: Screen},
		{path: '/filters/:id', name: 'filter', component: Screen},
		{path: '/tasks/:id', name: 'task', component: Screen, meta: {needsPerson: true}},
		{path: '/more', name: 'more', component: Screen},
		{path: '/about', name: 'about', component: Screen},
		{path: '/about/look', name: 'look', component: Screen},
		{path: '/login', name: 'login', component: Screen},
	]})
	await router.push(path)
	made = 0
	const wrapper = mount(AppLayout, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient: new QueryClient({defaultOptions: {queries: {retry: false}}})}]]},
		attachTo: document.body,
	})
	await flushPromises()
	const settled = async () => {
		// The panel is loaded when it is first wanted.
		await vi.dynamicImportSettled()
		await flushPromises()
	}
	await settled()
	return {wrapper, router, settled}
}

const screen = (wrapper: ReturnType<typeof mount>) => wrapper.find('main [data-screen]').text()
const panelTitle = (wrapper: ReturnType<typeof mount>) => (wrapper.find('[data-task-panel] textarea').element as HTMLTextAreaElement).value

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
	setNow(new Date('2026-12-18T18:00:00Z'))
})

afterEach(() => vi.unstubAllGlobals())

describe('a task\'s panel in the layout', () => {
	it('opens beside the screen it was opened from, which stays as it is', async () => {
		const {wrapper, router, settled} = await open('/lists/2?sort=due')
		expect(wrapper.find('[data-task-panel]').exists()).toBe(false)
		await router.push('/tasks/5')
		await settled()
		expect(panelTitle(wrapper)).toBe('Water the plants')
		expect(screen(wrapper)).toBe('list /lists/2?sort=due')
		// The screen wasn't made anew: what was loaded and scrolled to in it is still there.
		expect(made).toBe(1)
	})

	it('leaves the navigation on the screen that shows', async () => {
		const {wrapper, router, settled} = await open('/upcoming')
		const marked = () => wrapper.findAll('nav a').filter(link => link.classes().includes('bg-primary-soft')).map(link => link.text())
		expect(marked()).toEqual(['Upcoming'])
		await router.push('/tasks/5')
		await settled()
		expect(marked()).toEqual(['Upcoming'])
	})

	it('goes back to that screen when it is closed', async () => {
		const {wrapper, router, settled} = await open('/lists/2')
		await router.push('/tasks/5')
		await settled()
		await wrapper.find('[data-task-panel] [data-close]').trigger('click')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/lists/2')
		expect(wrapper.find('[data-task-panel]').exists()).toBe(false)
		expect(made).toBe(1)
	})

	it('shows another task in place of the first, over the same screen', async () => {
		const {wrapper, router, settled} = await open('/lists/2')
		await router.push('/tasks/5')
		await settled()
		await router.push('/tasks/6')
		await settled()
		expect(panelTitle(wrapper)).toBe('Feed the cat')
		expect(screen(wrapper)).toBe('list /lists/2')
		await wrapper.find('[data-task-panel] [data-close]').trigger('click')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/lists/2')
	})

	it('leaves a screen that needs no account as it is while the account isn\'t loaded, and shows no panel yet', async () => {
		const {wrapper, router, settled} = await open('/lists')
		resetSession()
		await router.push('/tasks/5')
		await settled()
		expect(screen(wrapper)).toBe('lists /lists')
		expect(wrapper.find('[data-task-panel]').exists()).toBe(false)
	})

	it('says so in the panel\'s place when the account can\'t be loaded, with a way to try again', async () => {
		const {wrapper, router, settled} = await open('/lists')
		// The session is there, the account's answer isn't.
		resetSession()
		localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
		vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', {status: 500, headers: {'Content-Type': 'application/json'}})))
		await startSession()
		await flushPromises()
		await router.push('/tasks/5')
		await settled()
		expect(screen(wrapper)).toBe('lists /lists')
		const failed = wrapper.find('[data-task-panel="failed"]')
		expect(failed.find('[role="alert"]').text()).toBe('Your account couldn\'t be loaded. Check your connection and try again.')
		expect(failed.findAll('button').map(button => button.text())).toEqual(['Try again', 'Close'])
	})

	it('opened by its address alone is over Today, and closes to it', async () => {
		const {wrapper, router} = await open('/tasks/5')
		expect(panelTitle(wrapper)).toBe('Water the plants')
		expect(screen(wrapper)).toBe('task /tasks/5')
		expect(wrapper.findAll('nav a[aria-current="page"]').map(link => link.text())).toEqual(['Today', 'Today'])
		await wrapper.find('[data-task-panel] [data-close]').trigger('click')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/today')
	})

	it('is gone when the address is another screen\'s', async () => {
		const {wrapper, router, settled} = await open('/lists/2')
		await router.push('/tasks/5')
		await settled()
		await router.push('/upcoming')
		await flushPromises()
		expect(wrapper.find('[data-task-panel]').exists()).toBe(false)
		expect(screen(wrapper)).toBe('upcoming /upcoming')
	})
})
