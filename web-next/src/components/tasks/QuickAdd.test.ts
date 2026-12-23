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
		await type(wrapper, 'Pick up the dry cleaning tomorrow at 5pm @errands @new #House +sam !1')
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
		await type(wrapper, 'Read Tomorrow tomorrow @errands !3')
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
		await type(wrapper, 'Read Tomorrow tomorrow #House !3')
		await wrapper.find('[data-chip="due"] button').trigger('click')
		await wrapper.find('[data-chip="list"] button').trigger('click')
		// Typed on: the words are still there, and still words.
		await type(wrapper, 'Read Tomorrow tomorrow #House !3 @errands')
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
		await type(wrapper, 'Milk tomorrow #House !3')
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

describe('the quick-add line, read by the server\'s language model', () => {
	// The model reads "Take the bins out every Tuesday night at 8 in house for sam, remind me an hour before".
	const bins = {
		title: 'Take the bins out', notes: 'The green one this week.', list_id: 3, due_date: '2026-12-22', due_time: '20:00',
		repeat: 'FREQ=WEEKLY;BYDAY=TU', reminders: [3600, 86400], assignees: [{id: 2, username: 'sam', name: 'Sam Doe'}],
		priority: 3, labels: [{id: 7, title: 'Errands'}], left_out: [],
	}
	const withAi = (reads: Record<string, unknown> = bins): World => ({...home(), ai: {ready: true, reads: () => reads}})
	const ask = async (wrapper: VueWrapper) => {
		await wrapper.find('[data-ai="ask"]').trigger('click')
		await flushPromises()
	}
	const value = (wrapper: VueWrapper) => (wrapper.find('form input').element as HTMLInputElement).value

	it('is offered only where the server has a model that answers', async () => {
		const without = await line(home())
		await type(without.wrapper, 'Milk')
		expect(without.wrapper.find('[data-ai]').exists()).toBe(false)
		without.wrapper.unmount()

		resetSession()
		const notReady = await line({...home(), ai: {ready: false}})
		await type(notReady.wrapper, 'Milk')
		expect(notReady.wrapper.find('[data-ai]').exists()).toBe(false)
		notReady.wrapper.unmount()

		resetSession()
		const {wrapper} = await line(withAi())
		expect(wrapper.find('[data-ai="ask"]').attributes('disabled')).toBeDefined()
		await type(wrapper, 'Milk')
		expect(wrapper.find('[data-ai="ask"]').attributes('disabled')).toBeUndefined()
	})

	it('shows what the model read as chips, the line as the title, and saves nothing until it is added', async () => {
		const {wrapper, sent} = await line(withAi())
		await type(wrapper, 'take the bins out every tuesday night at 8 in house for sam, remind me an hour before')
		await ask(wrapper)
		// Asked with the list the line is for, and where the person is.
		expect(sent).toEqual([{method: 'POST', path: '/ai/parse-task', body: {
			text: 'take the bins out every tuesday night at 8 in house for sam, remind me an hour before', list_id: 2, timezone: 'America/Chicago',
		}}])
		expect(value(wrapper)).toBe('Take the bins out')
		expect(chips(wrapper)).toEqual([
			'due: Tuesday 8:00 PM', 'repeat: Every Tuesday', 'reminder: Reminder: 1 hour before it is due', 'reminder: Reminder: 1 day before it is due',
			'list: House', 'priority: P2', 'label: Errands', 'person: Sam Doe (sam)', 'notes: Note: The green one this week.',
		])
		expect(wrapper.find('[data-ai="read"]').text()).toContain('Read by AI. Check it, then add it.')
		// The button to ask is gone while what was read is shown.
		expect(wrapper.find('[data-ai="ask"]').exists()).toBe(false)

		await add(wrapper)
		expect(sent.slice(1)).toEqual([
			{method: 'POST', path: '/projects/3/tasks', body: {
				title: 'Take the bins out', due_date: '2026-12-23T02:00:00.000Z', priority: 3, assignees: [{id: 2}],
				description: '<p>The green one this week.</p>',
				reminders: [{relative_to: 'due_date', relative_period: -3600}, {relative_to: 'due_date', relative_period: -86400}],
			}},
			{method: 'PUT', path: '/tasks/1/schedule', body: {has_time: true, timezone: 'America/Chicago', rrule: 'FREQ=WEEKLY;BYDAY=TU', repeat_from: 'due'}},
			{method: 'PUT', path: '/tasks/1/labels/bulk', body: {labels: [{id: 7}]}},
		])
		expect(value(wrapper)).toBe('')
		expect(chips(wrapper)).toEqual([])
		expect(wrapper.find('[data-ai="read"]').exists()).toBe(false)
		expect(toasts()).toEqual(['Task added to House'])
	})

	it('takes away what a chip stands for, and what hangs on it', async () => {
		const {wrapper, sent} = await line(withAi())
		await type(wrapper, 'bins')
		await ask(wrapper)
		const remove = async (label: string) => {
			await wrapper.find(`button[aria-label="${label}"]`).trigger('click')
			await flushPromises()
		}
		await remove('Remove this reminder')
		await remove('Remove the label Errands')
		await remove('Remove the note')
		await remove('Remove the priority')
		expect(chips(wrapper)).toEqual(['due: Tuesday 8:00 PM', 'repeat: Every Tuesday', 'reminder: Reminder: 1 day before it is due', 'list: House', 'person: Sam Doe (sam)'])
		// Who it is for was checked for that list.
		await remove('Remove the list, and who it is for')
		expect(chips(wrapper)).toEqual(['due: Tuesday 8:00 PM', 'repeat: Every Tuesday', 'reminder: Reminder: 1 day before it is due'])
		// A repeat and a reminder count from the day.
		await remove('Remove the date, with its repeat and its reminders')
		expect(chips(wrapper)).toEqual([])

		// The title can be changed, and is what is saved: in the list the line is for.
		await type(wrapper, 'Take the bins out tomorrow')
		await add(wrapper)
		expect(sent.slice(1)).toEqual([{method: 'POST', path: '/projects/2/tasks', body: {title: 'Take the bins out tomorrow'}}])
	})

	it('makes a task of each thing a sentence names, with what else it says', async () => {
		const several = {title: 'Milk', more_titles: ['Eggs', 'Paper towels', 'Soap'], list_id: 3, priority: 3, left_out: []}
		const {wrapper, sent} = await line(withAi(several))
		await type(wrapper, 'add milk, eggs, paper towels and soap to house, important')
		await ask(wrapper)
		expect(value(wrapper)).toBe('Milk')
		expect(chips(wrapper)).toEqual(['more: Also: Eggs', 'more: Also: Paper towels', 'more: Also: Soap', 'list: House', 'priority: P2'])
		expect(wrapper.find('[data-ai="read"]').text()).toContain('Read by AI as 4 tasks. Check them, then add them.')
		expect(wrapper.find('button[type="submit"]').text()).toBe('Add all 4')

		// One is taken out before they are added.
		await wrapper.find('button[aria-label="Don\'t add Soap"]').trigger('click')
		expect(wrapper.find('button[type="submit"]').text()).toBe('Add all 3')
		await add(wrapper)
		expect(sent.slice(1)).toEqual(['Milk', 'Eggs', 'Paper towels'].map(title => (
			{method: 'POST', path: '/projects/3/tasks', body: {title, priority: 3}}
		)))
		expect(value(wrapper)).toBe('')
		expect(chips(wrapper)).toEqual([])
		expect(toasts()).toEqual(['3 tasks added to House'])
	})

	it('says what the server didn\'t take of the saved ones when a later one fails', async () => {
		let asked = 0
		const {wrapper} = await line({
			...withAi({title: 'Milk', more_titles: ['Eggs'], labels: [{id: 7, title: 'Errands'}], left_out: []}),
			refuses: (path, method) => path.endsWith('/labels/bulk') || (method === 'POST' && path === '/projects/2/tasks' && ++asked === 2),
		})
		await type(wrapper, 'add milk and eggs, errands')
		await ask(wrapper)
		await add(wrapper)
		expect(value(wrapper)).toBe('Eggs')
		expect(toasts()).toEqual(['The task was added, but not all of its labels.'])
	})

	it('names every task that wasn\'t added when the line is gone by then', async () => {
		let go = () => {}
		const waits = new Promise<void>(resolve => {
			go = resolve
		})
		let asked = 0
		const {wrapper} = await line({
			...withAi({title: 'Milk', more_titles: ['Eggs', 'Soap'], left_out: []}),
			holdsChange: path => path === '/projects/2/tasks' ? waits : undefined,
			refuses: (path, method) => method === 'POST' && path === '/projects/2/tasks' && ++asked === 2,
		})
		await type(wrapper, 'add milk, eggs and soap')
		await ask(wrapper)
		await wrapper.find('form').trigger('submit')
		wrapper.unmount()
		go()
		await flushPromises()
		expect(toasts().at(-1)).toMatch(/^"Eggs" and "Soap" weren't added\. One task was added, this one wasn't\./)
	})

	it('says what several lost of their day as it says it of one', async () => {
		const {wrapper} = await line({
			...withAi({title: 'Milk', more_titles: ['Eggs'], due_date: '2026-12-24', left_out: []}),
			refuses: path => path.endsWith('/schedule'),
		})
		await type(wrapper, 'add milk and eggs on thursday')
		await ask(wrapper)
		await add(wrapper)
		expect(toasts()).toEqual(['The tasks were added, but for some of them their day couldn\'t be saved for your time zone. They may show a day off somewhere else.'])
	})

	it('doesn\'t say which of several lost its labels', async () => {
		const {wrapper} = await line({
			...withAi({title: 'Milk', more_titles: ['Eggs'], labels: [{id: 7, title: 'Errands'}], left_out: []}),
			refuses: path => path.endsWith('/labels/bulk'),
		})
		await type(wrapper, 'add milk and eggs, errands')
		await ask(wrapper)
		await add(wrapper)
		expect(value(wrapper)).toBe('')
		expect(toasts()).toEqual(['Some of the tasks were added without all of their labels.'])
	})

	it('keeps what is not saved yet when one of several can\'t be added', async () => {
		let asked = 0
		const {wrapper, sent} = await line({
			...withAi({title: 'Milk', more_titles: ['Eggs', 'Soap'], left_out: []}),
			refuses: (path, method) => method === 'POST' && path === '/projects/2/tasks' && ++asked === 2,
		})
		await type(wrapper, 'add milk, eggs and soap')
		await ask(wrapper)
		await add(wrapper)
		expect(sent.slice(1).map(each => (each.body as {title: string}).title)).toEqual(['Milk', 'Eggs'])
		// Milk is saved and gone; Eggs is in the line, Soap still follows.
		expect(value(wrapper)).toBe('Eggs')
		expect(chips(wrapper)).toEqual(['more: Also: Soap'])
		expect(wrapper.find('[role="alert"]').text()).toContain('One task was added, this one wasn\'t.')
		// No way back to the whole sentence: Milk would be added again.
		expect(wrapper.find('[data-ai="back"]').exists()).toBe(false)

		await add(wrapper)
		expect(sent.slice(3).map(each => (each.body as {title: string}).title)).toEqual(['Eggs', 'Soap'])
		expect(value(wrapper)).toBe('')
	})

	it('goes back to what was typed, read the quick way', async () => {
		const {wrapper, sent} = await line(withAi())
		await type(wrapper, 'Milk tomorrow #House')
		await ask(wrapper)
		expect(value(wrapper)).toBe('Take the bins out')
		await wrapper.find('[data-ai="back"]').trigger('click')
		await flushPromises()
		expect(value(wrapper)).toBe('Milk tomorrow #House')
		expect(chips(wrapper)).toEqual(['due: Tomorrow', 'list: House'])
		expect(wrapper.find('[data-ai="read"]').exists()).toBe(false)
		expect(wrapper.find('[data-ai="ask"]').exists()).toBe(true)
		await add(wrapper)
		expect(sent[1]).toEqual({method: 'POST', path: '/projects/3/tasks', body: {title: 'Milk', due_date: '2026-12-19T06:00:00.000Z'}})
	})

	it('drops what was read when the line is cleared', async () => {
		const {wrapper} = await line(withAi())
		await type(wrapper, 'bins')
		await ask(wrapper)
		await type(wrapper, '')
		expect(chips(wrapper)).toEqual([])
		expect(wrapper.find('[data-ai="read"]').exists()).toBe(false)
		await type(wrapper, 'Milk tomorrow')
		expect(chips(wrapper)).toEqual(['due: Tomorrow'])
	})

	it('says what the model understood and couldn\'t use', async () => {
		const {wrapper} = await line(withAi({title: 'Eggs', left_out: ['list_id', 'repeat', 'assignees']}))
		await type(wrapper, 'eggs in the garage list every blue moon for kim')
		await ask(wrapper)
		expect(wrapper.find('[data-ai="read"]').text()).toContain('It couldn\'t use the list, the repeat and who it is for it understood.')
		expect(chips(wrapper)).toEqual([])
	})

	it('reads a day without a time, a rule it has no words for, and goes to the day the line is for without one', async () => {
		const {wrapper, sent} = await line(withAi({title: 'Rent', due_date: '2027-01-01', repeat: 'FREQ=MONTHLY;BYSETPOS=-1;BYDAY=MO,TU,WE,TH,FR', priority: 0}), {list: 2, due: '2026-12-18'})
		await type(wrapper, 'rent on the last working day of every month')
		await ask(wrapper)
		expect(chips(wrapper)).toEqual(['due: 1 Jan 2027', 'repeat: Repeats'])
		await add(wrapper)
		expect(sent.slice(1)).toEqual([
			{method: 'POST', path: '/projects/2/tasks', body: {title: 'Rent', due_date: '2027-01-01T06:00:00.000Z'}},
			{method: 'PUT', path: '/tasks/1/schedule', body: {has_time: false, timezone: 'America/Chicago', rrule: 'FREQ=MONTHLY;BYSETPOS=-1;BYDAY=MO,TU,WE,TH,FR', repeat_from: 'due'}},
		])

		// Nothing said about a day, on Today's line: due today, as a line that is typed.
		resetSession()
		const today = await line(withAi({title: 'Call mom'}), {list: 2, due: '2026-12-18'})
		await type(today.wrapper, 'call mom')
		await ask(today.wrapper)
		expect(chips(today.wrapper)).toEqual([])
		await add(today.wrapper)
		expect(today.sent[1]).toEqual({method: 'POST', path: '/projects/2/tasks', body: {title: 'Call mom', due_date: '2026-12-18T06:00:00.000Z'}})
	})

	it('keeps the line, and says so, when the model gives no answer', async () => {
		const {wrapper, sent} = await line({...withAi(), refuses: path => path === '/ai/parse-task'})
		await type(wrapper, 'Milk tomorrow')
		await ask(wrapper)
		expect(wrapper.find('[role="alert"]').text()).toBe('The server has a problem. Try again in a moment. You can still add it the way it is typed.')
		expect(value(wrapper)).toBe('Milk tomorrow')
		expect(chips(wrapper)).toEqual(['due: Tomorrow'])
		await add(wrapper)
		expect(sent[1]).toEqual({method: 'POST', path: '/projects/2/tasks', body: {title: 'Milk', due_date: '2026-12-19T06:00:00.000Z'}})
		expect(wrapper.find('[role="alert"]').exists()).toBe(false)
	})

	it('can\'t be changed or added while the model reads', async () => {
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {wrapper, sent} = await line({...withAi(), holdsChange: path => path === '/ai/parse-task' ? waits : undefined})
		await type(wrapper, 'bins')
		await wrapper.find('[data-ai="ask"]').trigger('click')
		await flushPromises()
		expect(wrapper.find('form input').attributes('readonly')).toBeDefined()
		expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined()
		await add(wrapper)
		expect(sent).toEqual([])
		letGo()
		await flushPromises()
		expect(value(wrapper)).toBe('Take the bins out')
		expect(wrapper.find('form input').attributes('readonly')).toBeUndefined()
	})
})

