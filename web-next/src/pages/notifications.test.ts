// @vitest-environment jsdom
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {type Component, defineComponent, h} from 'vue'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {fromNow, makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import {SUBSCRIPTIONS} from '@/client/queries/keys'
import {keepSubscribed, leavePush} from '@/client/queries/notifications'
import SignOutButton from '@/components/SignOutButton.vue'
import UnreadCount from '@/components/UnreadCount.vue'
import type {AppPush, AppTurnedOn, PushState} from '@/app/push'
import {NotTurnedOn, setAppDevice, setWantedBy, wantedBy} from '@/notifications/device'
import {useWorkerNews} from '@/notifications/news'
import {type Device, removeDevice, standInDevice} from '@/notifications/testDevice'
import NotificationSettingsPage from '@/pages/NotificationSettingsPage.vue'
import NotificationsPage from '@/pages/NotificationsPage.vue'
import {setNow} from '@/tasks/now'
import {STAND_IN_VAPID_KEY, server, type StoredNotification, type StoredPush, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const Screen = {render: () => h('p', 'a screen')}
const routes = [
	{path: '/today', name: 'today', component: Screen},
	{path: '/notifications', name: 'notifications', component: NotificationsPage},
	{path: '/settings/notifications', name: 'notification-settings', component: NotificationSettingsPage},
	{path: '/tasks/:id', name: 'task', component: Screen},
	{path: '/lists/:id', name: 'list', component: Screen},
	{path: '/login', name: 'login', component: Screen},
]

async function open(world: World, page: Component = NotificationsPage) {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes})
	await router.push('/notifications')
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const wrapper = mount(page, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent, router, queryClient}
}

const kim = {id: 2, username: 'kim'}
const plants = {id: 12, title: 'Water the plants'}
const three = (): StoredNotification[] => [
	{id: 3, name: 'task.comment', created: '2026-12-23T11:30:00Z', notification: {doer: kim, task: plants, comment: {comment: '<p>Twice a week</p>'}}},
	{id: 2, name: 'task.assigned', created: '2026-12-22T08:00:00Z', notification: {doer: kim, task: plants, assignee: {id: 1, username: 'robin'}}},
	{id: 1, name: 'task.deleted', created: '2026-12-01T08:00:00Z', read_at: '2026-12-02T08:00:00Z', notification: {doer: kim, task: {id: 9, title: 'Old'}}},
]

/** It is Wednesday 23 December 2026, noon in UTC. */
const home = (more: Partial<World> = {}): World => ({
	inbox: 1,
	lists: [taskList(1, 'Inbox')],
	tasks: [{id: 12, title: 'Water the plants', project_id: 1}],
	...more,
})

let device: Device | undefined

beforeEach(() => {
	localStorage.clear()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: fromNow(600)}))
	resetSession()
	setupClient()
	setNow(new Date('2026-12-23T12:00:00Z'))
	device = undefined
})

afterEach(() => {
	vi.unstubAllGlobals()
	removeDevice()
	setAppDevice(undefined)
	document.body.innerHTML = ''
})

