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
import {rereadSidebarWidth, SIDEBAR_DEFAULT, SIDEBAR_KEY, SIDEBAR_MIN, SIDEBAR_STEP} from '@/layouts/sidebarWidth'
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

async function open(path: string, world: World = home()) {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes: [
		{path: '/today', name: 'today', component: Screen, meta: {needsPerson: true}},
		{path: '/inbox', name: 'inbox', component: Screen},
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
	return {wrapper, router, settled, sent}
}

const screen = (wrapper: ReturnType<typeof mount>) => wrapper.find('main [data-screen]').text()
const panelTitle = (wrapper: ReturnType<typeof mount>) => (wrapper.find('[data-task-panel] textarea').element as HTMLTextAreaElement).value

beforeEach(() => {
	localStorage.clear()
	rereadSidebarWidth()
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
		const {wrapper, router, settled} = await open('/calendar')
		const marked = () => wrapper.findAll('nav a').filter(link => link.classes().includes('bg-primary-soft')).map(link => link.text())
		expect(marked()).toEqual(['Calendar'])
		await router.push('/tasks/5')
		await settled()
		expect(marked()).toEqual(['Calendar'])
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
		await router.push('/calendar')
		await flushPromises()
		expect(wrapper.find('[data-task-panel]').exists()).toBe(false)
		expect(screen(wrapper)).toBe('calendar /calendar')
	})
})

