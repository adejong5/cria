import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {defineComponent} from 'vue'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import {useAddTask} from '@/client/queries/tasks'
import {useToasts} from '@/components/ui/toasts'
import {standInDialogs} from '@/lists/testServer'
import CalendarPage from '@/pages/CalendarPage.vue'
import CalendarSettingsPage from '@/pages/CalendarSettingsPage.vue'
import TodayPage from '@/pages/TodayPage.vue'
import {routes as appRoutes} from '@/router/routes'
import {resetFolded} from '@/tasks/folded'
import {setNow} from '@/tasks/now'
import {server, type StoredEvent, type StoredGoogle, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const routes = [
	{path: '/today', name: 'today', component: TodayPage},
	{path: '/calendar', name: 'calendar', component: CalendarPage},
	{path: '/settings/calendar', name: 'calendar-settings', component: CalendarSettingsPage},
	{path: '/tasks/:id', name: 'task', component: TodayPage},
]

async function open(world: World, path = '/calendar') {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes})
	await router.push(path)
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const wrapper = mount(path.startsWith('/settings') ? CalendarSettingsPage : CalendarPage, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent, router, queryClient}
}

/** A window as wide as it says: one with room for the whole week, or for a day. */
function wide(matches: boolean): void {
	vi.stubGlobal('matchMedia', () => ({matches, addEventListener: () => {}, removeEventListener: () => {}}))
}

function event(id: string, title: string, start: string, end: string, more: Partial<StoredEvent> = {}): StoredEvent {
	return {id, calendar_id: 'own@example.com', title, start, end, link: `https://calendar.example.com/${id}`, ...more}
}

const account = (events: StoredEvent[] = [], more: Partial<StoredGoogle> = {}): StoredGoogle => ({
	email: 'robin@example.com',
	calendars: [
		{id: 'family@example.com', name: 'Family', color: '#4a86c5', shown: true},
		{id: 'own@example.com', name: 'Robin', color: '#4e9a6f', primary: true, shown: true},
		{id: 'club@example.com', name: 'Club', shown: false},
	],
	events,
	...more,
})

/** It is Wednesday 23 December 2026, noon in UTC. The person's weeks start on Monday. */
const home = (google?: StoredGoogle, more: Partial<World> = {}): World => ({
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'Home')],
	tasks: [
		{id: 1, title: 'Call the plumber', project_id: 2, due_date: '2026-12-22T15:00:00Z'},
		{id: 2, title: 'Water the plants', project_id: 2, due_date: '2026-12-23T12:00:00Z'},
		{id: 3, title: 'Buy a tree', project_id: 2, due_date: '2026-12-24T12:00:00Z'},
		{id: 4, title: 'Next year', project_id: 2, due_date: '2027-01-04T12:00:00Z'},
	],
	schedules: {1: {has_time: true}},
	google,
	...more,
})

/** What is in the hours of each day shown: "2026-12-22: Call the plumber@900". */
function hours(wrapper: VueWrapper): string[] {
	return wrapper.findAll('section[data-day]').flatMap(day => day.findAll('li[data-entry]')
		.map(each => `${day.attributes('data-day')}: ${each.find('[data-title]').text()}@${each.attributes('data-from')}`))
}

/** The all-day row: "Christmas on 2026-12-25 for 1". */
const allDay = (wrapper: VueWrapper) => wrapper.findAll('[data-all-day] li')
	.map(each => `${each.text()} on ${each.attributes('data-from')} for ${each.attributes('data-days')}`)
const due = (wrapper: VueWrapper) => wrapper.findAll('[data-due] li[data-task]').map(each => each.find('a').text())
const asksFor = (sent: {asked: string[]}, path: string) => sent.asked.filter(each => each.startsWith(path))
const toasts = () => useToasts().toasts.value.map(toast => toast.text)
const dialog = (wrapper: VueWrapper) => wrapper.findAll('dialog').find(each => each.attributes('open') !== undefined)!

beforeEach(() => {
	standInDialogs()
	localStorage.clear()
	// Whether the Android app sent the person is remembered there.
	sessionStorage.clear()
	resetFolded()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
	setNow(new Date('2026-12-23T12:00:00Z'))
	useToasts().toasts.value.forEach(toast => useToasts().dismiss(toast.id))
	wide(true)
})

afterEach(() => {
	vi.restoreAllMocks()
	vi.unstubAllGlobals()
})