describe('the notification list', () => {
	it('says what each is, newest first, with what is unread marked', async () => {
		const {wrapper} = await open(home({notifications: three()}))
		const rows = wrapper.findAll('[data-notification]')
		expect(rows.map(row => row.find('[data-text]').text())).toEqual([
			'Unread: kim commented on Water the plants',
			'Unread: kim assigned Water the plants to you',
			'kim deleted Old',
		])
		expect(rows.map(row => row.attributes('data-unread') !== undefined)).toEqual([true, true, false])
		expect(rows[0]?.text()).toContain('Twice a week')
		expect(rows[0]?.find('time').text()).toBe('Today, 11:30 AM')
		expect(rows[1]?.find('time').text()).toBe('Yesterday, 8:00 AM')
		// What is about a task leads to it; a deleted task leads nowhere.
		expect(rows[0]?.find('a[data-text]').attributes('href')).toBe('/tasks/12')
		expect(rows[2]?.find('a').exists()).toBe(false)
	})

	it('marks one as read by its button', async () => {
		const world = home({notifications: three()})
		const {wrapper, sent} = await open(world)
		await wrapper.find('[data-notification="3"] [data-read]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-notification="3"]').attributes('data-unread')).toBeUndefined()
		expect(sent).toEqual([{method: 'PUT', path: '/notifications/3', body: {read: true}}])
		expect(wrapper.find('[data-notification="3"] [data-read]').exists()).toBe(false)
		expect(wrapper.find('[data-notification="2"] [data-read]').exists()).toBe(true)
	})

	it('marks one as read when what it is about is opened', async () => {
		const {wrapper, sent, router} = await open(home({notifications: three()}))
		await wrapper.find('[data-notification="2"] a[data-text]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([{method: 'PUT', path: '/notifications/2', body: {read: true}}])
		expect(router.currentRoute.value.fullPath).toBe('/tasks/12')
	})

	it('marks all as read', async () => {
		const {wrapper, sent} = await open(home({notifications: three()}))
		await wrapper.find('[data-read-all]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([{method: 'POST', path: '/notifications', body: undefined}])
		expect(wrapper.findAll('[data-unread]')).toHaveLength(0)
		expect(wrapper.find('[data-read-all]').exists()).toBe(false)
	})

	it('shows it as unread again when the server refuses, and says so', async () => {
		const {wrapper} = await open(home({notifications: three(), refuses: () => true}))
		await wrapper.find('[data-notification="3"] [data-read]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-notification="3"]').attributes('data-unread')).toBeDefined()
		expect(wrapper.find('[role="alert"]').text()).toBe('Forbidden')
	})

	it('leaves a list that is paged further down where it is when a push comes, and asks for the count', async () => {
		device = standInDevice()
		const Both = {
			setup() {
				useWorkerNews()
				return () => [h(UnreadCount), h(NotificationsPage)]
			},
		}
		const world = home({notifications: three(), perPage: 2})
		const {wrapper, sent} = await open(world, Both)
		await wrapper.findAll('button').find(button => button.text() === 'Show more')?.trigger('click')
		await flushPromises()
		expect(wrapper.findAll('[data-notification]')).toHaveLength(3)
		const before = sent.asked.length
		world.notifications?.unshift({id: 4, name: 'task.reminder', created: '2026-12-23T11:59:00Z', notification: {task: plants}})
		device.say({type: 'cria.push', message: {type: 'task.reminder', title: 'Reminder'}})
		await flushPromises()
		expect(sent.asked.slice(before)).toEqual(['/notifications?page=1'])
		expect(wrapper.findAll('[data-notification]')).toHaveLength(3)
		expect(wrapper.find('[data-unread-count]').text()).toBe('2+2 or more unread')
	})

	it('puts back only what a refused change marked: one marked a moment later stays read', async () => {
		let release = () => {}
		const held = new Promise<void>(resolve => {
			release = resolve
		})
		const world = home({
			notifications: three(),
			holdsChange: path => path === '/notifications/3' ? held : undefined,
			refuses: path => path === '/notifications/3',
		})
		const {wrapper} = await open(world)
		await wrapper.find('[data-notification="3"] [data-read]').trigger('click')
		await flushPromises()
		await wrapper.find('[data-notification="2"] [data-read]').trigger('click')
		await flushPromises()
		expect(wrapper.findAll('[data-unread]')).toHaveLength(0)
		release()
		await flushPromises()
		expect(wrapper.find('[data-notification="3"]').attributes('data-unread')).toBeDefined()
		expect(wrapper.find('[data-notification="2"]').attributes('data-unread')).toBeUndefined()
	})

	it('says so when there are none', async () => {
		const {wrapper} = await open(home())
		expect(wrapper.find('[data-none]').text()).toContain('Nothing yet')
		expect(wrapper.find('[data-read-all]').exists()).toBe(false)
	})

	it('says so when they can\'t be loaded, and tries again', async () => {
		const world = home({notifications: three(), fails: path => path === '/notifications'})
		const {wrapper} = await open(world)
		expect(wrapper.find('[role="alert"]').text()).toContain('The server has a problem. Try again in a moment.')
		world.fails = undefined
		await wrapper.find('[role="alert"] button').trigger('click')
		await flushPromises()
		expect(wrapper.findAll('[data-notification]')).toHaveLength(3)
	})

	it('offers to mark all as read while more of the list isn\'t loaded, also when what shows is read', async () => {
		const read = three().map((each, at) => at < 2 ? {...each, read_at: '2026-12-23T12:00:00Z'} : {...each, read_at: undefined})
		const {wrapper} = await open(home({notifications: read, perPage: 2}))
		expect(wrapper.findAll('[data-unread]')).toHaveLength(0)
		expect(wrapper.find('[data-read-all]').exists()).toBe(true)
		// Once all are marked there is nothing left to offer it for.
		await wrapper.find('[data-read-all]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-read-all]').exists()).toBe(false)
	})

	it('asks only for the count again after marking, however far the list was paged', async () => {
		const {wrapper, sent} = await open(home({notifications: three(), perPage: 1}))
		for (let page = 0; page < 2; page++) {
			await wrapper.findAll('button').find(button => button.text() === 'Show more')?.trigger('click')
			await flushPromises()
		}
		expect(wrapper.findAll('[data-notification]')).toHaveLength(3)
		const before = sent.asked.length
		await wrapper.find('[data-notification="3"] [data-read]').trigger('click')
		await flushPromises()
		expect(sent.asked.slice(before)).toEqual(['/notifications/3'])
		expect(wrapper.findAll('[data-notification]')).toHaveLength(3)
		expect(wrapper.find('[data-notification="3"]').attributes('data-unread')).toBeUndefined()
	})

	it('asks for the first page once for the list and the count together, also on a push', async () => {
		device = standInDevice()
		const Both = {
			setup() {
				useWorkerNews()
				return () => [h(NotificationsPage), h(UnreadCount)]
			},
		}
		const {wrapper, sent} = await open(home({notifications: three()}), Both)
		const asked = () => sent.asked.filter(path => path.startsWith('/notifications')).length
		expect(wrapper.find('[data-unread-count]').text()).toBe('22 unread')
		expect(asked()).toBeLessThanOrEqual(2)
		const before = asked()
		device.say({type: 'cria.push', message: {type: 'task.reminder', title: 'Reminder'}})
		await flushPromises()
		expect(asked() - before).toBe(1)
	})

	it('loads the next page when asked', async () => {
		const {wrapper, sent} = await open(home({notifications: three(), perPage: 2}))
		expect(wrapper.findAll('[data-notification]')).toHaveLength(2)
		const more = wrapper.findAll('button').find(button => button.text() === 'Show more')
		await more?.trigger('click')
		await flushPromises()
		expect(wrapper.findAll('[data-notification]')).toHaveLength(3)
		expect(sent.asked.filter(path => path.startsWith('/notifications'))).toEqual(['/notifications?page=1', '/notifications?page=2'])
	})
})