describe('asking from every screen', () => {
	beforeEach(() => {
		// happy-dom has no modal dialogs.
		HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
			this.setAttribute('open', '')
		}
		HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
			this.removeAttribute('open')
		}
	})

	const answering = (): World => ({...home(), ai: {ready: true, answers: () => ({answer: 'One thing is left in House.', tasks: [{id: 5, title: 'Water the plants', list_id: 2, list: 'House', done: false}]})}})
	const asked = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('dialog[open]').filter(dialog => dialog.find('h2').text() === 'Ask')
	const press = async (key: string, at: Element = document.body) => {
		at.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, cancelable: true}))
		await flushPromises()
	}

	it('has no button and no key where the server has no language model that answers', async () => {
		for (const world of [home(), {...home(), ai: {ready: false}}]) {
			const {wrapper} = await open('/lists/2', world)
			expect(wrapper.find('[data-ask-open]').exists()).toBe(false)
			// The round button is the one that adds, alone.
			expect(wrapper.find('[data-quick-add]').exists()).toBe(true)
			await press('a')
			expect(asked(wrapper)).toHaveLength(0)
			wrapper.unmount()
			resetSession()
		}
	})

	it('opens over the screen that shows: from the sidebar, and from the half of the round button that asks', async () => {
		const {wrapper, router} = await open('/lists/2', answering())
		const buttons = wrapper.findAll('[data-ask-open]')
		expect(buttons.map(button => button.text() || button.attributes('aria-label'))).toEqual(['Ask', 'Ask about your tasks'])
		for (const button of buttons) {
			await button.trigger('click')
			await flushPromises()
			expect(asked(wrapper)).toHaveLength(1)
			expect(asked(wrapper)[0]!.find('form input').attributes('aria-label')).toBe('A question about your tasks')
			expect(screen(wrapper)).toBe('list /lists/2')
			expect(router.currentRoute.value.fullPath).toBe('/lists/2')
			await asked(wrapper)[0]!.find('button[aria-label="Close"]').trigger('click')
			await flushPromises()
			expect(asked(wrapper)).toHaveLength(0)
		}
		// The other half still adds.
		await wrapper.find('[data-quick-add]').trigger('click')
		await flushPromises()
		expect(wrapper.find('dialog[open] h2').text()).toBe('Add a task')
	})

	it('opens with A, but not from a place that is typed in', async () => {
		const {wrapper} = await open('/lists/2', answering())
		const field = document.createElement('input')
		document.body.append(field)
		await press('a', field)
		field.remove()
		expect(asked(wrapper)).toHaveLength(0)
		await press('A')
		expect(asked(wrapper)).toHaveLength(1)
	})

	it('keeps the answer while one of its tasks is looked at', async () => {
		const {wrapper, router, settled, sent} = await open('/lists/2', answering())
		await press('a')
		const dialog = asked(wrapper)[0]!
		await dialog.find('form input').setValue('What is left in House?')
		await dialog.find('form').trigger('submit')
		await flushPromises()
		expect(sent.filter(each => each.path === '/ai/ask')).toHaveLength(1)
		expect(dialog.find('[data-ask="answer"]').text()).toBe('One thing is left in House.')

		// A click that opens the task elsewhere (a new tab) leaves the dialog where it is.
		await dialog.find('[data-ask-task="5"] a').trigger('click', {ctrlKey: true})
		await settled()
		expect(asked(wrapper)).toHaveLength(1)
		expect(router.currentRoute.value.fullPath).toBe('/lists/2')

		await dialog.find('[data-ask-task="5"] a').trigger('click')
		await settled()
		// The task's panel is part of the page, which is out of reach under a dialog: the dialog steps aside.
		expect(panelTitle(wrapper)).toBe('Water the plants')
		expect(asked(wrapper)).toHaveLength(0)
		await wrapper.find('[data-task-panel] [data-close]').trigger('click')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/lists/2')
		expect(asked(wrapper)[0]!.find('[data-ask="answer"]').text()).toBe('One thing is left in House.')

		// Asked for while it had stepped aside, it is back with what it has.
		await asked(wrapper)[0]!.find('[data-ask-task="5"] a').trigger('click')
		await settled()
		expect(asked(wrapper)).toHaveLength(0)
		await wrapper.find('[data-ask-open]').trigger('click')
		await flushPromises()
		expect(asked(wrapper)[0]!.find('[data-ask="answer"]').text()).toBe('One thing is left in House.')
		// And closed by the person, it stays closed when the task is.
		await asked(wrapper)[0]!.find('button[aria-label="Close"]').trigger('click')
		await wrapper.find('[data-task-panel] [data-close]').trigger('click')
		await flushPromises()
		expect(asked(wrapper)).toHaveLength(0)
	})

	it('steps aside for a task of the answer also when it was opened over a task, that one or another', async () => {
		const {wrapper, router, settled} = await open('/tasks/6', answering())
		await press('a')
		await asked(wrapper)[0]!.find('form input').setValue('What is left in House?')
		await asked(wrapper)[0]!.find('form').trigger('submit')
		await flushPromises()
		// Another task than the one that shows.
		await asked(wrapper)[0]!.find('[data-ask-task="5"] a').trigger('click')
		await settled()
		expect(asked(wrapper)).toHaveLength(0)
		expect(panelTitle(wrapper)).toBe('Water the plants')
		// And the one that shows: the address stays as it is.
		await wrapper.find('[data-ask-open]').trigger('click')
		await flushPromises()
		await asked(wrapper)[0]!.find('[data-ask-task="5"] a').trigger('click')
		await settled()
		expect(router.currentRoute.value.fullPath).toBe('/tasks/5')
		expect(asked(wrapper)).toHaveLength(0)
		await wrapper.find('[data-task-panel] [data-close]').trigger('click')
		await flushPromises()
		expect(asked(wrapper)[0]!.find('[data-ask="answer"]').text()).toBe('One thing is left in House.')
	})

	it('gives up what it has when it is closed', async () => {
		const {wrapper} = await open('/lists/2', answering())
		await press('a')
		await asked(wrapper)[0]!.find('form input').setValue('What is left in House?')
		await asked(wrapper)[0]!.find('form').trigger('submit')
		await flushPromises()
		await asked(wrapper)[0]!.find('button[aria-label="Close"]').trigger('click')
		await flushPromises()
		await press('a')
		expect(asked(wrapper)[0]!.find('[data-ask="reply"]').exists()).toBe(false)
	})
})