describe('the quick-add line, said aloud', () => {
	/** Stands in for the browser's microphone and recorder. `refused` is the person saying no. */
	const made: {stop(): void}[] = []
	function microphone(refused = false, silent = false) {
		const tracks = [{stop: vi.fn()}]
		made.length = 0
		class Recorder {
			static isTypeSupported = (kind: string) => kind === 'audio/webm;codecs=opus'
			state = 'inactive'
			mimeType: string
			ondataavailable: ((event: {data: Blob}) => void) | null = null
			onstop: (() => void) | null = null
			constructor(_stream: unknown, options?: {mimeType?: string}) {
				this.mimeType = options?.mimeType ?? ''
				made.push(this)
			}
			start() {
				this.state = 'recording'
			}
			stop() {
				this.state = 'inactive'
				this.ondataavailable?.({data: new Blob(silent ? [] : ['some audio'], {type: this.mimeType})})
				this.onstop?.()
			}
		}
		vi.stubGlobal('MediaRecorder', Recorder)
		vi.stubGlobal('navigator', {
			...navigator,
			mediaDevices: {
				getUserMedia: refused
					? () => Promise.reject(new DOMException('no', 'NotAllowedError'))
					: () => Promise.resolve({getTracks: () => tracks}),
			},
		})
		return tracks[0]!.stop
	}
	const hearing = (hears: string, ready = true): World => ({...home(), ai: {ready, hears, reads: () => ({title: 'Take the bins out', due_date: '2026-12-22', due_time: '20:00'})}})
	const tap = async (wrapper: VueWrapper) => {
		await wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
	}
	const value = (wrapper: VueWrapper) => (wrapper.find('form input').element as HTMLInputElement).value

	it('has a microphone only where the server writes down what is said and the browser can record', async () => {
		// A browser that can't record.
		const cannot = await line(hearing('milk'))
		expect(cannot.wrapper.find('[data-ai="mic"]').exists()).toBe(false)
		cannot.wrapper.unmount()

		microphone()
		resetSession()
		const noSpeech = await line({...home(), ai: {ready: true}})
		expect(noSpeech.wrapper.find('[data-ai="mic"]').exists()).toBe(false)
		expect(noSpeech.wrapper.find('[data-ai="ask"]').exists()).toBe(true)
		noSpeech.wrapper.unmount()

		resetSession()
		const {wrapper} = await line(hearing('milk'))
		expect(wrapper.find('[data-ai="mic"]').attributes('aria-label')).toBe('Say it')
	})

	it('listens, has the server write it down, and has the model read it', async () => {
		const stopped = microphone()
		const {wrapper, sent} = await line(hearing('take the bins out tuesday night at 8'))
		await tap(wrapper)
		expect(wrapper.find('[data-ai="mic"]').attributes('aria-label')).toBe('Stop, I\'m done')
		expect(wrapper.find('[data-ai="mic"]').attributes('aria-pressed')).toBe('true')
		expect(wrapper.find('[data-ai="listening"]').text()).toBe('Listening. Tap the microphone again when you are done.')
		// Nothing is added while it listens.
		expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined()
		expect(sent).toEqual([])

		await tap(wrapper)
		expect(stopped).toHaveBeenCalled()
		expect(sent).toEqual([
			{method: 'POST', path: '/ai/transcribe', body: {clip: {kind: 'audio/webm;codecs=opus', size: 10}}},
			{method: 'POST', path: '/ai/parse-task', body: {text: 'take the bins out tuesday night at 8', list_id: 2, timezone: 'America/Chicago'}},
		])
		expect(value(wrapper)).toBe('Take the bins out')
		expect(chips(wrapper)).toEqual(['due: Tuesday 8:00 PM'])
		expect(wrapper.find('[data-ai="listening"]').exists()).toBe(false)
		// Going back gives what was heard, to change by hand.
		await wrapper.find('[data-ai="back"]').trigger('click')
		expect(value(wrapper)).toBe('take the bins out tuesday night at 8')
	})

	it('puts what was heard after what the line has, read the quick way where there is no model', async () => {
		microphone()
		const {wrapper, sent} = await line(hearing('tomorrow', false))
		expect(wrapper.find('[data-ai="ask"]').exists()).toBe(false)
		await type(wrapper, 'Milk')
		await tap(wrapper)
		await tap(wrapper)
		expect(sent.map(each => each.path)).toEqual(['/ai/transcribe'])
		expect(value(wrapper)).toBe('Milk tomorrow')
		expect(chips(wrapper)).toEqual(['due: Tomorrow'])
	})

	it('stops listening, and takes what was said, when the browser ends the recording by itself', async () => {
		microphone()
		const {wrapper} = await line(hearing('take the bins out', false))
		await tap(wrapper)
		expect(wrapper.find('[data-ai="mic"]').attributes('aria-pressed')).toBe('true')
		// The microphone is unplugged.
		made[0]?.stop()
		await flushPromises()
		expect(wrapper.find('[data-ai="mic"]').attributes('aria-pressed')).toBe('false')
		expect(wrapper.find('[data-ai="listening"]').exists()).toBe(false)
		expect(value(wrapper)).toBe('take the bins out')
	})

	it('says so when the microphone may not be used', async () => {
		microphone(true)
		const {wrapper, sent} = await line(hearing('milk'))
		await tap(wrapper)
		expect(wrapper.find('[role="alert"]').text()).toBe('The microphone is blocked for this site. Allow it in the browser\'s settings, then try again.')
		expect(wrapper.find('[data-ai="mic"]').attributes('aria-pressed')).toBe('false')
		expect(sent).toEqual([])
	})

	it('says so when nothing was heard, and when it couldn\'t be written down', async () => {
		microphone()
		const silent = await line(hearing(''))
		await tap(silent.wrapper)
		await tap(silent.wrapper)
		expect(silent.wrapper.find('[role="alert"]').text()).toBe('Nothing was heard. Try again, a little closer to the microphone.')
		expect(silent.sent.map(each => each.path)).toEqual(['/ai/transcribe'])
		silent.wrapper.unmount()

		resetSession()
		const {wrapper, sent} = await line({...hearing('milk'), refuses: path => path === '/ai/transcribe'})
		await type(wrapper, 'Eggs')
		await tap(wrapper)
		await tap(wrapper)
		expect(wrapper.find('[role="alert"]').text()).toBe('The server has a problem. Try again in a moment. You can type it instead.')
		expect(value(wrapper)).toBe('Eggs')
		expect(sent.map(each => each.path)).toEqual(['/ai/transcribe'])
	})

	it('adds nothing while it listens, however the line is sent', async () => {
		microphone()
		const {wrapper, sent} = await line(hearing('tomorrow', false))
		await type(wrapper, 'Milk')
		await tap(wrapper)
		// Not by the button, which is off: by the form itself.
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(sent).toEqual([])
		expect(value(wrapper)).toBe('Milk')
		await tap(wrapper)
		expect(value(wrapper)).toBe('Milk tomorrow')
	})

	it('sends nothing for a clip with nothing in it, and says that nothing was heard', async () => {
		microphone(false, true)
		const {wrapper, sent} = await line(hearing('never asked'))
		await tap(wrapper)
		await tap(wrapper)
		expect(sent).toEqual([])
		expect(wrapper.find('[role="alert"]').text()).toBe('Nothing was heard. Try again, a little closer to the microphone.')
	})

	it('asks the model nothing when the line went away while what was said was written down', async () => {
		microphone()
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {wrapper, sent} = await line({...hearing('milk'), holdsChange: path => path === '/ai/transcribe' ? waits : undefined})
		await tap(wrapper)
		await tap(wrapper)
		wrapper.unmount()
		letGo()
		await flushPromises()
		expect(sent.map(each => each.path)).toEqual(['/ai/transcribe'])
	})

	it('doesn\'t listen when a task is being added by the time the browser lets it', async () => {
		const stopped = microphone()
		// The browser asks the person, and waits for them.
		let allow = () => {}
		const asked = new Promise<void>(resolve => {
			allow = resolve
		})
		const tracks = {getTracks: () => [{stop: stopped}]}
		vi.stubGlobal('navigator', {...navigator, mediaDevices: {getUserMedia: () => asked.then(() => tracks)}})
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {wrapper} = await line({...hearing('milk', false), holdsChange: path => path === '/projects/2/tasks' ? waits : undefined})
		await type(wrapper, 'Milk')
		await tap(wrapper)
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		allow()
		await flushPromises()
		expect(stopped).toHaveBeenCalledOnce()
		expect(wrapper.find('[data-ai="mic"]').attributes('aria-pressed')).toBe('false')
		expect(wrapper.find('[data-ai="listening"]').exists()).toBe(false)
		letGo()
		await flushPromises()
	})

	it('lets the microphone go when the line goes away while it listens', async () => {
		const stopped = microphone()
		const {wrapper, sent} = await line(hearing('milk'))
		await tap(wrapper)
		expect(stopped).not.toHaveBeenCalled()
		wrapper.unmount()
		expect(stopped).toHaveBeenCalled()
		await flushPromises()
		expect(sent).toEqual([])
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