describe('the count of what is unread', () => {
	it('shows how many, and nothing when all is read', async () => {
		const {wrapper, queryClient} = await open(home({notifications: three()}), UnreadCount)
		expect(wrapper.find('[data-unread-count]').text()).toBe('22 unread')
		queryClient.clear()
		const read = await open(home({notifications: three().map(each => ({...each, read_at: '2026-12-23T12:00:00Z'}))}), UnreadCount)
		expect(read.wrapper.find('[data-unread-count]').exists()).toBe(false)
	})

	it('says there may be more when the whole newest page is unread and it isn\'t the last', async () => {
		const {wrapper} = await open(home({notifications: three().map(each => ({...each, read_at: undefined})), perPage: 2}), UnreadCount)
		expect(wrapper.find('[data-unread-count]').text()).toBe('2+2 or more unread')
	})
})

const settings = (push?: StoredPush, more: Partial<World> = {}) => open(home({push, ...more}), NotificationSettingsPage)

describe('the notification settings', () => {
	it('say so when the server sends no pushes, and still offer the kinds', async () => {
		device = standInDevice()
		const {wrapper} = await settings()
		expect(wrapper.find('[data-unconfigured]').text()).toContain('This server isn\'t set up to send push notifications.')
		expect(wrapper.find('[data-turn-on]').exists()).toBe(false)
		expect(wrapper.findAll('[data-kind]')).toHaveLength(4)
	})

	it('say why not, where the site isn\'t served over https', async () => {
		const {wrapper} = await settings({})
		expect(wrapper.find('[data-insecure]').exists()).toBe(true)
		expect(wrapper.find('[data-turn-on]').exists()).toBe(false)
	})

	it('say why not, in a browser without push', async () => {
		vi.stubGlobal('isSecureContext', true)
		const {wrapper} = await settings({})
		expect(wrapper.find('[data-unsupported]').text()).toContain('add Cria to the Home Screen')
	})

	it('turn notifications on: the browser asks, subscribes with the server\'s key, and the server is told', async () => {
		device = standInDevice()
		const push: StoredPush = {}
		const {wrapper, sent} = await settings(push)
		expect(wrapper.find('[data-no-browsers]').exists()).toBe(true)
		expect(wrapper.find('[data-test]').exists()).toBe(false)
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(device.permission).toBe('granted')
		expect(device.subscription).toEqual({endpoint: 'https://push.example.com/send/1', key: STAND_IN_VAPID_KEY})
		expect(device.registered).toEqual(['/sw.js'])
		expect(sent).toEqual([{method: 'POST', path: '/push/subscriptions', body: {
			endpoint: 'https://push.example.com/send/1',
			keys: {p256dh: 'p256dh-of-the-browser', auth: 'auth-of-the-browser'},
			label: 'A browser',
		}}])
		expect(wantedBy()).toBe(1)
		expect(wrapper.find('[data-on]').text()).toBe('Notifications are on in this browser.')
		expect(wrapper.find('[data-turn-on]').exists()).toBe(false)
		expect(wrapper.find('[data-browser]').text()).toContain('A browser (this browser)')
	})

	it('leave the app as it was when the person says no, and say how to allow it later', async () => {
		device = standInDevice({answers: 'denied'})
		const {wrapper, sent} = await settings({})
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([])
		expect(device.subscription).toBeNull()
		expect(wantedBy()).toBeNull()
		expect(wrapper.find('[data-denied]').text()).toContain('To allow them later, open the site\'s settings from the address bar')
		expect(wrapper.find('[data-denied]').text()).toContain('Everything else works as before.')
		// The button stays, for after they have allowed it.
		expect(wrapper.find('[data-turn-on]').exists()).toBe(true)
		expect(wrapper.findAll('[data-kind]')).toHaveLength(4)
		expect(wrapper.find('[role="alert"]').exists()).toBe(false)
	})

	it('say so when the browser\'s question was closed without an answer', async () => {
		device = standInDevice({answers: 'default'})
		const {wrapper, sent} = await settings({})
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([])
		expect(wrapper.find('[data-not-turned]').text()).toContain('wasn\'t answered')
	})

	it('say so when the browser can\'t subscribe', async () => {
		device = standInDevice({refuses: true})
		const {wrapper, sent} = await settings({})
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([])
		expect(wantedBy()).toBeNull()
		expect(wrapper.find('[data-not-turned]').text()).toBe('Notifications couldn\'t be turned on in this browser. Try again.')
	})

	it('list the subscribed browsers, and take one away', async () => {
		device = standInDevice({permission: 'granted', hasWorker: true, subscription: {endpoint: 'https://push.example.com/here', key: STAND_IN_VAPID_KEY}})
		setWantedBy(1)
		const push: StoredPush = {subscriptions: [
			{id: 4, endpoint: 'https://push.example.com/here', label: 'Firefox on Linux'},
			{id: 3, endpoint: 'https://push.example.com/phone', label: 'Chrome on Android'},
		]}
		const {wrapper, sent} = await settings(push)
		expect(wrapper.findAll('[data-browser]').map(row => row.text().replace(/\s+/g, ' '))).toEqual([
			'Firefox on Linux (this browser)Since Sun 20 Dec Remove',
			'Chrome on Android Since Sun 20 Dec Remove',
		])
		await wrapper.find('[data-browser="3"] [data-remove]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([{method: 'DELETE', path: '/push/subscriptions/3', body: undefined}])
		expect(wrapper.findAll('[data-browser]')).toHaveLength(1)
		// Another browser's: this one stays subscribed.
		expect(device.subscription).not.toBeNull()
		expect(wantedBy()).toBe(1)
	})

	it('turn notifications off here: the server\'s and the browser\'s subscription both end', async () => {
		device = standInDevice({permission: 'granted', hasWorker: true, subscription: {endpoint: 'https://push.example.com/here', key: STAND_IN_VAPID_KEY}})
		setWantedBy(1)
		const {wrapper, sent} = await settings({subscriptions: [{id: 4, endpoint: 'https://push.example.com/here', label: 'Firefox on Linux'}]})
		await wrapper.find('[data-turn-off]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([{method: 'DELETE', path: '/push/subscriptions/4', body: undefined}])
		expect(device.subscription).toBeNull()
		expect(wantedBy()).toBeNull()
		expect(wrapper.find('[data-turn-on]').exists()).toBe(true)
		expect(wrapper.find('[data-no-browsers]').exists()).toBe(true)
	})

	it.each([
		[{sent: 2, failed: 0, removed: 0}, 'The test was sent to 2 browsers.', 'status'],
		[{sent: 1, failed: 1, removed: 0}, 'The test was sent to 1 browser. 1 browser couldn\'t be reached this time.', 'alert'],
		[{sent: 0, failed: 0, removed: 2}, 'The test reached no browser. 2 browsers no longer took pushes and were removed.', 'alert'],
		[429, 'Wait a few seconds between tests.', 'alert'],
	] as const)('send a test and say how it went: %j', async (test, text, role) => {
		device = standInDevice()
		const {wrapper, sent} = await settings({test, subscriptions: [{id: 3, endpoint: 'https://push.example.com/phone', label: 'Chrome on Android'}]})
		await wrapper.find('[data-test]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([{method: 'POST', path: '/push/test', body: undefined}])
		expect(wrapper.find('[data-tested]').text()).toBe(text)
		expect(wrapper.find('[data-tested]').attributes('role')).toBe(role)
	})

	it('turn one kind off and leave the others', async () => {
		device = standInDevice()
		const push: StoredPush = {types: {'task.reminder': true, 'task.comment': true, 'made.up/kind~': true}}
		const {wrapper, sent} = await settings(push)
		expect(wrapper.findAll('[data-kinds] li').map(row => row.text().replace(/\s+/g, ' '))).toEqual([
			'RemindersA task\'s reminder is due.',
			'CommentsSomeone comments on a task you follow.',
			'made.up/kind~',
		])
		await wrapper.find('[data-kind="task.comment"]').setValue(false)
		await wrapper.find('[data-kind="made.up/kind~"]').setValue(false)
		await flushPromises()
		expect(sent).toEqual([
			{method: 'PATCH', path: '/push/settings', body: [{op: 'add', path: '/types/task.comment', value: false}]},
			{method: 'PATCH', path: '/push/settings', body: [{op: 'add', path: '/types/made.up~1kind~0', value: false}]},
		])
		expect(push.types).toEqual({'task.reminder': true, 'task.comment': false, 'made.up/kind~': false})
		expect((wrapper.find('[data-kind="task.reminder"]').element as HTMLInputElement).checked).toBe(true)
		expect((wrapper.find('[data-kind="task.comment"]').element as HTMLInputElement).checked).toBe(false)
	})

	it('ask for the kinds again only once the last of two quick changes is answered', async () => {
		device = standInDevice()
		let release = () => {}
		const held = new Promise<void>(resolve => {
			release = resolve
		})
		const push: StoredPush = {types: {'task.reminder': true, 'task.comment': true}}
		const {wrapper, sent} = await settings(push, {holdsChange: (_, body) => JSON.stringify(body).includes('task.comment') ? held : undefined})
		const asked = () => sent.asked.filter(path => path === '/push/settings').length
		const before = asked()
		await wrapper.find('[data-kind="task.reminder"]').setValue(false)
		await wrapper.find('[data-kind="task.comment"]').setValue(false)
		await flushPromises()
		// Both changes were sent; the first is answered, the second is on its way. Nothing is read again yet, and both stay as chosen.
		expect(asked() - before).toBe(2)
		expect((wrapper.find('[data-kind="task.comment"]').element as HTMLInputElement).checked).toBe(false)
		release()
		await flushPromises()
		// Read again once, after the last answer.
		expect(asked() - before).toBe(3)
		expect(push.types).toEqual({'task.reminder': false, 'task.comment': false})
	})

	it('say so when the kinds can\'t be loaded, and try again', async () => {
		device = standInDevice()
		const world = home({push: {}, fails: path => path === '/push/settings'})
		const {wrapper} = await open(world, NotificationSettingsPage)
		expect(wrapper.find('[data-no-kinds]').text()).toContain('The server has a problem. Try again in a moment.')
		expect(wrapper.find('[data-kinds]').exists()).toBe(false)
		world.fails = undefined
		await wrapper.find('[data-no-kinds] button').trigger('click')
		await flushPromises()
		expect(wrapper.findAll('[data-kind]')).toHaveLength(4)
	})

	it('put a kind back when the server refuses, and say so', async () => {
		device = standInDevice()
		const {wrapper} = await settings({types: {'task.reminder': true}}, {refuses: () => true})
		await wrapper.find('[data-kind="task.reminder"]').setValue(false)
		await flushPromises()
		expect((wrapper.find('[data-kind="task.reminder"]').element as HTMLInputElement).checked).toBe(true)
		expect(wrapper.find('[data-kinds] ~ [role="alert"]').text()).toBe('Forbidden')
	})
})

describe('a browser that was subscribed', () => {
	const keeping = async (push: StoredPush | undefined, start: Partial<Device>) => {
		device = standInDevice({permission: 'granted', hasWorker: true, ...start})
		const sent = server(home({push}))
		await startSession()
		await flushPromises()
		const queries = new QueryClient({defaultOptions: {queries: {retry: false}}})
		return {sent, queries}
	}
	const here = {endpoint: 'https://push.example.com/here', key: STAND_IN_VAPID_KEY}

	it('is left alone when the server has it', async () => {
		setWantedBy(1)
		const {sent, queries} = await keeping({subscriptions: [{id: 4, endpoint: here.endpoint}]}, {subscription: here})
		await keepSubscribed(queries, 1)
		expect(sent).toEqual([])
		expect(device?.made).toBe(0)
	})

	it('is saved again when the server no longer has it', async () => {
		setWantedBy(1)
		const push: StoredPush = {}
		const {sent, queries} = await keeping(push, {subscription: here})
		await keepSubscribed(queries, 1)
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['POST /push/subscriptions'])
		expect(push.subscriptions?.map(each => each.endpoint)).toEqual([here.endpoint])
		expect(device?.made).toBe(0)
	})

	it('subscribes anew when the server\'s key changed, or the browser lost its own', async () => {
		setWantedBy(1)
		const push: StoredPush = {subscriptions: [{id: 4, endpoint: here.endpoint}]}
		const {queries} = await keeping(push, {subscription: {...here, key: 'BTheKeyFromBeforeAAA'}})
		await keepSubscribed(queries, 1)
		expect(device?.subscription).toEqual({endpoint: 'https://push.example.com/send/1', key: STAND_IN_VAPID_KEY})
		expect(push.subscriptions?.map(each => each.endpoint)).toContain('https://push.example.com/send/1')
	})

	it.each([
		['someone else turned them on here', {wanted: 2}],
		['nobody turned them on here', {wanted: null}],
		['the browser no longer allows them', {wanted: 1, permission: 'denied' as const}],
		['the server sends none', {wanted: 1, noPush: true}],
	])('is not touched when %s', async (_, {wanted, permission, noPush}: {wanted: number | null, permission?: NotificationPermission, noPush?: boolean}) => {
		setWantedBy(wanted)
		const {sent, queries} = await keeping(noPush ? undefined : {}, {subscription: null, ...(permission ? {permission} : {})})
		await keepSubscribed(queries, 1)
		expect(sent).toEqual([])
		expect(device?.made).toBe(0)
		expect(sent.asked.filter(path => path.startsWith('/push/subscriptions'))).toEqual([])
	})

	it('ends its subscription when the person signs out', async () => {
		setWantedBy(1)
		device = standInDevice({permission: 'granted', hasWorker: true, subscription: here, notes: ['Reminder: Water the plants', 'Cria']})
		const {wrapper} = await open(home({push: {}}), SignOutButton)
		await wrapper.find('button').trigger('click')
		await flushPromises()
		expect(device.subscription).toBeNull()
		// What was showing is taken down: it is not for whoever is here next.
		expect(device.notes).toEqual([])
		expect(wantedBy()).toBeNull()
	})

	it('signs out all the same when that fails, or there is no push', async () => {
		setWantedBy(1)
		await expect(leavePush()).resolves.toBeUndefined()
		expect(wantedBy()).toBeNull()
	})
})

/** Any screen of the app: it takes up the news, and shows the count of what is unread. */
const Listener = defineComponent({
	setup() {
		useWorkerNews()
		return () => h(UnreadCount)
	},
})

describe('what the worker says', () => {
	it('shows the path of a tapped notification, and nothing from elsewhere', async () => {
		device = standInDevice()
		const {router} = await open(home(), Listener)
		device.say({type: 'cria.open', path: '/tasks/12'})
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/tasks/12')
		device.say({type: 'cria.open', path: 'https://elsewhere.example.com/'})
		device.say({type: 'other'})
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/tasks/12')
	})

	it('takes down what is showing when the sign-in ends in another tab, and keeps the subscription', async () => {
		setWantedBy(1)
		device = standInDevice({permission: 'granted', hasWorker: true, subscription: {endpoint: 'https://push.example.com/here', key: STAND_IN_VAPID_KEY}, notes: ['Reminder: Water the plants']})
		await open(home({push: {subscriptions: [{id: 4, endpoint: 'https://push.example.com/here'}]}}), Listener)
		localStorage.removeItem(TOKEN_KEY)
		window.dispatchEvent(new StorageEvent('storage', {key: TOKEN_KEY, newValue: null}))
		await flushPromises()
		expect(device.notes).toEqual([])
		expect(device.subscription).not.toBeNull()
		expect(wantedBy()).toBe(1)
	})

	it('ends the subscription of someone else who turned notifications on here', async () => {
		setWantedBy(2)
		device = standInDevice({permission: 'granted', hasWorker: true, subscription: {endpoint: 'https://push.example.com/here', key: STAND_IN_VAPID_KEY}, notes: ['Reminder: Their task']})
		const {sent} = await open(home({push: {}}), Listener)
		expect(device.subscription).toBeNull()
		expect(device.notes).toEqual([])
		expect(wantedBy()).toBeNull()
		expect(sent).toEqual([])
	})

	it('asks for the notifications again on a push', async () => {
		device = standInDevice()
		const world = home({notifications: []})
		const {wrapper, sent} = await open(world, Listener)
		expect(wrapper.find('[data-unread-count]').exists()).toBe(false)
		world.notifications?.unshift(three()[0] as StoredNotification)
		device.say({type: 'cria.push', message: {type: 'task.comment', title: 'A comment'}})
		await flushPromises()
		expect(wrapper.find('[data-unread-count]').text()).toBe('11 unread')
		expect(sent.asked.filter(path => path.startsWith('/notifications'))).toHaveLength(2)
	})

	it('asks for the tasks again when one was changed from a notification', async () => {
		device = standInDevice()
		const {queryClient} = await open(home(), Listener)
		const asked = vi.spyOn(queryClient, 'invalidateQueries')
		device.say({type: 'cria.changed', task: 12})
		await flushPromises()
		expect(asked.mock.calls.map(([filter]) => typeof filter === 'object' ? filter.queryKey : undefined)).toEqual([['notifications', 'list'], ['notifications', 'newest'], ['tasks'], ['task', 12]])
	})

	it('keeps the browser subscribed for who turned notifications on', async () => {
		setWantedBy(1)
		device = standInDevice({permission: 'granted', hasWorker: true, subscription: {endpoint: 'https://push.example.com/here', key: STAND_IN_VAPID_KEY}})
		const {sent} = await open(home({push: {}}), Listener)
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['POST /push/subscriptions'])
	})
})

/**
 * The Android app's own pushes, as far as the pages ask: a phone built
 * for the project "cria-example". `subscribes` is what turning on does at
 * the server, as the native part would.
 */
function phone(start: Partial<PushState> = {}, subscribes: () => AppTurnedOn = () => 'on') {
	let state: PushState = {available: true, project: 'cria-example', permission: 'prompt', on: false, endpoint: null, ...start}
	let hear: ((news: unknown) => void) | undefined
	const asked: string[] = []
	const on = (project: string): AppTurnedOn => {
		asked.push(project)
		const how = subscribes()
		state = how === 'on'
			? {...state, permission: 'granted', on: true, endpoint: 'hash-of-the-token'}
			: {...state, permission: how === 'denied' ? 'denied' : 'prompt'}
		return how
	}
	const push: AppPush = {
		state: () => state,
		look: async () => state,
		turnOn: async project => on(project),
		keepOn: async project => void on(project),
		turnOff: async () => {
			state = {...state, on: false, endpoint: null}
		},
		clear: vi.fn(async () => undefined),
		own: async () => true,
		listen: listener => {
			hear = listener
			return () => {
				hear = undefined
			}
		},
	}
	setAppDevice(push)
	return {push, asked, state: () => state, say: (news: unknown) => hear?.(news), listening: () => hear !== undefined}
}

describe('a browser, with a server that pushes only to the Android app', () => {
	it('is told that the server isn\'t set up for it', async () => {
		device = standInDevice({permission: 'default', hasWorker: true})
		const {wrapper} = await settings({project: 'cria-example'})
		expect(wrapper.find('[data-unconfigured]').exists()).toBe(true)
		expect(wrapper.find('[data-turn-on]').exists()).toBe(false)
	})
})

describe('the notification settings in the Android app', () => {
	const subscribed = (): StoredPush => ({project: 'cria-example', subscriptions: [{id: 4, endpoint: 'hash-of-the-token', label: 'A phone', kind: 'fcm'}]})

	it('can be turned on with a server that pushes to browsers as well', async () => {
		const native = phone()
		const {wrapper} = await settings({project: 'cria-example', browsersToo: true})
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(native.asked).toEqual(['cria-example'])
	})

	it('turn notifications on through the app\'s native part, which tells the server itself', async () => {
		const world: StoredPush = {project: 'cria-example'}
		const native = phone({}, () => {
			world.subscriptions = subscribed().subscriptions
			return 'on'
		})
		const {wrapper, sent} = await settings(world)
		expect(wrapper.text()).toContain('This phone')
		expect(wrapper.text()).toContain('Android asks you first.')
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(native.asked).toEqual(['cria-example'])
		// The page itself sends the server nothing: no browser's subscription is made.
		expect(sent).toEqual([])
		expect(wantedBy()).toBe(1)
		expect(wrapper.find('[data-on]').text()).toBe('Notifications are on for this phone.')
		expect(wrapper.find('[data-browser]').text()).toContain('A phone (this phone)')
	})

	it('say how to allow them in Android\'s settings when the person said no', async () => {
		const native = phone({}, () => 'denied')
		const {wrapper} = await settings({project: 'cria-example'})
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(native.state().on).toBe(false)
		expect(wantedBy()).toBeNull()
		expect(wrapper.find('[data-denied]').text()).toContain('Android\'s Settings')
	})

	it('say so when Android\'s question wasn\'t answered', async () => {
		phone({}, () => 'unanswered')
		const {wrapper} = await settings({project: 'cria-example'})
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-not-turned]').text()).toContain('Android\'s question wasn\'t answered')
	})

	it('say what the native part says went wrong', async () => {
		const native = phone()
		native.push.turnOn = async () => {
			throw new NotTurnedOn('The server\'s check didn\'t reach this phone. Check its connection, and try again in a moment.')
		}
		const {wrapper} = await settings({project: 'cria-example'})
		await wrapper.find('[data-turn-on]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-not-turned]').text()).toContain('didn\'t reach this phone')
	})

	it('say so when the server pushes through another project, or only to browsers', async () => {
		phone()
		let {wrapper} = await settings({project: 'another-project'})
		expect(wrapper.find('[data-unconfigured]').text()).toContain('to send notifications to this app')
		expect(wrapper.find('[data-turn-on]').exists()).toBe(false)
		wrapper.unmount();
		({wrapper} = await settings({}))
		expect(wrapper.find('[data-unconfigured]').text()).toContain('to send notifications to this app')
	})

	it('say so in a build of the app that was made without pushes', async () => {
		phone({available: false, project: null})
		const {wrapper} = await settings({project: 'cria-example'})
		expect(wrapper.find('[data-unsupported]').text()).toContain('made without push notifications')
		expect(wrapper.find('[data-turn-on]').exists()).toBe(false)
	})

	it('turn them off: the server\'s subscription is removed, and the native part told', async () => {
		const native = phone({permission: 'granted', on: true, endpoint: 'hash-of-the-token'})
		setWantedBy(1)
		const world = subscribed()
		const {wrapper, sent} = await settings(world)
		expect(wrapper.find('[data-on]').exists()).toBe(true)
		await wrapper.find('[data-turn-off]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([{method: 'DELETE', path: '/push/subscriptions/4'}])
		expect(native.state().on).toBe(false)
		expect(wantedBy()).toBeNull()
		expect(wrapper.find('[data-turn-on]').exists()).toBe(true)
	})
})

