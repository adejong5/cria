import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import QuickAdd from '@/components/tasks/QuickAdd.vue'
import QuickAddBar from '@/components/tasks/QuickAddBar.vue'
import {useToasts} from '@/components/ui/toasts'
import {setNow} from '@/tasks/now'
import {server, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const home = (): World => ({
	zone: 'America/Chicago',
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'Groceries'), taskList(3, 'House'), taskList(4, 'Read only', 0)],
	tasks: [],
	labels: [{id: 7, title: 'Errands'}],
	people: {3: [{id: 1, username: 'robin'}, {id: 2, username: 'sam', name: 'Sam Doe'}]},
})

const queries = (): [typeof VueQueryPlugin, unknown] => [VueQueryPlugin, {queryClient: new QueryClient({defaultOptions: {queries: {retry: false}}})}]

async function line(world: World, props: {list?: number, due?: string, says?: boolean} = {list: 2}) {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const wrapper = mount(QuickAdd, {props: {label: 'Add a task', ...props}, global: {plugins: [queries()]}, attachTo: document.body})
	await flushPromises()
	return {wrapper, sent}
}

async function type(wrapper: VueWrapper, text: string): Promise<void> {
	await wrapper.find('form input').setValue(text)
	await flushPromises()
}

async function add(wrapper: VueWrapper): Promise<void> {
	await wrapper.find('form').trigger('submit')
	await flushPromises()
}

const chips = (wrapper: VueWrapper) => wrapper.findAll('[data-chip]').map(chip => `${chip.attributes('data-chip')}: ${chip.text()}`)
const toasts = () => useToasts().toasts.value.map(toast => toast.text)

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
	// A Friday, a little after noon: on this device's clock, which upstream's
	// parser asks, and where the person is.
	vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 11, 18, 12, 10)})
	// A session that lasts over the midnight one test waits for.
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 2 * 86_400}))
	setNow(new Date('2026-12-18T18:10:00Z'))
	useToasts().toasts.value.forEach(toast => useToasts().dismiss(toast.id))
})

afterEach(() => {
	vi.useRealTimers()
	vi.unstubAllGlobals()
})