describe('the calendar', () => {
	it('shows the week of today, as the person\'s weeks start', async () => {
		const {wrapper} = await open(home(account()))
		expect(wrapper.findAll('[data-day-button]').map(each => each.attributes('data-day-button'))).toEqual([
			'2026-12-21', '2026-12-22', '2026-12-23', '2026-12-24', '2026-12-25', '2026-12-26', '2026-12-27',
		])
		expect(wrapper.find('[data-week]').text()).toBe('21 Dec – 27 Dec')
		expect(wrapper.find('[data-day-button][aria-pressed="true"]').attributes('data-day-button')).toBe('2026-12-23')
		expect(wrapper.find('[data-day-button][aria-current="date"]').attributes('data-day-button')).toBe('2026-12-23')
	})

	it('starts the week on Sunday for someone whose weeks do', async () => {
		const {wrapper} = await open(home(account(), {weekStart: 0}))
		expect(wrapper.find('[data-day-button]').attributes('data-day-button')).toBe('2026-12-20')
	})

	it.each([
		['east of UTC', 'Pacific/Auckland'],
		['west of UTC', 'America/Los_Angeles'],
		['at UTC', 'UTC'],
	])('shows an all-day event on its own day %s', async (_where, zone) => {
		// As Google has it: from midnight UTC of its day to midnight UTC of the next.
		const {wrapper} = await open(home(account([
			event('x', 'Christmas', '2026-12-25T00:00:00Z', '2026-12-26T00:00:00Z', {all_day: true}),
			event('t', 'Away', '2026-12-26T00:00:00Z', '2026-12-28T00:00:00Z', {all_day: true}),
		]), {zone}), '/calendar?day=2026-12-23')
		expect(allDay(wrapper)).toEqual(['Christmas on 2026-12-25 for 1', 'Away on 2026-12-26 for 2'])
		// Not among the hours of any day.
		expect(hours(wrapper).filter(each => each.includes('Christmas'))).toEqual([])
	})

	it('shows an all-day event of the week\'s first and last day, and none of the days beside the week', async () => {
		const {wrapper} = await open(home(account([
			event('a', 'Sunday before', '2026-12-20T00:00:00Z', '2026-12-21T00:00:00Z', {all_day: true}),
			event('b', 'Monday', '2026-12-21T00:00:00Z', '2026-12-22T00:00:00Z', {all_day: true}),
			event('c', 'Sunday', '2026-12-27T00:00:00Z', '2026-12-28T00:00:00Z', {all_day: true}),
			event('d', 'Monday after', '2026-12-28T00:00:00Z', '2026-12-29T00:00:00Z', {all_day: true}),
		]), {zone: 'America/Los_Angeles'}))
		expect(allDay(wrapper)).toEqual(['Monday on 2026-12-21 for 1', 'Sunday on 2026-12-27 for 1'])
	})

	it.each([
		['UTC', '2026-12-23: Lunch@720'],
		['Europe/Berlin', '2026-12-23: Lunch@780'],
		// There it is already the next day.
		['Pacific/Auckland', '2026-12-24: Lunch@60'],
	])('puts an event with a time where the clocks of the person\'s time zone have it: %s', async (zone, where) => {
		const {wrapper} = await open(home(account([event('l', 'Lunch', '2026-12-23T12:00:00Z', '2026-12-23T13:00:00Z')]), {zone}))
		expect(hours(wrapper)).toContain(where)
	})

	it('has tasks with a time among the hours, and beside the week what is due on the chosen day without one', async () => {
		const {wrapper} = await open(home(account()))
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
		expect(due(wrapper)).toEqual(['Water the plants'])
		expect(wrapper.find('[data-due] h2').text()).toBe('Today · Wed 23 Dec')

		await wrapper.find('[data-day-button="2026-12-24"]').trigger('click')
		await flushPromises()
		expect(due(wrapper)).toEqual(['Buy a tree'])
		// The day with only a task with a time says that nothing else is due.
		await wrapper.find('[data-day-button="2026-12-22"]').trigger('click')
		await flushPromises()
		expect(due(wrapper)).toEqual([])
		expect(wrapper.find('[data-due]').text()).toContain('Nothing else is due this day.')
	})

	it('leads from a task among the hours to the task', async () => {
		const {wrapper} = await open(home(account()))
		const task = wrapper.find('li[data-entry="task:1"] a')
		expect(task.attributes('href')).toBe('/tasks/1')
		expect(task.attributes('aria-label')).toBe('Call the plumber, Tue 22 Dec, 3:00 PM to 3:30 PM')
	})

	it('leads from an event made for a task to that task, and from any other to Google', async () => {
		const {wrapper} = await open(home(account([
			// Someone else's task, that the person was invited to: it isn't among their own.
			event('made', '✓ Fix the roof', '2026-12-23T09:00:00Z', '2026-12-23T10:00:00Z', {task_id: 77}),
			event('own', 'Dentist', '2026-12-23T14:00:00Z', '2026-12-23T15:00:00Z', {calendar_id: 'family@example.com', location: 'Main St 5'}),
		])))
		expect(wrapper.find('li[data-entry="event:own@example.com:made"] a').attributes('href')).toBe('/tasks/77')
		const dentist = wrapper.find('li[data-entry="event:family@example.com:own"] a')
		expect(dentist.attributes('href')).toBe('https://calendar.example.com/own')
		expect(dentist.attributes('target')).toBe('_blank')
		expect(dentist.attributes('rel')).toBe('noopener noreferrer')
		expect(dentist.attributes('aria-label')).toBe('Dentist, Wed 23 Dec, 2:00 PM to 3:00 PM, Main St 5, Family, opens in Google Calendar')
	})

	it('makes no link of an event\'s address that isn\'t a web page\'s', async () => {
		const {wrapper} = await open(home(account([
			event('j', 'Odd', '2026-12-23T09:00:00Z', '2026-12-23T10:00:00Z', {link: 'javascript:alert(1)'}),
			event('h', 'Plain', '2026-12-23T11:00:00Z', '2026-12-23T12:00:00Z', {link: 'http://calendar.example.com/h'}),
		])))
		expect(hours(wrapper)).toEqual(expect.arrayContaining(['2026-12-23: Odd@540', '2026-12-23: Plain@660']))
		expect(wrapper.findAll('section[data-day="2026-12-23"] a')).toEqual([])
	})

	it('shows a task with a time once: not its event in the calendar beside it', async () => {
		const {wrapper} = await open(home(account([
			event('e1', 'Call the plumber', '2026-12-22T15:00:00Z', '2026-12-22T15:30:00Z', {task_id: 1}),
		])))
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
	})

	it('shows an event that can only be seen as taken time as busy', async () => {
		const {wrapper} = await open(home(account([event('b', '', '2026-12-23T09:00:00Z', '2026-12-23T10:00:00Z', {link: ''})])))
		expect(hours(wrapper)).toContain('2026-12-23: Busy@540')
		expect(wrapper.find('li[data-entry="event:own@example.com:b"] a').exists()).toBe(false)
	})

	it('asks for a week once: moving to another asks only for that one, and coming back asks for nothing', async () => {
		const {wrapper, sent} = await open(home(account([
			event('n', 'New year', '2027-01-01T00:00:00Z', '2027-01-02T00:00:00Z', {all_day: true}),
		])))
		expect(asksFor(sent, '/calendar/events')).toHaveLength(1)
		// Two hours more than the week on each side, for all-day events of calendars far away.
		expect(asksFor(sent, '/calendar/events')[0]).toBe(`/calendar/events?from=${encodeURIComponent('2026-12-20T22:00:00.000Z')}&to=${encodeURIComponent('2026-12-28T02:00:00.000Z')}`)
		// The tasks of a week, not the ones without a date beside it.
		const tasksAsked = () => asksFor(sent, '/tasks?').filter(each => !each.includes('filter_include_nulls')).length
		expect(tasksAsked()).toBe(1)

		await wrapper.find('[data-week-after]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-week]').text()).toBe('28 Dec – 3 Jan 2027')
		expect(allDay(wrapper)).toEqual(['New year on 2027-01-01 for 1'])
		expect(asksFor(sent, '/calendar/events')).toHaveLength(2)
		expect(tasksAsked()).toBe(2)

		await wrapper.find('[data-week-before]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-week]').text()).toBe('21 Dec – 27 Dec')
		expect(asksFor(sent, '/calendar/events')).toHaveLength(2)
		expect(tasksAsked()).toBe(2)

		// And a day of the same week asks for nothing either.
		await wrapper.find('[data-day-button="2026-12-26"]').trigger('click')
		await flushPromises()
		expect(asksFor(sent, '/calendar/events')).toHaveLength(2)
		expect(tasksAsked()).toBe(2)
	})

	it('keeps the chosen day in the address, and goes back to today', async () => {
		const {wrapper, router} = await open(home(account()), '/calendar?day=2027-01-06')
		expect(wrapper.find('[data-week]').text()).toBe('4 Jan 2027 – 10 Jan 2027')
		expect(due(wrapper)).toEqual([])
		await wrapper.find('[data-day-button="2027-01-04"]').trigger('click')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/calendar?day=2027-01-04')
		expect(due(wrapper)).toEqual(['Next year'])
		await wrapper.find('[data-week-now]').trigger('click')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/calendar')
		expect(due(wrapper)).toEqual(['Water the plants'])
	})

	it('takes a day in the address that is none as today', async () => {
		const {wrapper} = await open(home(account()), '/calendar?day=2026-02-31')
		expect(wrapper.find('[data-week]').text()).toBe('21 Dec – 27 Dec')
	})

	it('without a linked account offers to link, and shows the tasks alone', async () => {
		const {wrapper, sent} = await open(home({calendars: []}))
		expect(wrapper.find('[data-offer]').text()).toContain('Link your Google account')
		expect(wrapper.find('[data-offer] a').attributes('href')).toBe('/settings/calendar')
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
		expect(due(wrapper)).toEqual(['Water the plants'])
		// Nothing is asked of calendars there aren't.
		expect(asksFor(sent, '/calendar/events')).toEqual([])
		expect(wrapper.find('[role="alert"]').exists()).toBe(false)
	})

	it('on a server that can\'t link accounts shows the tasks alone, and offers nothing', async () => {
		const {wrapper, sent} = await open(home())
		expect(wrapper.find('[data-offer]').exists()).toBe(false)
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
		expect(asksFor(sent, '/calendar/events')).toEqual([])
	})

	it('names a calendar that couldn\'t be read, and shows the rest', async () => {
		const {wrapper} = await open(home(account([
			event('l', 'Lunch', '2026-12-23T12:00:00Z', '2026-12-23T13:00:00Z'),
			event('f', 'Football', '2026-12-23T17:00:00Z', '2026-12-23T18:00:00Z', {calendar_id: 'family@example.com'}),
		], {failed: [{calendar_id: 'family@example.com', reason: 'unavailable'}]})))
		expect(wrapper.find('[data-missing]').text()).toBe('“Family” couldn\'t be read just now. Its events are missing.')
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900', '2026-12-23: Lunch@720'])
	})

	it('says so when a calendar has more events than can be shown, or is gone', async () => {
		const {wrapper} = await open(home(account([], {failed: [
			{calendar_id: 'family@example.com', reason: 'truncated'},
			{calendar_id: 'own@example.com', reason: 'not_found'},
		]})))
		expect(wrapper.findAll('[data-missing] li').map(each => each.text())).toEqual([
			'“Family” has more events than can be shown. Some are missing.',
			'“Robin” is no longer among your Google calendars.',
		])
	})

	it('says when the calendars were asked for too often, shows the tasks, and tries again when asked', async () => {
		const google = account([event('l', 'Lunch', '2026-12-23T12:00:00Z', '2026-12-23T13:00:00Z')], {eventsStatus: 429})
		const {wrapper} = await open(home(google))
		expect(wrapper.find('[role="alert"]').text()).toContain('Your calendars were asked for too often. Wait a minute, then try again.')
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
		delete google.eventsStatus
		await wrapper.find('[role="alert"] button').trigger('click')
		await flushPromises()
		expect(wrapper.find('[role="alert"]').exists()).toBe(false)
		expect(hours(wrapper)).toContain('2026-12-23: Lunch@720')
	})

	it('says when Google can\'t be reached', async () => {
		const {wrapper} = await open(home(account([], {eventsStatus: 502})))
		expect(wrapper.find('[role="alert"]').text()).toContain('Google couldn\'t be reached, or didn\'t take the request. Try again in a moment.')
	})

	it('says when the account has to be linked again, and where', async () => {
		const {wrapper, sent} = await open(home(account([], {needsRelink: true})))
		const alert = wrapper.find('[role="alert"]')
		expect(alert.text()).toContain('Google no longer accepts the link to your account')
		expect(alert.find('a').attributes('href')).toBe('/settings/calendar')
		expect(asksFor(sent, '/calendar/events')).toEqual([])
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
	})

	it('says the same when Google refuses the link only once the calendars are asked for', async () => {
		const google = account()
		const world = home(google)
		const {wrapper, queryClient} = await open(world)
		expect(wrapper.find('[role="alert"]').exists()).toBe(false)
		google.needsRelink = true
		await queryClient.refetchQueries({queryKey: ['google', 'events']})
		await flushPromises()
		expect(wrapper.find('[role="alert"]').text()).toContain('Link it again')
	})

	it('says when no calendar is chosen to show', async () => {
		const google = account()
		google.calendars!.forEach(each => {
			each.shown = false
		})
		const {wrapper} = await open(home(google))
		expect(wrapper.find('[data-none-chosen]').text()).toContain('No calendar is chosen to show.')
	})

	it('on a narrow screen has the chosen day\'s column alone, and the week\'s days to choose from', async () => {
		wide(false)
		const {wrapper} = await open(home(account([
			event('x', 'Christmas', '2026-12-25T00:00:00Z', '2026-12-26T00:00:00Z', {all_day: true}),
			event('l', 'Lunch', '2026-12-23T12:00:00Z', '2026-12-23T13:00:00Z'),
		])))
		expect(wrapper.findAll('section[data-day]').map(each => each.attributes('data-day'))).toEqual(['2026-12-23'])
		expect(wrapper.findAll('[data-day-button]')).toHaveLength(7)
		expect(hours(wrapper)).toEqual(['2026-12-23: Lunch@720'])
		expect(allDay(wrapper)).toEqual([])
		await wrapper.find('[data-day-button="2026-12-25"]').trigger('click')
		await flushPromises()
		expect(allDay(wrapper)).toEqual(['Christmas on 2026-12-25 for 1'])
		expect(hours(wrapper)).toEqual([])
	})

	it('checks a task off from beside the week', async () => {
		const {wrapper, sent} = await open(home(account()))
		await wrapper.find('[data-due] li[data-task] input[type="checkbox"]').setValue(true)
		await flushPromises()
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['PATCH /tasks/2'])
		expect(due(wrapper)).toEqual([])
		expect(toasts()).toEqual(['Task completed'])
	})

	it('leaves out what is someone else\'s to do', async () => {
		const world = home(account())
		world.tasks.push({id: 9, title: 'Theirs', project_id: 2, due_date: '2026-12-23T12:00:00Z', assignees: [{id: 5, username: 'kim'}]})
		const {wrapper} = await open(world)
		expect(due(wrapper)).toEqual(['Water the plants'])
	})

	it('loads a week with more tasks than a page has, all of it', async () => {
		const world = home(account(), {perPage: 2})
		world.tasks.push(
			{id: 10, title: 'Wrap presents', project_id: 2, due_date: '2026-12-23T12:00:00Z'},
			{id: 11, title: 'Bake', project_id: 2, due_date: '2026-12-23T12:00:00Z'},
		)
		const {wrapper} = await open(world)
		expect(due(wrapper)).toEqual(['Water the plants', 'Wrap presents', 'Bake'])
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
	})
})