describe('the sidebar\'s edge', () => {
	const sidebarWidth = (wrapper: ReturnType<typeof mount>) => (wrapper.find('nav#sidebar').element as HTMLElement).style.width

	it('makes the sidebar as wide as it is dragged, and keeps that when it is let go', async () => {
		const {wrapper} = await open('/today')
		const edge = wrapper.find('[data-sidebar-edge]')
		expect(sidebarWidth(wrapper)).toBe(`${SIDEBAR_DEFAULT}px`)
		expect(edge.attributes('aria-valuenow')).toBe(String(SIDEBAR_DEFAULT))

		// jsdom lays nothing out: the edge is at 0, so the sidebar starts 240 to its left.
		await edge.trigger('pointerdown', {button: 0, clientX: 0})
		await edge.trigger('pointermove', {buttons: 1, clientX: 60})
		expect(sidebarWidth(wrapper)).toBe('300px')
		expect(localStorage.getItem(SIDEBAR_KEY)).toBeNull()

		await edge.trigger('pointerup')
		expect(localStorage.getItem(SIDEBAR_KEY)).toBe('300')
		// Let go, it follows the pointer no more.
		await edge.trigger('pointermove', {buttons: 1, clientX: 200})
		expect(sidebarWidth(wrapper)).toBe('300px')

		// Let go where the edge didn't hear of it: the next move ends the drag, and keeps where it was.
		await edge.trigger('pointerdown', {button: 0, clientX: 0})
		await edge.trigger('pointermove', {buttons: 1, clientX: 20})
		expect(sidebarWidth(wrapper)).toBe('320px')
		await edge.trigger('pointermove', {buttons: 0, clientX: 150})
		expect(sidebarWidth(wrapper)).toBe('320px')
		expect(localStorage.getItem(SIDEBAR_KEY)).toBe('320')
		await edge.trigger('pointermove', {buttons: 1, clientX: 150})
		expect(sidebarWidth(wrapper)).toBe('320px')
	})

	it('keeps nothing for a press on the edge that moves nowhere', async () => {
		localStorage.setItem(SIDEBAR_KEY, '460')
		const inner = window.innerWidth
		Object.defineProperty(window, 'innerWidth', {value: 800, configurable: true})
		try {
			rereadSidebarWidth()
			const {wrapper} = await open('/today')
			const edge = wrapper.find('[data-sidebar-edge]')
			// The window has room for 400 of the 460 that were kept.
			expect(sidebarWidth(wrapper)).toBe('400px')

			await edge.trigger('pointerdown', {button: 0, clientX: 0})
			await edge.trigger('pointerup')
			expect(localStorage.getItem(SIDEBAR_KEY)).toBe('460')
		} finally {
			Object.defineProperty(window, 'innerWidth', {value: inner, configurable: true})
		}
	})

	it('moves with the arrow keys, within its limits, and a double click gives the usual width back', async () => {
		const {wrapper} = await open('/today')
		const edge = wrapper.find('[data-sidebar-edge]')

		await edge.trigger('keydown', {key: 'ArrowRight'})
		expect(sidebarWidth(wrapper)).toBe(`${SIDEBAR_DEFAULT + SIDEBAR_STEP}px`)
		expect(localStorage.getItem(SIDEBAR_KEY)).toBe(String(SIDEBAR_DEFAULT + SIDEBAR_STEP))

		// The browser's own keys are left to it.
		await edge.trigger('keydown', {key: 'ArrowLeft', altKey: true})
		await edge.trigger('keydown', {key: 'End', ctrlKey: true})
		await edge.trigger('keydown', {key: 'Home', metaKey: true})
		expect(sidebarWidth(wrapper)).toBe(`${SIDEBAR_DEFAULT + SIDEBAR_STEP}px`)

		await edge.trigger('keydown', {key: 'Home'})
		expect(sidebarWidth(wrapper)).toBe(`${SIDEBAR_MIN}px`)
		await edge.trigger('keydown', {key: 'ArrowLeft'})
		expect(sidebarWidth(wrapper)).toBe(`${SIDEBAR_MIN}px`)

		await edge.trigger('dblclick')
		expect(sidebarWidth(wrapper)).toBe(`${SIDEBAR_DEFAULT}px`)
		expect(localStorage.getItem(SIDEBAR_KEY)).toBeNull()
	})
})