describe('the Android app, whichever screen shows', () => {
	it('tells the server its token again for the person who turned notifications on', async () => {
		const native = phone({permission: 'granted'})
		setWantedBy(1)
		await open(home({push: {project: 'cria-example'}}), Listener)
		expect(native.asked).toEqual(['cria-example'])
	})

	it('asks nothing of the phone while the server has its subscription', async () => {
		const native = phone({permission: 'granted', on: true, endpoint: 'hash-of-the-token'})
		setWantedBy(1)
		const {sent} = await open(home({push: {project: 'cria-example', subscriptions: [{id: 4, endpoint: 'hash-of-the-token'}]}}), Listener)
		expect(native.asked).toEqual([])
		expect(sent.filter(each => each.method !== 'GET')).toEqual([])
	})

	it('tells the server again when it no longer has the phone\'s subscription', async () => {
		const native = phone({permission: 'granted', on: true, endpoint: 'hash-of-the-token'})
		setWantedBy(1)
		server(home({push: {project: 'cria-example', subscriptions: []}}))
		await startSession()
		await flushPromises()
		const queries = new QueryClient({defaultOptions: {queries: {retry: false}}})
		await keepSubscribed(queries, 1)
		expect(native.asked).toEqual(['cria-example'])
		// The list read to see whether it was there is not what the settings show next.
		expect(queries.getQueryState(SUBSCRIPTIONS)?.isInvalidated).toBe(true)
	})

	it('asks nothing for someone who never turned them on', async () => {
		const native = phone({permission: 'granted'})
		await open(home({push: {project: 'cria-example'}}), Listener)
		expect(native.asked).toEqual([])
	})

	it('ends the notifications of someone else who turned them on here', async () => {
		const native = phone({permission: 'granted', on: true, endpoint: 'hash-of-the-token'})
		setWantedBy(2)
		await open(home({push: {project: 'cria-example'}}), Listener)
		expect(native.push.clear).toHaveBeenCalled()
		expect(native.state().on).toBe(false)
		expect(wantedBy()).toBeNull()
		expect(native.asked).toEqual([])
	})

	it('asks for the notifications and the task again when the native part says something changed', async () => {
		const native = phone()
		const world = home({notifications: []})
		const {wrapper, sent} = await open(world, Listener)
		expect(native.listening()).toBe(true)
		world.notifications?.unshift(three()[0] as StoredNotification)
		native.say({type: 'cria.changed', task: 12})
		await flushPromises()
		expect(wrapper.find('[data-unread-count]').text()).toBe('11 unread')
		expect(sent.asked.filter(path => path.startsWith('/notifications'))).toHaveLength(2)
		native.say({type: 'something else'})
		wrapper.unmount()
		expect(native.listening()).toBe(false)
	})
})