describe('planning a task on the calendar', () => {
	/** The home of the tests above, with tasks that have no date. */
	const undated = (more: Partial<World> = {}, google = account()): World => {
		const world = home(google, more)
		world.tasks.push(
			{id: 20, title: 'Fix the gate', project_id: 2},
			{id: 21, title: 'Renew the passport', project_id: 1, priority: 4},
		)
		return world
	}
	/** Adds a task without a date to list 2, as the add bar does. */
	async function addTask(queryClient: QueryClient, title: string): Promise<void> {
		const adding = mount(defineComponent({setup: () => ({add: useAddTask()}), render: () => null}), {global: {plugins: [[VueQueryPlugin, {queryClient}]]}})
		await adding.vm.add.mutateAsync({list: 2, title})
	}
	const tray = (wrapper: VueWrapper) => wrapper.findAll('[data-tray] li[data-task]').map(each => each.find('a').text())
	const row = (wrapper: VueWrapper, id: number) => wrapper.find(`li[data-task="${id}"]`)

	/** Drags a task onto a day, to so many minutes after midnight. */
	async function dragTo(wrapper: VueWrapper, id: number, day: string, minutes: number) {
		const column = wrapper.find(`section[data-day="${day}"]`)
		column.element.getBoundingClientRect = () => ({top: 100, height: 1440} as DOMRect)
		await row(wrapper, id).trigger('dragstart')
		await column.trigger('dragover', {clientY: 100 + minutes})
		return column
	}
	const field = (wrapper: VueWrapper, name: string) => dialog(wrapper).find<HTMLInputElement>(`[data-plan-${name}]`)
	const fields = (wrapper: VueWrapper) => ['day', 'start', 'length', 'end'].map(each => field(wrapper, each).element.value)

	it('has the tasks without a date in a tray, the most urgent first, and none that is someone else\'s', async () => {
		const world = undated()
		world.tasks.push({id: 22, title: 'Theirs', project_id: 2, assignees: [{id: 5, username: 'kim'}]}, {id: 23, title: 'Finished', project_id: 2, done: true})
		const {wrapper} = await open(world)
		expect(tray(wrapper)).toEqual(['Renew the passport', 'Fix the gate'])
	})

	it('has a task that is added without a date while it shows', async () => {
		const world = undated()
		const {wrapper, queryClient} = await open(world)
		await addTask(queryClient, 'Paint the fence')
		await flushPromises()
		expect(tray(wrapper)).toContain('Paint the fence')
	})

	it('leaves what is to buy in a store out of the tray', async () => {
		const world = undated({departments: [{id: 1, project_id: 3, title: 'Dairy', position: 1}]})
		world.lists.push(taskList(3, 'Shop'))
		// More urgent than the rest: they would fill the first page.
		world.perPage = 2
		world.tasks.push({id: 24, title: 'Milk', project_id: 3, priority: 5}, {id: 25, title: 'Eggs', project_id: 3, priority: 5})
		const {wrapper, sent} = await open(world)
		expect(tray(wrapper)).toEqual(['Renew the passport', 'Fix the gate'])
		// Asked once for all lists, not for each.
		expect(asksFor(sent, '/stores')).toHaveLength(1)
		expect(asksFor(sent, '/projects/')).toEqual([])
	})

	it('asks for no page with nothing but other people\'s tasks', async () => {
		const world = undated()
		world.perPage = 2
		world.tasks.push(...[31, 32, 33, 34].map(id => ({id, title: `Theirs ${id}`, project_id: 2, priority: 5, assignees: [{id: 5, username: 'kim'}]})))
		const {wrapper} = await open(world)
		// On the first page, with no other asked for.
		expect(tray(wrapper)).toEqual(['Renew the passport', 'Fix the gate'])
		expect(wrapper.find('[data-tray]').text()).not.toContain('Show more')
	})

	it('says so when every task has a date', async () => {
		const {wrapper} = await open(home(account()))
		expect(wrapper.find('[data-tray-empty]').text()).toBe('Every task has a date.')
	})

	it('asks before it gives a dragged task the time it was let go at, and then saves it with its end', async () => {
		const world = undated()
		const {wrapper, sent} = await open(world)
		const column = await dragTo(wrapper, 20, '2026-12-24', 14 * 60 + 7)
		expect(wrapper.find('[data-landing]').text()).toBe('2:00 PM')
		await column.trigger('drop')
		await row(wrapper, 20).trigger('dragend')
		expect(wrapper.find('[data-landing]').exists()).toBe(false)
		expect(dialog(wrapper).text()).toContain('Fix the gate')
		expect(fields(wrapper)).toEqual(['2026-12-24', '14:00', '30', '14:30'])
		expect(dialog(wrapper).find('[data-plan-google]').text()).toBe('It goes on your Google Calendar too.')
		// Nothing is saved before it is confirmed.
		expect(sent).toEqual([])

		await field(wrapper, 'length').setValue('90')
		expect(fields(wrapper)).toEqual(['2026-12-24', '14:00', '90', '15:30'])
		await dialog(wrapper).find('form').trigger('submit')
		await flushPromises()
		// With a time and an end: what the server makes the event from.
		expect(sent).toEqual([
			{method: 'PATCH', path: '/tasks/20/schedule', body: [{op: 'add', path: '/has_time', value: true}, {op: 'add', path: '/timezone', value: 'UTC'}]},
			{method: 'PATCH', path: '/tasks/20', body: [{op: 'add', path: '/due_date', value: '2026-12-24T14:00:00.000Z'}, {op: 'add', path: '/end_date', value: '2026-12-24T15:30:00.000Z'}]},
		])
		expect(dialog(wrapper)).toBeUndefined()
		expect(tray(wrapper)).toEqual(['Renew the passport'])
		expect(hours(wrapper)).toContain('2026-12-24: Fix the gate@840')
		expect(toasts()).toEqual(['Planned: Tomorrow, 2:00 PM to 3:30 PM'])

		// And it can be taken back.
		useToasts().toasts.value[0]!.action!.run()
		await flushPromises()
		expect(tray(wrapper)).toEqual(['Renew the passport', 'Fix the gate'])
		expect(world.schedules![20]).toMatchObject({has_time: false})
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
	})

	/** Takes hold of an entry of the week, `under` minutes below its start, and drags it to a time. */
	async function moveTo(wrapper: VueWrapper, id: number, under: number, length: number, day: string, minutes: number) {
		const entry = wrapper.find(`li[data-entry="task:${id}"]`)
		entry.element.getBoundingClientRect = () => ({top: 0, height: length} as DOMRect)
		await entry.trigger('dragstart', {clientY: under})
		const column = wrapper.find(`section[data-day="${day}"]`)
		column.element.getBoundingClientRect = () => ({top: 100, height: 1440} as DOMRect)
		await column.trigger('dragover', {clientY: 100 + minutes + under})
		await column.trigger('drop')
		await entry.trigger('dragend')
		await flushPromises()
	}

	it('moves a task that has a time at once, as long as it was, and can put it back', async () => {
		const world = undated()
		Object.assign(world.tasks[0]!, {end_date: '2026-12-22T16:30:00Z'})
		world.schedules![1] = {has_time: true, timezone: 'Europe/Berlin'}
		const {wrapper, sent} = await open(world)
		await moveTo(wrapper, 1, 40, 90, '2026-12-24', 600)
		expect(dialog(wrapper)).toBeUndefined()
		// Its time zone is left as it is.
		expect(sent).toEqual([{method: 'PATCH', path: '/tasks/1', body: [
			{op: 'add', path: '/due_date', value: '2026-12-24T10:00:00.000Z'},
			{op: 'add', path: '/end_date', value: '2026-12-24T11:30:00.000Z'},
		]}])
		expect(hours(wrapper)).toEqual(['2026-12-24: Call the plumber@600'])
		expect(toasts()).toEqual(['Moved: Tomorrow, 10:00 AM to 11:30 AM'])
		useToasts().toasts.value[0]!.action!.run()
		await flushPromises()
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
		expect(world.tasks[0]).toMatchObject({end_date: '2026-12-22T16:30:00.000Z'})
	})

	it('gives a task with a time and no end 30 minutes when it is moved, and sends nothing when it is let go where it was', async () => {
		const world = undated()
		const {wrapper, sent} = await open(world)
		await moveTo(wrapper, 1, 5, 30, '2026-12-22', 900)
		expect(sent).toEqual([])
		await moveTo(wrapper, 1, 5, 30, '2026-12-22', 960)
		expect(world.tasks[0]).toMatchObject({due_date: '2026-12-22T16:00:00.000Z', end_date: '2026-12-22T16:30:00.000Z'})
	})

	it('puts a task back when the server refuses its new time, and says so', async () => {
		const {wrapper} = await open(undated({refuses: () => true}))
		await moveTo(wrapper, 1, 0, 30, '2026-12-24', 600)
		expect(hours(wrapper)).toEqual(['2026-12-22: Call the plumber@900'])
		expect(toasts()).toEqual(['Forbidden'])
	})

	it('doesn\'t let an event be dragged that is no task\'s, nor a task the person can only read', async () => {
		const world = undated({}, account([event('l', 'Lunch', '2026-12-23T12:00:00Z', '2026-12-23T13:00:00Z')]))
		world.lists.push(taskList(4, 'Read only', 0))
		world.tasks[0]!.project_id = 4
		const {wrapper} = await open(world)
		expect(wrapper.findAll('section[data-day] li[data-entry]').map(each => each.attributes('draggable'))).toEqual(['false', 'false'])
	})

	it('keeps the length when the start changes, and changes it with the end', async () => {
		const {wrapper} = await open(undated())
		await (await dragTo(wrapper, 20, '2026-12-24', 600)).trigger('drop')
		await field(wrapper, 'start').setValue('11:00')
		expect(fields(wrapper)).toEqual(['2026-12-24', '11:00', '30', '11:30'])
		await field(wrapper, 'end').setValue('11:50')
		expect(fields(wrapper)).toEqual(['2026-12-24', '11:00', '50', '11:50'])
		await field(wrapper, 'start').setValue('23:30')
		expect(dialog(wrapper).find('[data-plan-says]').text()).toBe('Tomorrow, 11:30 PM to Friday 12:20 AM')
		// Emptied: put back.
		await field(wrapper, 'start').setValue('')
		expect(fields(wrapper)[1]).toBe('23:30')
	})

	it('saves the time as the clocks where the person is have it', async () => {
		const world = undated({zone: 'America/New_York'})
		const {wrapper} = await open(world)
		await (await dragTo(wrapper, 20, '2026-12-24', 600)).trigger('drop')
		await dialog(wrapper).find('form').trigger('submit')
		await flushPromises()
		expect(world.tasks.find(each => each.id === 20)).toMatchObject({due_date: '2026-12-24T15:00:00.000Z', end_date: '2026-12-24T15:30:00.000Z'})
		expect(world.schedules![20]).toMatchObject({has_time: true, timezone: 'America/New_York'})
	})

	it('is done with a button too, on the chosen day, also for a task due that day without a time', async () => {
		const {wrapper, sent} = await open(undated(), '/calendar?day=2026-12-24')
		await row(wrapper, 20).find('[data-plan]').trigger('click')
		expect(fields(wrapper)).toEqual(['2026-12-24', '09:00', '30', '09:30'])
		await dialog(wrapper).findAll('button').find(each => each.text() === 'Cancel')!.trigger('click')
		expect(sent).toEqual([])
		expect(row(wrapper, 3).find('[data-plan]').attributes('aria-label')).toBe('Plan Buy a tree')
		await row(wrapper, 3).find('[data-plan]').trigger('click')
		expect(dialog(wrapper).text()).toContain('Buy a tree')
		await dialog(wrapper).find('form').trigger('submit')
		await flushPromises()
		expect(hours(wrapper)).toContain('2026-12-24: Buy a tree@540')
	})

	it('starts from how long the task is guessed to take, and saves the length the person picks', async () => {
		// Task 20 is in the tray, task 3 due that day; task 21 is a thing to buy, which has no length.
		const world = undated({ai: {ready: true, estimates: {20: 90, 3: 45, 21: 'none'}}})
		const {wrapper} = await open(world, '/calendar?day=2026-12-24')
		await row(wrapper, 20).find('[data-plan]').trigger('click')
		expect(fields(wrapper)).toEqual(['2026-12-24', '09:00', '90', '10:30'])
		expect(dialog(wrapper).find('[data-plan-estimate]').text()).toContain('1 h 30 min is a guess by AI')
		await field(wrapper, 'length').setValue('45')
		expect(dialog(wrapper).find('[data-plan-estimate]').text()).toBe('AI guessed 1 h 30 min.')
		await dialog(wrapper).find('form').trigger('submit')
		await flushPromises()
		const planned = world.tasks.find(each => each.id === 20)!
		expect(new Date(planned.end_date as string).getTime() - new Date(planned.due_date as string).getTime()).toBe(45 * 60_000)

		await row(wrapper, 3).find('[data-plan]').trigger('click')
		expect(fields(wrapper).slice(2)).toEqual(['45', '09:45'])
		await dialog(wrapper).findAll('button').find(each => each.text() === 'Cancel')!.trigger('click')

		await row(wrapper, 21).find('[data-plan]').trigger('click')
		expect(fields(wrapper).slice(2)).toEqual(['30', '09:30'])
		expect(dialog(wrapper).find('[data-plan-estimate]').exists()).toBe(false)
	})

	it('has the length of every task of a list, not only of the first', async () => {
		// Both are in the tray, and asked about in one request.
		const {wrapper, sent} = await open(undated({ai: {ready: true, estimates: {20: 90, 21: 120}}}))
		expect(sent.asked.filter(each => each.startsWith('/tasks/estimates?')).map(each => decodeURIComponent(each))).toContain('/tasks/estimates?task_ids=20,21')
		for (const [id, length] of [[20, '90'], [21, '120']] as const) {
			await row(wrapper, id).find('[data-plan]').trigger('click')
			expect(field(wrapper, 'length').element.value).toBe(length)
			await dialog(wrapper).findAll('button').find(each => each.text() === 'Cancel')!.trigger('click')
		}
	})

	it('drags a task as long as it is guessed to take', async () => {
		const {wrapper} = await open(undated({ai: {ready: true, estimates: {20: 120}}}))
		const column = await dragTo(wrapper, 20, '2026-12-24', 14 * 60)
		expect(wrapper.find<HTMLElement>('[data-landing]').element.style.height).toBe(`${120 / 1440 * 100}%`)
		await column.trigger('drop')
		await row(wrapper, 20).trigger('dragend')
		expect(fields(wrapper)).toEqual(['2026-12-24', '14:00', '120', '16:00'])
	})

	it('asks the server only about the tasks it hasn\'t said anything of lately', async () => {
		const world = undated({ai: {ready: true, estimates: {20: 90}}})
		const {wrapper, sent, queryClient} = await open(world)
		await addTask(queryClient, 'Paint the fence')
		await flushPromises()
		expect(tray(wrapper)).toContain('Paint the fence')
		const lots = sent.asked
			.filter(each => each.startsWith('/tasks/estimates?'))
			.map(each => new URLSearchParams(each.slice(each.indexOf('?'))).get('task_ids')!.split(',').map(Number))
		// The tray's tasks once, then the new one alone.
		expect(lots.flat().filter(id => id === 20)).toHaveLength(1)
		expect(lots.at(-1)).toHaveLength(1)
		expect(lots.at(-1)).not.toContain(20)
	})

	it('asks for no estimates on a server without a language model, nor on one that makes none', async () => {
		for (const ai of [undefined, {ready: true}]) {
			const {wrapper, sent} = await open(undated({ai}))
			await row(wrapper, 20).find('[data-plan]').trigger('click')
			expect(field(wrapper, 'length').element.value).toBe('30')
			expect(sent.asked.some(each => each.startsWith('/tasks/estimates'))).toBe(false)
			wrapper.unmount()
		}
	})

	it('stays open with what was chosen when the server refuses, and says so', async () => {
		const {wrapper} = await open(undated({refuses: () => true}))
		await (await dragTo(wrapper, 20, '2026-12-24', 600)).trigger('drop')
		await dialog(wrapper).find('form').trigger('submit')
		await flushPromises()
		expect(dialog(wrapper).find('[role="alert"]').text()).toBe('Forbidden')
		expect(fields(wrapper)).toEqual(['2026-12-24', '10:00', '30', '10:30'])
		expect(tray(wrapper)).toContain('Fix the gate')
	})

	it('says when the task won\'t be on Google Calendar, or goes on someone else\'s', async () => {
		const world = undated({}, {calendars: []})
		world.tasks.push({id: 25, title: 'Shared', project_id: 2, created_by: {id: 5, username: 'kim'}})
		const {wrapper} = await open(world)
		await row(wrapper, 20).find('[data-plan]').trigger('click')
		expect(dialog(wrapper).find('[data-plan-google]').text()).toContain('your Google account isn\'t linked')
		await row(wrapper, 25).find('[data-plan]').trigger('click')
		expect(dialog(wrapper).find('[data-plan-google]').text()).toContain('of whoever made the task')
	})

	it('isn\'t offered for a task the person can only read, and nothing else that is dragged lands', async () => {
		const world = undated()
		world.lists.push(taskList(4, 'Read only', 0))
		world.tasks.push({id: 26, title: 'Look', project_id: 4})
		const {wrapper} = await open(world)
		expect(row(wrapper, 26).find('[data-plan]').exists()).toBe(false)
		expect(row(wrapper, 26).attributes('draggable')).toBe('false')
		await wrapper.find('section[data-day="2026-12-24"]').trigger('dragover', {clientY: 10})
		expect(wrapper.find('[data-landing]').exists()).toBe(false)
	})
})