describe('the quick-add line', () => {
	it('shows what it understood as chips, and saves it: a time as a time', async () => {
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'Pick up the dry cleaning tomorrow at 5pm @errands @new #House +sam !4')
		expect(chips(wrapper)).toEqual(['due: Tomorrow 5:00 PM', 'list: House', 'priority: P1', 'label: Errands', 'label: new (new label)', 'person: Sam Doe (sam)'])

		await add(wrapper)
		expect(sent).toEqual([
			// Five in the afternoon where the person is, not where the device is.
			{method: 'POST', path: '/projects/3/tasks', body: {title: 'Pick up the dry cleaning', due_date: '2026-12-19T23:00:00.000Z', priority: 4, assignees: [{id: 2}]}},
			{method: 'PUT', path: '/tasks/1/schedule', body: {has_time: true, timezone: 'America/Chicago', rrule: '', repeat_from: 'due'}},
			{method: 'POST', path: '/labels', body: {title: 'new'}},
			{method: 'PUT', path: '/tasks/1/labels/bulk', body: {labels: [{id: 7}, {id: 8}]}},
		])
		expect((wrapper.find('input').element as HTMLInputElement).value).toBe('')
		expect(chips(wrapper)).toEqual([])
		// It went to another list than the one the line is for.
		expect(toasts()).toEqual(['Task added to House'])
	})

	it('saves a date alone as a day, without a time', async () => {
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'Milk tomorrow')
		expect(chips(wrapper)).toEqual(['due: Tomorrow'])
		await add(wrapper)
		expect(sent).toEqual([
			{method: 'POST', path: '/projects/2/tasks', body: {title: 'Milk', due_date: '2026-12-19T06:00:00.000Z'}},
			{method: 'PUT', path: '/tasks/1/schedule', body: {has_time: false, timezone: 'America/Chicago', rrule: '', repeat_from: 'due'}},
		])
		expect(toasts()).toEqual([])
	})

	it('reads a repeat, shows it and saves it with the task\'s schedule', async () => {
		const {wrapper, sent} = await line(home())
		// Today is Friday 18 December.
		await type(wrapper, 'Pay rent every 17th')
		expect(chips(wrapper)).toEqual(['due: 17 Jan 2027', 'repeat: Every month on the 17th'])
		await add(wrapper)
		expect(sent).toEqual([
			{method: 'POST', path: '/projects/2/tasks', body: {title: 'Pay rent', due_date: '2027-01-17T06:00:00.000Z'}},
			{method: 'PUT', path: '/tasks/1/schedule', body: {has_time: false, timezone: 'America/Chicago', rrule: 'FREQ=MONTHLY;BYMONTHDAY=17', repeat_from: 'due'}},
		])
		expect(toasts()).toEqual([])
	})

	it('counts a repeat without a day from the day the line is for', async () => {
		const {wrapper, sent} = await line(home(), {list: 2, due: '2026-12-25'})
		await type(wrapper, 'Bins every week')
		expect(chips(wrapper)).toEqual(['due: Fri 25 Dec', 'repeat: Every Friday'])
		await type(wrapper, 'Pay rent every 17th')
		await add(wrapper)
		expect(sent[0]).toEqual({method: 'POST', path: '/projects/2/tasks', body: {title: 'Pay rent', due_date: '2027-01-17T06:00:00.000Z'}})
	})

	it('takes a repeat back: its words stay in the title, and the date goes with it', async () => {
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'Bins every week')
		expect(chips(wrapper)).toEqual(['due: Today', 'repeat: Every Friday'])
		await wrapper.find('[data-chip="repeat"] button').trigger('click')
		expect(chips(wrapper)).toEqual([])
		await add(wrapper)
		expect(sent).toEqual([{method: 'POST', path: '/projects/2/tasks', body: {title: 'Bins every week'}}])
	})

	it('says that the repeat is missing when it couldn\'t be saved', async () => {
		const {wrapper} = await line({...home(), refuses: path => path.endsWith('/schedule')})
		await type(wrapper, 'Bins every week')
		await add(wrapper)
		await type(wrapper, 'Standup every weekday at 9am')
		await add(wrapper)
		expect(toasts()).toEqual([
			'The task was added, but its day couldn\'t be saved for your time zone. It may show a day off somewhere else. Its repeat wasn\'t saved either: open the task to set it.',
			'The task was added, but its time couldn\'t be saved. It shows as due that day, without a time. Its repeat wasn\'t saved either: open the task to set it.',
		])
	})

	it('takes back what a chip says: the words stay in the title', async () => {
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'Read Tomorrow tomorrow @errands !2')
		await wrapper.find('[data-chip="due"] button').trigger('click')
		expect(chips(wrapper)).toEqual(['priority: P3', 'label: Errands'])
		await wrapper.find('[data-chip="label"] button').trigger('click')
		expect(chips(wrapper)).toEqual(['priority: P3'])
		expect(document.activeElement).toBe(wrapper.find('input').element)
		await add(wrapper)
		expect(sent).toEqual([{method: 'POST', path: '/projects/2/tasks', body: {title: 'Read Tomorrow tomorrow @errands', priority: 2}}])

		// The next line is read anew.
		await type(wrapper, 'Milk tomorrow')
		expect(chips(wrapper)).toEqual(['due: Tomorrow'])
	})

	it('forgets what was taken back when its words are gone from the line', async () => {
		const {wrapper} = await line(home())
		await type(wrapper, 'Read Tomorrow tomorrow #House !2')
		await wrapper.find('[data-chip="due"] button').trigger('click')
		await wrapper.find('[data-chip="list"] button').trigger('click')
		// Typed on: the words are still there, and still words.
		await type(wrapper, 'Read Tomorrow tomorrow #House !2 @errands')
		expect(chips(wrapper)).toEqual(['priority: P3', 'label: Errands'])
		// Typed over, without the line ever being empty: another line, read anew.
		await type(wrapper, 'Milk friday #Groceries')
		expect(chips(wrapper)).toEqual(['due: Today', 'list: Groceries'])
		// Only the date's words went: the list is still words.
		await type(wrapper, 'Read #House monday')
		await wrapper.find('[data-chip="list"] button').trigger('click')
		await type(wrapper, 'Read #House tuesday')
		expect(chips(wrapper)).toEqual(['due: Tuesday'])
	})

	it('reads the shortcuts the account has chosen, or none', async () => {
		const upstream = await line({...home(), style: 'vikunja'})
		await type(upstream.wrapper, 'Milk *errands +House @sam')
		expect(chips(upstream.wrapper)).toEqual(['list: House', 'label: Errands', 'person: Sam Doe (sam)'])
		upstream.wrapper.unmount()

		resetSession()
		const off = await line({...home(), style: 'disabled'})
		await type(off.wrapper, 'Milk tomorrow @errands #House')
		expect(chips(off.wrapper)).toEqual([])
		await add(off.wrapper)
		expect(off.sent).toEqual([{method: 'POST', path: '/projects/2/tasks', body: {title: 'Milk tomorrow @errands #House'}}])
	})

	it('leaves a list it can\'t add to, and someone who can\'t see the list, as words', async () => {
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'Issue #42 #"Read only" +sam')
		expect(chips(wrapper)).toEqual([])
		await add(wrapper)
		expect(sent).toEqual([{method: 'POST', path: '/projects/2/tasks', body: {title: 'Issue #42 #"Read only" +sam'}}])
	})

	it('gives a task the line\'s own day when it says none, and the day it says when it does', async () => {
		const {wrapper, sent} = await line(home(), {list: 1, due: '2026-12-18'})
		await type(wrapper, 'Call the plumber')
		await add(wrapper)
		await type(wrapper, 'Call again monday')
		await add(wrapper)
		expect(sent.filter(each => each.method === 'POST').map(each => (each.body as {due_date: string}).due_date)).toEqual(['2026-12-18T06:00:00.000Z', '2026-12-21T06:00:00.000Z'])
	})

	it('says so when the task was made but its labels weren\'t, and doesn\'t make it twice', async () => {
		const {wrapper, sent} = await line({...home(), refuses: path => path.endsWith('/labels/bulk')})
		await type(wrapper, 'Milk @errands')
		await add(wrapper)
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['POST /projects/2/tasks', 'PUT /tasks/1/labels/bulk'])
		expect((wrapper.find('input').element as HTMLInputElement).value).toBe('')
		expect(toasts()).toEqual(['The task was added, but not all of its labels.'])
	})

	it('counts "in two hours" from now, wherever the device and the person are', async () => {
		// The person is half a world from this device's clock.
		const {wrapper, sent} = await line({...home(), zone: 'Pacific/Auckland'})
		setNow(new Date())
		await type(wrapper, 'Call back in 2 hours')
		const there = new Intl.DateTimeFormat('en-US', {timeZone: 'Pacific/Auckland', hour: 'numeric', minute: '2-digit'}).format(new Date(Date.now() + 2 * 3_600_000)).replace(/\s/g, ' ')
		expect(chips(wrapper).map(chip => chip.replace(/\s/g, ' '))).toEqual([expect.stringContaining(there)])
		await add(wrapper)
		expect(sent[0]).toEqual({method: 'POST', path: '/projects/2/tasks', body: {title: 'Call back', due_date: new Date(Date.now() + 2 * 3_600_000).toISOString()}})
		expect(sent[1]).toMatchObject({body: {has_time: true, timezone: 'Pacific/Auckland'}})
	})

	it('waits for the labels before it saves one, and doesn\'t make a label that is there again', async () => {
		let let_go = () => {}
		const held = new Promise<void>(done => {
			let_go = done
		})
		const {wrapper, sent} = await line({...home(), holds: path => path === '/labels' ? held : undefined})
		await type(wrapper, 'Milk @errands')
		// Not called new while that isn't known.
		expect(chips(wrapper)).toEqual(['label: errands'])
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(sent).toEqual([])
		let_go()
		await flushPromises()
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['POST /projects/2/tasks', 'PUT /tasks/1/labels/bulk'])
		expect(sent[1]!.body).toEqual({labels: [{id: 7}]})
	})

	it('doesn\'t save a task with labels when the labels can\'t be loaded', async () => {
		const {wrapper, sent} = await line({...home(), fails: path => path === '/labels'})
		await type(wrapper, 'Milk @errands')
		await add(wrapper)
		expect(sent).toEqual([])
		expect(wrapper.find('[role="alert"]').text()).toBe('Your labels couldn\'t be loaded, so the task wasn\'t added. Try again, or take the labels out.')
		expect((wrapper.find('form input').element as HTMLInputElement).value).toBe('Milk @errands')
		await type(wrapper, 'Milk')
		await add(wrapper)
		expect(sent.map(each => each.path)).toEqual(['/projects/2/tasks'])
	})

	it('puts a label on once, however often and in whatever case it is written', async () => {
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'Milk @Errands @errands @fresh @Fresh')
		expect(chips(wrapper)).toEqual(['label: Errands', 'label: fresh (new label)'])
		await add(wrapper)
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['POST /projects/2/tasks', 'POST /labels', 'PUT /tasks/1/labels/bulk'])
		expect(sent[0]!.body).toEqual({title: 'Milk'})
		expect(sent[2]!.body).toEqual({labels: [{id: 7}, {id: 8}]})
	})

	it('gives a task to the person of that username, never to one who took it for a name', async () => {
		const world = home()
		world.people![3] = [{id: 1, username: 'robin'}, {id: 9, username: 'mallory', name: 'sam'}, {id: 2, username: 'sam', name: 'Sam Doe'}]
		const {wrapper, sent} = await line(world, {list: 3})
		await type(wrapper, 'Pay the rent +sam')
		expect(chips(wrapper)).toEqual(['person: Sam Doe (sam)'])
		await add(wrapper)
		expect((sent[0]!.body as {assignees: unknown}).assignees).toEqual([{id: 2}])
		// A name is not a way to be found.
		await type(wrapper, 'Pay the rent +"Sam Doe"')
		expect(chips(wrapper)).toEqual([])
	})

	it('waits for the people of the list before it saves a task for one of them', async () => {
		let let_go = () => {}
		const held = new Promise<void>(done => {
			let_go = done
		})
		const {wrapper, sent} = await line({...home(), holds: path => path === '/projects/3/users/search' ? held : undefined})
		await type(wrapper, 'Pay the rent #House +sam')
		expect(chips(wrapper)).toEqual(['list: House'])
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(sent).toEqual([])
		let_go()
		await flushPromises()
		expect(sent).toEqual([{method: 'POST', path: '/projects/3/tasks', body: {title: 'Pay the rent', assignees: [{id: 2}]}}])
	})

	it('doesn\'t save a task for someone when the people of the list can\'t be loaded', async () => {
		const {wrapper, sent} = await line({...home(), fails: path => path.endsWith('/users/search')})
		await type(wrapper, 'Pay the rent +sam')
		await add(wrapper)
		expect(sent).toEqual([])
		expect(wrapper.find('[role="alert"]').text()).toBe('The people of this list couldn\'t be loaded, so the task wasn\'t added. Try again, or take the names out.')
	})

	it('reads the line at the moment it is saved, not when it was typed', async () => {
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'Call back in 2 hours')
		await type(wrapper, 'Water the plants today')
		// Left open over midnight, and a bit: on the device and where the person is.
		vi.setSystemTime(new Date(2026, 11, 19, 0, 30))
		setNow(new Date('2026-12-19T06:30:00Z'))
		await flushPromises()
		expect(chips(wrapper)).toEqual(['due: Today'])
		await add(wrapper)
		expect((sent[0]!.body as {due_date: string}).due_date).toBe('2026-12-19T06:00:00.000Z')
	})

	it('takes the person\'s own label before someone else\'s of the same name', async () => {
		const world = home()
		world.labels = [{id: 5, title: 'errands', created_by: {id: 2}}, {id: 7, title: 'Errands', created_by: {id: 1}}, {id: 9, title: 'shared', created_by: {id: 2}}]
		const {wrapper, sent} = await line(world)
		await type(wrapper, 'Milk @errands @shared')
		expect(chips(wrapper)).toEqual(['label: Errands', 'label: shared'])
		await add(wrapper)
		expect(sent.at(-1)!.body).toEqual({labels: [{id: 7}, {id: 9}]})
	})

	it('holds the line still while it is saved', async () => {
		let let_go = () => {}
		const held = new Promise<void>(done => {
			let_go = done
		})
		const {wrapper, sent} = await line({...home(), holds: path => path === '/labels' ? held : undefined})
		await type(wrapper, 'Milk tomorrow @errands')
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(wrapper.find('form input').attributes('readonly')).toBeDefined()
		await wrapper.find('[data-chip="due"] button').trigger('click')
		expect(chips(wrapper)).toContain('due: Tomorrow')
		let_go()
		await flushPromises()
		expect((sent[0]!.body as {title: string}).title).toBe('Milk')
		expect(wrapper.find('form input').attributes('readonly')).toBeUndefined()
	})

	it('knows a label it has just made, for the next task', async () => {
		let let_go = () => {}
		const world = home()
		const {wrapper, sent} = await line(world)
		await type(wrapper, 'Milk @fresh')
		// From here on the labels are slow to come: asked for again after the task, they aren't back for the next.
		world.holds = path => path === '/labels' ? new Promise<void>(done => {
			let_go = done
		}) : undefined
		await add(wrapper)
		await type(wrapper, 'Bread @Fresh')
		expect(chips(wrapper)).toEqual(['label: fresh'])
		await add(wrapper)
		expect(sent.filter(each => each.path === '/labels')).toHaveLength(1)
		expect(sent.at(-1)!.body).toEqual({labels: [{id: 8}]})
		let_go()
	})

	it('asks for the labels and the list\'s people only when the line has the sign of one', async () => {
		const {wrapper, sent} = await line(home())
		const asked = () => sent.asked.filter(address => address.startsWith('/labels') || address.includes('/users/search')).map(address => address.split('?')[0])
		await type(wrapper, 'Milk tomorrow #House !2')
		expect(asked()).toEqual([])
		await type(wrapper, 'Milk @errands')
		expect(asked()).toEqual(['/labels'])
		await type(wrapper, 'Milk +sam')
		expect(asked()).toEqual(['/labels', '/projects/2/users/search'])
	})

	it('saves "in two hours" as the moment it is, in the hour that comes twice too', async () => {
		// 1:20 in the morning on the night the clocks go back in Chicago, the first time round.
		const now = new Date('2026-11-01T06:20:00Z')
		vi.setSystemTime(now)
		setNow(now)
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'Check the oven in 60 minutes')
		await add(wrapper)
		// 1:20 again, an hour later: not the first 1:20.
		expect((sent[0]!.body as {due_date: string}).due_date).toBe('2026-11-01T07:20:00.000Z')
	})

	it('takes a line that is nothing but shortcuts for a title, in the list the line is for', async () => {
		const {wrapper, sent} = await line(home())
		await type(wrapper, 'tomorrow #House')
		expect(chips(wrapper)).toEqual([])
		await add(wrapper)
		expect(sent).toEqual([{method: 'POST', path: '/projects/2/tasks', body: {title: 'tomorrow #House'}}])
		expect(toasts()).toEqual([])
	})

	it('puts on the labels it could, and says so, when one can\'t be made', async () => {
		const {wrapper, sent} = await line({...home(), refuses: (path, method) => path === '/labels' && method === 'POST'})
		await type(wrapper, 'Milk @errands @fresh')
		await add(wrapper)
		expect(sent.at(-1)).toEqual({method: 'PUT', path: '/tasks/1/labels/bulk', body: {labels: [{id: 7}]}})
		expect(toasts()).toEqual(['The task was added, but not all of its labels.'])
	})

	it('says that the time is missing when a task\'s time couldn\'t be saved', async () => {
		const {wrapper} = await line({...home(), refuses: path => path.endsWith('/schedule')})
		await type(wrapper, 'Milk tomorrow at 5pm')
		await add(wrapper)
		await type(wrapper, 'Bread tomorrow')
		await add(wrapper)
		expect(toasts()).toEqual([
			'The task was added, but its time couldn\'t be saved. It shows as due that day, without a time.',
			'The task was added, but its day couldn\'t be saved for your time zone. It may show a day off somewhere else.',
		])
	})

	it('asks for a list when there is none to add to', async () => {
		const {wrapper} = await line(home(), {})
		await type(wrapper, 'Milk')
		expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined()
		expect(wrapper.text()).toContain('Name a list for it: #Groceries.')
		await type(wrapper, 'Milk #groceries')
		expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined()
		wrapper.unmount()

		// With the shortcuts off a line can't name one.
		resetSession()
		const off = await line({...home(), style: 'disabled'}, {})
		await type(off.wrapper, 'Milk')
		expect(off.wrapper.text()).toContain('There is no list for it here. Open a list and add it there.')
	})
})

