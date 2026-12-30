import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import {openOutsideWith} from '@/app/outside'
import {SERVER_KEY} from '@/app/server'
import CalendarSettingsPage from '@/pages/CalendarSettingsPage.vue'
import {server, taskList} from '@/tasks/testServer'

// The Google Calendar page as the Android app shows it.
vi.mock('@/app/mode', () => ({IN_APP: true}))

enableAutoUnmount(afterEach)

const SERVER = 'https://cria.example.com'

beforeEach(() => {
	localStorage.clear()
	sessionStorage.clear()
	localStorage.setItem(SERVER_KEY, SERVER)
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
	resetSession()
	setupClient()
})

afterEach(() => {
	openOutsideWith(address => window.location.assign(address))
	vi.restoreAllMocks()
	// The stand-in server is a stubbed fetch.
	vi.unstubAllGlobals()
})

async function open() {
	const sent = server({inbox: 1, lists: [taskList(1, 'Inbox')], tasks: [], google: {calendars: []}})
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes: [
		{path: '/settings/calendar', name: 'calendar-settings', component: CalendarSettingsPage},
		// The page links there.
		{path: '/calendar', name: 'calendar', component: {template: '<div />'}},
	]})
	await router.push('/settings/calendar?from=app')
	const wrapper = mount(CalendarSettingsPage, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient: new QueryClient({defaultOptions: {queries: {retry: false}}})}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent}
}

describe('the Google Calendar page in the Android app', () => {
	it('links on the server\'s site, and begins no linking itself', async () => {
		const opened: string[] = []
		openOutsideWith(address => opened.push(address))
		const {wrapper, sent} = await open()
		sent.length = 0
		sent.asked.length = 0
		await wrapper.find('[data-link]').trigger('click')
		await flushPromises()
		expect(opened).toEqual([`${SERVER}/settings/calendar?from=app`])
		expect(sent).toEqual([])
		expect(sent.asked).toEqual([])
		// The way back is the server's page's to show, not the app's.
		expect(wrapper.find('[data-from-app]').exists()).toBe(false)
	})

	it('asks how the link stands when the person is back from linking, once', async () => {
		openOutsideWith(() => undefined)
		const {wrapper, sent} = await open()
		sent.asked.length = 0
		// Back in the app from anywhere else: nothing is asked.
		document.dispatchEvent(new Event('visibilitychange'))
		await flushPromises()
		expect(sent.asked).toEqual([])
		await wrapper.find('[data-link]').trigger('click')
		// Behind the browser the page is hidden, and asks nothing.
		const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
		document.dispatchEvent(new Event('visibilitychange'))
		await flushPromises()
		expect(sent.asked).toEqual([])
		visibility.mockReturnValue('visible')
		document.dispatchEvent(new Event('visibilitychange'))
		await flushPromises()
		expect(sent.asked).toEqual(['/google'])
		document.dispatchEvent(new Event('visibilitychange'))
		await flushPromises()
		expect(sent.asked).toEqual(['/google'])
	})
})