describe('the Google Calendar settings', () => {
	it('say what Google did when the calendars can\'t be listed, not that the server has a problem', async () => {
		const disabled = await open(home(account([], {calendarsCode: 90028})), '/settings/calendar')
		expect(disabled.wrapper.find('[role="alert"]').text()).toContain('the Google Calendar API isn\'t enabled for it')
		disabled.wrapper.unmount()
		const away = await open(home(account([], {calendarsCode: 90023})), '/settings/calendar')
		expect(away.wrapper.find('[role="alert"]').text()).toContain('Google couldn\'t be reached, or didn\'t take the request.')
	})

	it('say what linking does before it is done, and go to Google for it', async () => {
		const assign = vi.fn()
		vi.stubGlobal('location', {...window.location, assign})
		const {wrapper, sent} = await open(home({calendars: []}), '/settings/calendar')
		expect(wrapper.text()).toContain('you are invited to its event by the address of your linked Google account')
		expect(wrapper.text()).toContain('Cria reads the events of the calendars you choose to show')
		expect(wrapper.find('[data-linked]').exists()).toBe(false)
		expect(wrapper.find('[data-unlink]').exists()).toBe(false)
		expect(wrapper.find('[data-link]').text()).toBe('Link a Google account')
		await wrapper.find('[data-link]').trigger('click')
		await flushPromises()
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['POST /google/auth-url'])
		expect(assign).toHaveBeenCalledWith('https://accounts.example.com/consent?state=abc')
	})

	it('say when linking couldn\'t be started', async () => {
		const assign = vi.fn()
		vi.stubGlobal('location', {...window.location, assign})
		const {wrapper} = await open(home({calendars: []}, {refuses: () => true}), '/settings/calendar')
		await wrapper.find('[data-link]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-failed]').text()).toBe('Forbidden')
		expect(assign).not.toHaveBeenCalled()
	})

	it.each([
		['linked', 'status', 'Your Google account is linked.'],
		['denied', 'alert', 'Nothing was linked: Google was told no.'],
		['scopes', 'alert', 'Nothing was linked: Cria needs both calendar permissions. Link again, and leave both ticked at Google.'],
		['expired', 'alert', 'Nothing was linked: it took longer than 10 minutes, or ended in another browser. Start again here.'],
		['failed', 'alert', 'Linking didn\'t work. Try again.'],
		['something-new', 'alert', 'Linking didn\'t work. Try again.'],
	])('say how linking went on coming back from Google: %s', async (how, role, text) => {
		const {wrapper, router} = await open(home(how === 'linked' ? account() : {calendars: []}), `/settings/calendar?google=${how}`)
		const outcome = wrapper.find('[data-outcome]')
		expect(outcome.text()).toBe(text)
		expect(outcome.attributes('role')).toBe(role)
		// Once: the address no longer says it.
		expect(router.currentRoute.value.fullPath).toBe('/settings/calendar')
	})

	it('show the way back to someone the Android app sent, also after Google', async () => {
		let {wrapper} = await open(home({calendars: []}), '/settings/calendar')
		expect(wrapper.find('[data-from-app]').exists()).toBe(false)
		wrapper.unmount();

		({wrapper} = await open(home({calendars: []}), '/settings/calendar?from=app'))
		expect(wrapper.find('[data-back-to-app]').attributes('href')).toMatch(/^vikunja-cria:\/\/google-linked\?at=\w+$/)
		wrapper.unmount();

		// Back from Google the address says how it went, and no longer where from.
		({wrapper} = await open(home(account()), '/settings/calendar?google=linked'))
		expect(wrapper.find('[data-outcome]').text()).toBe('Your Google account is linked.')
		const back = wrapper.find('[data-back-to-app]')
		expect(back.exists()).toBe(true)

		// The app follows one link once: each tap has its own.
		const first = back.attributes('href')
		vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 5000)
		back.element.addEventListener('click', event => event.preventDefault())
		await back.trigger('click')
		await flushPromises()
		expect(back.attributes('href')).toMatch(/^vikunja-cria:\/\/google-linked\?at=\w+$/)
		expect(back.attributes('href')).not.toBe(first)
	})

	it('are where the server sends the browser back to after Google', async () => {
		const router = createRouter({history: createMemoryHistory(), routes: appRoutes})
		expect(router.resolve('/?google=linked').fullPath).toBe('/?google=linked')
		await router.push('/?google=scopes')
		expect(router.currentRoute.value.fullPath).toBe('/settings/calendar?google=scopes')
		expect(router.currentRoute.value.name).toBe('calendar-settings')
	})

	it('show the linked account and its calendars, the account\'s own first', async () => {
		const {wrapper} = await open(home(account()), '/settings/calendar')
		expect(wrapper.find('[data-linked]').text()).toContain('Linked to robin@example.com')
		expect(wrapper.findAll('[data-calendars] li').map(each => each.find('span:nth-of-type(2)').text())).toEqual(['Robin', 'Family', 'Club'])
		expect(wrapper.findAll('[data-calendars] input').map(each => (each.element as HTMLInputElement).checked)).toEqual([true, true, false])
		expect(wrapper.find('[data-link]').text()).toBe('Link another account')
	})

	it('choose which calendars show: the whole choice is sent', async () => {
		const {wrapper, sent} = await open(home(account()), '/settings/calendar')
		await wrapper.find('[data-calendar="club@example.com"]').setValue(true)
		await flushPromises()
		await wrapper.find('[data-calendar="family@example.com"]').setValue(false)
		await flushPromises()
		expect(sent).toEqual([
			{method: 'PUT', path: '/google/calendars/shown', body: {shown: ['own@example.com', 'family@example.com', 'club@example.com']}},
			{method: 'PUT', path: '/google/calendars/shown', body: {shown: ['own@example.com', 'club@example.com']}},
		])
		expect(wrapper.findAll('[data-calendars] input').map(each => (each.element as HTMLInputElement).checked)).toEqual([true, false, true])
	})

	it('send two choices made at once one after the other, and end on the last', async () => {
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		let held = 0
		const world = home(account(), {holdsChange: () => held++ === 0 ? waits : undefined})
		const {wrapper, sent} = await open(world, '/settings/calendar')
		await wrapper.find('[data-calendar="club@example.com"]').setValue(true)
		await wrapper.find('[data-calendar="family@example.com"]').setValue(false)
		await flushPromises()
		// The second waits for the first.
		expect(sent).toHaveLength(0)
		letGo()
		await flushPromises()
		expect(sent.map(each => (each.body as {shown: string[]}).shown)).toEqual([
			['own@example.com', 'family@example.com', 'club@example.com'],
			['own@example.com', 'club@example.com'],
		])
		expect(world.google!.calendars!.filter(each => each.shown).map(each => each.name)).toEqual(['Robin', 'Club'])
		expect(wrapper.findAll('[data-calendars] input').map(each => (each.element as HTMLInputElement).checked)).toEqual([true, false, true])
	})

	it('put a choice back that the server refused, and say so', async () => {
		const {wrapper} = await open(home(account(), {refuses: () => true}), '/settings/calendar')
		await wrapper.find('[data-calendar="club@example.com"]').setValue(true)
		await flushPromises()
		expect(wrapper.findAll('[data-calendars] input').map(each => (each.element as HTMLInputElement).checked)).toEqual([true, true, false])
		expect(wrapper.find('section [role="alert"]').text()).toBe('Forbidden')
	})

	it('ask for a week again once the choice of calendars changed', async () => {
		const {wrapper, queryClient} = await open(home(account()), '/settings/calendar')
		queryClient.setQueryData(['google', 'events', '2026-12-21', 'UTC'], {entries: [], calendars: [], missing: []})
		await wrapper.find('[data-calendar="club@example.com"]').setValue(true)
		await flushPromises()
		expect(queryClient.getQueryState(['google', 'events', '2026-12-21', 'UTC'])?.isInvalidated).toBe(true)
	})

	it('say when the account has to be linked again, and offer it first', async () => {
		const {wrapper, sent} = await open(home(account([], {needsRelink: true})), '/settings/calendar')
		expect(wrapper.find('[data-linked] [role="alert"]').text()).toContain('Google no longer accepts this link')
		expect(wrapper.find('[data-link]').text()).toBe('Link again')
		// Its calendars can't be read: they aren't asked for.
		expect(asksFor(sent, '/google/calendars')).toEqual([])
		expect(wrapper.find('[data-calendars]').exists()).toBe(false)
	})

	it('unlink after asking, and say so', async () => {
		const world = home(account())
		const {wrapper, sent} = await open(world, '/settings/calendar')
		await wrapper.find('[data-unlink]').trigger('click')
		expect(dialog(wrapper).text()).toContain('Events that are in your Google calendar stay there.')
		expect(sent).toEqual([])
		await dialog(wrapper).find('[data-unlink-go]').trigger('click')
		await flushPromises()
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['DELETE /google'])
		expect(wrapper.find('[data-linked]').exists()).toBe(false)
		expect(wrapper.find('[data-link]').text()).toBe('Link a Google account')
		expect(toasts()).toEqual(['Your Google account is unlinked.'])
	})

	it('keep the link when Google couldn\'t be told, and say so in the dialog', async () => {
		const {wrapper} = await open(home(account([], {keepsLink: true})), '/settings/calendar')
		await wrapper.find('[data-unlink]').trigger('click')
		await dialog(wrapper).find('[data-unlink-go]').trigger('click')
		await flushPromises()
		expect(dialog(wrapper).find('[role="alert"]').text()).toBe('Google couldn\'t be reached to end the link, so it is kept. Try again in a moment.')
		expect(wrapper.find('[data-linked]').exists()).toBe(true)
		expect(toasts()).toEqual([])
	})

	it('say so on a server that can\'t link accounts', async () => {
		const {wrapper} = await open(home(), '/settings/calendar')
		expect(wrapper.find('[data-unconfigured]').text()).toContain('This server isn\'t set up to link Google accounts.')
		expect(wrapper.find('[data-link]').exists()).toBe(false)
	})
})