describe('quick add from every screen', () => {
	beforeEach(() => {
		// happy-dom has no modal dialogs.
		HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
			this.setAttribute('open', '')
		}
		HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
			this.removeAttribute('open')
		}
	})

	async function bar(path: string, world: World = home()) {
		const sent = server(world)
		await startSession()
		await flushPromises()
		const router = createRouter({history: createMemoryHistory(), routes: [
			{path: '/today', name: 'today', component: {template: '<p>Today</p>'}},
			{path: '/lists/:id', name: 'list', component: {template: '<input data-elsewhere>'}},
		]})
		await router.push(path)
		const wrapper = mount({components: {QuickAddBar}, template: '<RouterView /><QuickAddBar />'}, {global: {plugins: [router, queries()]}, attachTo: document.body})
		await flushPromises()
		return {wrapper, sent}
	}

	const press = async (key: string, at: Element = document.body, more: KeyboardEventInit = {}) => {
		at.dispatchEvent(new KeyboardEvent('keydown', {key, bubbles: true, cancelable: true, ...more}))
		await flushPromises()
	}

	it('opens with Q, adds to the list on screen, and stays open for the next', async () => {
		const {wrapper, sent} = await bar('/lists/3')
		expect(wrapper.find('form').exists()).toBe(false)
		await press('q')
		expect(wrapper.find('dialog').attributes('open')).toBeDefined()
		expect(wrapper.find('form input').attributes('aria-label')).toBe('Add a task to House')

		await type(wrapper, 'Change the bulb')
		await add(wrapper)
		await type(wrapper, 'Milk #Groceries')
		await add(wrapper)
		expect(sent.map(each => each.path)).toEqual(['/projects/3/tasks', '/projects/2/tasks'])
		expect(toasts()).toEqual(['Task added to House', 'Task added to Groceries'])
		expect(wrapper.find('dialog').attributes('open')).toBeDefined()
	})

	it('adds to the inbox where no list is on screen, or one that can\'t be added to', async () => {
		const today = await bar('/today')
		await today.wrapper.find('[data-quick-add]').trigger('click')
		await flushPromises()
		expect(today.wrapper.find('form input').attributes('aria-label')).toBe('Add a task to your inbox')
		await type(today.wrapper, 'Milk')
		await add(today.wrapper)
		expect(today.sent.map(each => each.path)).toEqual(['/projects/1/tasks'])
		expect(toasts()).toEqual(['Task added to your inbox'])
		today.wrapper.unmount()

		resetSession()
		const readOnly = await bar('/lists/4')
		await press('Q')
		expect(readOnly.wrapper.find('form input').attributes('aria-label')).toBe('Add a task to your inbox')
	})

	it('says so when a task wasn\'t added and the bar was closed meanwhile', async () => {
		let let_go = () => {}
		const held = new Promise<void>(done => {
			let_go = done
		})
		const {wrapper} = await bar('/lists/3', {...home(), refuses: () => true, holds: path => path === '/labels' ? held : undefined})
		await press('q')
		await type(wrapper, 'Change the bulb @errands')
		await wrapper.find('form').trigger('submit')
		await wrapper.find('dialog button[aria-label="Close"]').trigger('click')
		await flushPromises()
		expect(wrapper.find('form').exists()).toBe(false)
		let_go()
		await flushPromises()
		expect(toasts()).toEqual(['"Change the bulb @errands" wasn\'t added. Forbidden'])
	})

	it('leaves Q to a field that is typed in, and to a shortcut', async () => {
		const {wrapper} = await bar('/lists/3')
		await press('q', wrapper.find('[data-elsewhere]').element)
		await press('q', document.body, {ctrlKey: true})
		expect(wrapper.find('dialog').attributes('open')).toBeUndefined()
	})
})
