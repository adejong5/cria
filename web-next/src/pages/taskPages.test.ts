import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import {useToasts} from '@/components/ui/toasts'
import {FOLDED_KEY, resetFolded} from '@/tasks/folded'
import ListPage from '@/pages/ListPage.vue'
import TodayPage from '@/pages/TodayPage.vue'
import UpcomingPage from '@/pages/UpcomingPage.vue'
import {resetDoneShown} from '@/tasks/doneShown'
import {setNow} from '@/tasks/now'
import {resetSorts, SORTS_KEY} from '@/tasks/sorts'
import {server, type StoredTask, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const routes = [
	{path: '/inbox', name: 'inbox', component: ListPage},
	{path: '/today', name: 'today', component: TodayPage},
	{path: '/upcoming', name: 'upcoming', component: UpcomingPage},
	{path: '/lists/:id', name: 'list', component: ListPage},
	// A row links to its task.
	{path: '/tasks/:id', name: 'task', component: TodayPage},
]

async function open(path: string, world: World) {
	const sent = server(world)
	// The screens are shown once the account is loaded (PersonGate, in the layout).
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes})
	await router.push(path)
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const wrapper = mount(router.currentRoute.value.matched[0]!.components!.default as typeof ListPage, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent}
}

function task(id: number, title: string, more: Partial<StoredTask> = {}): StoredTask {
	return {id, title, project_id: 2, position: id * 100, ...more}
}

/** The rows shown, each as "title {due} @list". */
function shown(wrapper: VueWrapper, within = 'section'): string[] {
	return wrapper.findAll(`${within} li[data-task]`).map(row => {
		const due = row.find('[data-due]')
		const list = row.find('[data-list]')
		return row.find('a').text() + (due.exists() ? ` {${due.text()}}` : '') + (list.exists() ? ` @${list.text()}` : '')
	})
}

/** Waits for what is asked behind a list that already shows. */
async function settled(): Promise<void> {
	for (let turn = 0; turn < 6; turn++) {
		await flushPromises()
	}
}

function row(wrapper: VueWrapper, title: string) {
	return wrapper.findAll('li[data-task]').find(each => each.find('a').text() === title)!
}

async function check(wrapper: VueWrapper, title: string, done = true): Promise<void> {
	await row(wrapper, title).find('input[type="checkbox"]').setValue(done)
	await flushPromises()
}

async function sortBy(wrapper: VueWrapper, label: string): Promise<void> {
	await wrapper.findAll('select option').find(option => option.text() === label)!.setValue()
	await flushPromises()
}

const toasts = () => useToasts().toasts.value.map(toast => toast.text)

async function undo(): Promise<void> {
	const toast = useToasts().toasts.value.find(each => each.action?.label === 'Undo')!
	useToasts().act(toast.id)
	await flushPromises()
}

const groceries = (): World => ({
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'Groceries'), taskList(3, 'Work')],
	tasks: [
		task(1, 'Milk', {due_date: '2026-12-18T00:00:00Z'}),
		task(2, 'Bread', {priority: 4}),
		task(3, 'Apples', {due_date: '2026-12-19T17:00:00Z', priority: 2}),
		task(4, 'Done already', {done: true, done_at: '2026-12-17T10:00:00Z'}),
		task(5, 'Report', {project_id: 3}),
	],
	schedules: {3: {has_time: true, timezone: 'UTC'}},
})

beforeEach(() => {
	localStorage.clear()
	resetSorts()
	resetDoneShown()
	resetFolded()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
	setNow(new Date('2026-12-18T18:00:00Z'))
	// Toasts outlive a test: none is left for the next.
	useToasts().toasts.value.forEach(toast => useToasts().dismiss(toast.id))
})

afterEach(() => vi.unstubAllGlobals())

describe('a list\'s tasks', () => {
	it('shows the open tasks in the list\'s own order, a time only on a task that has one', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		expect(wrapper.find('h1').text()).toBe('Groceries')
		expect(shown(wrapper)).toEqual(['Milk {Today}', 'Bread', 'Apples {Tomorrow 5:00 PM}'])
		// The manual order is asked of the list's list view, and the schedules with commas between the ids.
		expect(sent.asked.some(address => address.startsWith('/projects/2/views/102/tasks?') && address.includes('sort_by=position'))).toBe(true)
		expect(sent.asked.filter(address => address.startsWith('/tasks/schedules')).map(decodeURIComponent)).toEqual(['/tasks/schedules?task_ids=1,2,3'])
		// Finished tasks aren't asked for until they are wanted.
		expect(sent.asked.some(address => decodeURIComponent(address).includes('done = true'))).toBe(false)
	})

	it('is the inbox at its own address', async () => {
		const {wrapper} = await open('/inbox', {...groceries(), tasks: [task(9, 'Sort this', {project_id: 1})]})
		expect(wrapper.find('h1').text()).toBe('Inbox')
		expect(shown(wrapper)).toEqual(['Sort this'])
		expect(wrapper.find('form input').attributes('aria-label')).toBe('Add a task to your inbox')
	})

	it('says so when the list isn\'t there, or has nothing', async () => {
		const missing = await open('/lists/99', groceries())
		expect(missing.wrapper.find('h1').text()).toBe('This list isn\'t here')
		missing.wrapper.unmount()

		const empty = await open('/lists/2', {...groceries(), tasks: []})
		expect(empty.wrapper.find('h2').text()).toBe('No tasks here yet')
	})

	it('shows the lists of a group, which has no tasks of its own', async () => {
		const world = groceries()
		world.lists.push(taskList(4, 'Shops'), {...taskList(5, 'Corner shop'), parent_project_id: 4, position: 200}, {...taskList(6, 'Bakery'), parent_project_id: 4, position: 100})
		world.groups = [4]
		const {wrapper} = await open('/lists/4', world)
		expect(wrapper.find('h1').text()).toBe('Shops')
		expect(wrapper.findAll('[data-group-lists] a').map(each => each.text())).toEqual(['Bakery', 'Corner shop'])
		expect(wrapper.find('form').exists()).toBe(false)
		wrapper.unmount()

		const empty = await open('/lists/4', {...groceries(), lists: [...groceries().lists, taskList(4, 'Shops')], groups: [4]})
		expect(empty.wrapper.find('[data-group-lists]').text()).toBe('A group, with no lists in it yet.')
	})

	it('says so when the tasks can\'t be loaded', async () => {
		const {wrapper} = await open('/lists/2', {...groceries(), fails: path => path.endsWith('/tasks')})
		expect(wrapper.find('[role="alert"]').text()).toBe('The server has a problem. Try again in a moment.')
	})

	it('keeps the tasks that are loaded when asking for them again fails', async () => {
		const world = groceries()
		const {wrapper} = await open('/lists/2', world)
		world.fails = path => path.endsWith('/tasks')
		await check(wrapper, 'Bread')
		expect(wrapper.find('[role="alert"]').text()).toBe('The server has a problem. Try again in a moment.')
		expect(shown(wrapper)).toEqual(['Milk {Today}', 'Apples {Tomorrow 5:00 PM}'])
		expect(wrapper.findAll('button').some(button => button.text() === 'Show completed')).toBe(true)
	})

	it('keeps the part that is loaded when the next part can\'t be', async () => {
		const world: World = {...groceries(), perPage: 2}
		const {wrapper} = await open('/lists/2', world)
		world.fails = path => path.endsWith('/tasks')
		await wrapper.findAll('button').find(button => button.text() === 'Show more')!.trigger('click')
		await flushPromises()
		expect(wrapper.find('[role="alert"]').exists()).toBe(true)
		expect(shown(wrapper)).toHaveLength(2)
		expect(wrapper.findAll('button').some(button => button.text() === 'Show more')).toBe(true)
	})

	it('sorts by what is chosen, and remembers it for that list and person only', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		expect(wrapper.findAll('[data-handle]')).toHaveLength(3)

		await sortBy(wrapper, 'A to Z')
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Apples', 'Bread', 'Milk'])
		// Only the manual order has handles to move by.
		expect(wrapper.findAll('[data-handle]')).toHaveLength(0)
		expect(sent.asked.at(-2)).toContain('/projects/2/tasks?')

		await sortBy(wrapper, 'Priority')
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Bread', 'Apples', 'Milk'])
		await sortBy(wrapper, 'Due date')
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Milk', 'Apples', 'Bread'])

		expect(JSON.parse(localStorage.getItem(SORTS_KEY)!)).toEqual({'1:2': 'due'})
		wrapper.unmount()

		// As after a reload: the choice is still there, and another list has its own.
		resetSorts()
		const again = await open('/lists/2', groceries())
		expect((again.wrapper.find('select').element as HTMLSelectElement).value).toBe('due')
		again.wrapper.unmount()
		const other = await open('/lists/3', groceries())
		expect((other.wrapper.find('select').element as HTMLSelectElement).value).toBe('manual')
	})

	it('checks a task off in one tap, and takes it back', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		await check(wrapper, 'Bread')
		expect(shown(wrapper)).toEqual(['Milk {Today}', 'Apples {Tomorrow 5:00 PM}'])
		expect(sent).toEqual([{method: 'PATCH', path: '/tasks/2', body: [{op: 'replace', path: '/done', value: true}]}])
		expect(toasts()).toEqual(['Task completed'])

		await undo()
		expect(shown(wrapper)).toEqual(['Milk {Today}', 'Bread', 'Apples {Tomorrow 5:00 PM}'])
		expect(sent.at(-1)).toEqual({method: 'PATCH', path: '/tasks/2', body: [{op: 'replace', path: '/done', value: false}]})
	})

	it('says on the row when a repeat\'s rule gives no next date', async () => {
		const world = groceries()
		world.schedules![1] = {has_time: false, timezone: 'UTC', rrule: 'FREQ=MONTHLY;BYMONTHDAY=31', rule_stalled: true}
		const {wrapper} = await open('/lists/2', world)
		const mark = row(wrapper, 'Milk').find('[data-mark="repeats"]')
		expect(mark.attributes('aria-label')).toBe('Repeats, but its rule gives no next date')
		expect(mark.attributes('data-warns')).toBeDefined()
	})

	it('asks again for the schedules the server hasn\'t worked out, and only those, a few times', async () => {
		const world = groceries()
		world.schedules![1] = {has_time: false, timezone: 'UTC', rrule: 'FREQ=MONTHLY;BYMONTHDAY=31', rule_stalled: true}
		world.unsettledFor = 2
		const {wrapper, sent} = await open('/lists/2', world)
		// The list shows without waiting for that: the repeat is marked, the warning comes after.
		expect(row(wrapper, 'Milk').find('[data-mark="repeats"]').exists()).toBe(true)
		await settled()
		const asked = sent.asked.filter(address => address.startsWith('/tasks/schedules')).map(address => new URLSearchParams(address.split('?')[1]).get('task_ids'))
		expect(asked).toEqual(['1,2,3', '1', '1'])
		expect(row(wrapper, 'Milk').find('[data-mark="repeats"]').attributes('data-warns')).toBeDefined()
	})

	it('gives up asking after a few times, and marks the repeat without a warning', async () => {
		const world = groceries()
		world.schedules![1] = {has_time: false, timezone: 'UTC', rrule: 'FREQ=DAILY'}
		world.unsettledFor = 99
		const {wrapper, sent} = await open('/lists/2', world)
		await settled()
		expect(sent.asked.filter(address => address.startsWith('/tasks/schedules'))).toHaveLength(4)
		expect(row(wrapper, 'Milk').find('[data-mark="repeats"]').attributes('aria-label')).toBe('Repeats')
	})

	// A browser takes the keyboard from a row that is moved in the page; here that is done by hand.
	describe('the keyboard after a move with it', () => {
		async function moved(then: (handle: HTMLElement) => void) {
			const {wrapper} = await open('/lists/2', groceries())
			const handle = row(wrapper, 'Milk').find('[data-handle]').element as HTMLElement
			handle.focus()
			await row(wrapper, 'Milk').find('[data-handle]').trigger('keydown', {key: 'ArrowDown'})
			then(handle)
			// The row is drawn in its new place only now.
			await flushPromises()
			expect(shown(wrapper).slice(0, 2)).toEqual(['Bread', 'Milk {Today}'])
			return row(wrapper, 'Milk').find('[data-handle]').element
		}

		afterEach(() => {
			vi.restoreAllMocks()
		})

		it('is given back to the handle when the move took it', async () => {
			const handle = await moved(handle => handle.blur())
			expect(document.activeElement).toBe(handle)
		})

		it('stays where the person went meanwhile', async () => {
			let field: HTMLElement | null = null
			await moved(() => {
				field = document.querySelector<HTMLElement>('input[aria-label^="Add a task"]')
				field?.focus()
			})
			expect(field).not.toBeNull()
			expect(document.activeElement).toBe(field)
		})

		it('isn\'t taken back when what the person went to is left', async () => {
			let field: HTMLElement | null = null
			await moved(() => {
				field = document.querySelector<HTMLElement>('input[aria-label^="Add a task"]')
				field?.focus()
				field?.blur()
			})
			expect(field).not.toBeNull()
			expect(document.activeElement?.hasAttribute('data-handle')).toBe(false)
		})

		it('isn\'t given back after a tap elsewhere', async () => {
			await moved(handle => {
				document.body.dispatchEvent(new Event('pointerdown', {bubbles: true}))
				handle.blur()
			})
			expect(document.activeElement?.hasAttribute('data-handle')).toBe(false)
		})

		it('isn\'t given back a while later', async () => {
			await moved(handle => {
				const now = Date.now()
				vi.spyOn(Date, 'now').mockReturnValue(now + 3000)
				handle.blur()
			})
			expect(document.activeElement?.hasAttribute('data-handle')).toBe(false)
		})
	})

	it('moves a repeating task on to its next date, and takes that back too', async () => {
		const world = groceries()
		world.schedules![1] = {has_time: false, timezone: 'UTC', rrule: 'FREQ=DAILY'}
		const {wrapper, sent} = await open('/lists/2', world)
		expect(row(wrapper, 'Milk').find('[data-mark="repeats"]').attributes('aria-label')).toBe('Repeats')

		await check(wrapper, 'Milk')
		expect(shown(wrapper)).toEqual(['Milk {Tomorrow}', 'Bread', 'Apples {Tomorrow 5:00 PM}'])
		expect(toasts()).toEqual(['Done. Next: Tomorrow'])
		// It kept its place in the manual order: moving it down a step puts it between its neighbours.
		await row(wrapper, 'Milk').find('[data-handle]').trigger('keydown', {key: 'ArrowDown'})
		await flushPromises()
		expect(sent.at(-1)).toEqual({method: 'PUT', path: '/tasks/1/position', body: {position: 250, project_view_id: 102}})
		await row(wrapper, 'Milk').find('[data-handle]').trigger('keydown', {key: 'ArrowUp'})
		await flushPromises()

		await undo()
		expect(shown(wrapper)).toEqual(['Milk {Today}', 'Bread', 'Apples {Tomorrow 5:00 PM}'])
		expect(sent.at(-1)?.body).toEqual([
			{op: 'replace', path: '/done', value: false},
			{op: 'add', path: '/due_date', value: '2026-12-18T00:00:00Z'},
			{op: 'add', path: '/start_date', value: null},
			{op: 'add', path: '/end_date', value: null},
			{op: 'add', path: '/reminders', value: null},
		])
	})

	it('puts a task back when the server won\'t check it off, and says so', async () => {
		const {wrapper} = await open('/lists/2', {...groceries(), refuses: () => true})
		await check(wrapper, 'Bread')
		expect(shown(wrapper)).toEqual(['Milk {Today}', 'Bread', 'Apples {Tomorrow 5:00 PM}'])
		expect((row(wrapper, 'Bread').find('input').element as HTMLInputElement).checked).toBe(false)
		expect(toasts()).toEqual(['Forbidden'])
	})

	it('shows the finished tasks below when they are wanted, and reopens one', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		expect(wrapper.find('ul[aria-label="Completed tasks"]').exists()).toBe(false)

		await wrapper.findAll('button').find(button => button.text() === 'Show completed')!.trigger('click')
		await flushPromises()
		expect(shown(wrapper, 'ul[aria-label="Completed tasks"]')).toEqual(['Done already'])

		// One checked off now joins them at once, at the top.
		await check(wrapper, 'Bread')
		expect(shown(wrapper, 'ul[aria-label="Completed tasks"]')).toEqual(['Bread', 'Done already'])
		expect(shown(wrapper, 'ul[aria-label="Open tasks"]')).toEqual(['Milk {Today}', 'Apples {Tomorrow 5:00 PM}'])

		await check(wrapper, 'Done already', false)
		expect(shown(wrapper, 'ul[aria-label="Open tasks"]').map(each => each.split(' {')[0])).toContain('Done already')
		expect(sent.at(-1)).toEqual({method: 'PATCH', path: '/tasks/4', body: [{op: 'replace', path: '/done', value: false}]})
		// No toast for reopening: only for the two checked off.
		expect(toasts()).toEqual(['Task completed'])

		// The choice is kept: the next list shows its finished tasks too.
		wrapper.unmount()
		resetDoneShown()
		const again = await open('/lists/2', groceries())
		expect(again.wrapper.find('ul[aria-label="Completed tasks"]').exists()).toBe(true)
	})

	it('moves a task with the arrow keys on its handle, and keeps the keyboard there', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		await row(wrapper, 'Milk').find('[data-handle]').trigger('keydown', {key: 'ArrowDown'})
		await flushPromises()
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Bread', 'Milk', 'Apples'])
		expect(sent).toEqual([{method: 'PUT', path: '/tasks/1/position', body: {position: 250, project_view_id: 102}}])
		expect(document.activeElement).toBe(row(wrapper, 'Milk').find('[data-handle]').element)
		expect(wrapper.find('p[aria-live="polite"]').text()).toBe('Milk is now 2 of 3.')

		// The first can't go further up: nothing is sent.
		await row(wrapper, 'Bread').find('[data-handle]').trigger('keydown', {key: 'ArrowUp'})
		await flushPromises()
		expect(sent).toHaveLength(1)
	})

	it('moves a task by dragging it onto the upper or lower edge of another', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		const target = row(wrapper, 'Apples')
		target.element.getBoundingClientRect = () => ({top: 100, height: 40} as DOMRect)

		await row(wrapper, 'Milk').trigger('dragstart')
		await target.trigger('dragover', {clientY: 135})
		await target.trigger('drop')
		await flushPromises()
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Bread', 'Apples', 'Milk'])
		expect(sent.at(-1)).toEqual({method: 'PUT', path: '/tasks/1/position', body: {position: 300 + 2 ** 16, project_view_id: 102}})

		const bread = row(wrapper, 'Bread')
		bread.element.getBoundingClientRect = () => ({top: 100, height: 40} as DOMRect)
		await row(wrapper, 'Milk').trigger('dragstart')
		await bread.trigger('dragover', {clientY: 105})
		await bread.trigger('drop')
		await flushPromises()
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Milk', 'Bread', 'Apples'])
	})

	it('puts a task back when the server refuses the move, and says so', async () => {
		const {wrapper} = await open('/lists/2', {...groceries(), refuses: path => path.endsWith('/position')})
		await row(wrapper, 'Milk').find('[data-handle]').trigger('keydown', {key: 'ArrowDown'})
		await flushPromises()
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Milk', 'Bread', 'Apples'])
		expect(wrapper.find('p[aria-live="polite"]').text()).toBe('Milk couldn\'t be moved, and is back where it was.')
		expect(toasts()).toEqual(['Forbidden'])
	})

	it('says so for each of several quick moves, not only the last', async () => {
		// The server refuses the first move and takes the second.
		let moves = 0
		const {wrapper} = await open('/lists/2', {...groceries(), refuses: path => path.endsWith('/position') && ++moves === 1})
		const handle = row(wrapper, 'Milk').find('[data-handle]')
		void handle.trigger('keydown', {key: 'ArrowDown'})
		await handle.trigger('keydown', {key: 'ArrowDown'})
		await flushPromises()
		expect(moves).toBe(2)
		expect(toasts()).toEqual(['Forbidden'])
		// Both presses came before the page had moved, so both asked for the same place: the second got it.
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Bread', 'Milk', 'Apples'])
	})

	it('asks for the list again once, after the last of a move and a check that overlap', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		const asked = () => sent.asked.filter(address => address.startsWith('/projects/2/views/102/tasks?')).length
		expect(asked()).toBe(1)
		void row(wrapper, 'Milk').find('[data-handle]').trigger('keydown', {key: 'ArrowDown'})
		await check(wrapper, 'Apples')
		expect(sent.map(each => `${each.method} ${each.path}`).sort()).toEqual(['PATCH /tasks/3', 'PUT /tasks/1/position'])
		// Not once for each: the first to settle would have asked without the other, and its row would jump.
		expect(asked()).toBe(2)
		expect(shown(wrapper)).toEqual(['Bread', 'Milk {Today}'])
	})

	it('says so when an undo doesn\'t work, while another task is checked off', async () => {
		let changes = 0
		// Checked off, then the undo refused, then another checked off.
		const {wrapper} = await open('/lists/2', {...groceries(), refuses: () => ++changes === 2})
		await check(wrapper, 'Bread')
		const toast = useToasts().toasts.value.find(each => each.action?.label === 'Undo')!
		useToasts().act(toast.id)
		await check(wrapper, 'Milk')
		expect(toasts()).toContain('Forbidden')
		expect(shown(wrapper)).toEqual(['Apples {Tomorrow 5:00 PM}'])
	})

	it('adds a task, and keeps what was typed when the server won\'t take it', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		await wrapper.find('form input').setValue('  Eggs ')
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(sent).toEqual([{method: 'POST', path: '/projects/2/tasks', body: {title: 'Eggs'}}])
		expect(shown(wrapper)[0]).toBe('Eggs')
		expect((wrapper.find('form input').element as HTMLInputElement).value).toBe('')
		wrapper.unmount()

		const refused = await open('/lists/2', {...groceries(), refuses: () => true})
		await refused.wrapper.find('form input').setValue('Eggs')
		await refused.wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(refused.wrapper.find('form [role="alert"]').text()).toBe('Forbidden')
		expect((refused.wrapper.find('form input').element as HTMLInputElement).value).toBe('Eggs')
	})

	it('has no line to add to a list that is archived', async () => {
		const world = groceries()
		world.lists[1] = {...taskList(2, 'Groceries'), is_archived: true}
		const {wrapper} = await open('/lists/2', world)
		expect(shown(wrapper)).toHaveLength(3)
		expect(wrapper.find('form').exists()).toBe(false)
	})

	it('only shows the tasks of a list the person can\'t change', async () => {
		const world = groceries()
		world.lists[1] = taskList(2, 'Groceries', 0)
		const {wrapper} = await open('/lists/2', world)
		expect(shown(wrapper)).toHaveLength(3)
		expect(wrapper.find('form').exists()).toBe(false)
		expect(wrapper.findAll('[data-handle]')).toHaveLength(0)
		expect(wrapper.findAll('input[type="checkbox"]').every(box => (box.element as HTMLInputElement).disabled)).toBe(true)
	})

	it('loads a long list a part at a time', async () => {
		const world = {...groceries(), perPage: 2}
		const {wrapper, sent} = await open('/lists/2', world)
		expect(shown(wrapper)).toHaveLength(2)
		await wrapper.findAll('button').find(button => button.text() === 'Show more')!.trigger('click')
		await flushPromises()
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Milk', 'Bread', 'Apples'])
		expect(wrapper.findAll('button').some(button => button.text() === 'Show more')).toBe(false)
		expect(sent.asked.filter(address => address.startsWith('/tasks/schedules')).map(decodeURIComponent)).toEqual(['/tasks/schedules?task_ids=1,2', '/tasks/schedules?task_ids=3'])
	})

	it('doesn\'t say how many tasks there are while only part of the list is loaded', async () => {
		const {wrapper} = await open('/lists/2', {...groceries(), perPage: 2})
		await row(wrapper, 'Milk').find('[data-handle]').trigger('keydown', {key: 'ArrowDown'})
		await flushPromises()
		expect(wrapper.find('p[aria-live="polite"]').text()).toBe('Milk is now number 2.')
	})

	it('marks what a task has', async () => {
		const world = groceries()
		world.tasks[0] = task(1, 'Milk', {
			description: '<p>The blue one</p>',
			comment_count: 2,
			attachments: [{}],
			related_tasks: {subtask: [{done: true}, {done: false}]},
			labels: [{id: 1, title: 'errands', hex_color: 'ff0000'}],
			// Two people can have the same name.
			assignees: [{id: 1, username: 'robin'}, {id: 2, username: 'sam', name: 'Sam'}, {id: 3, username: 'sam2', name: 'Sam'}],
		})
		const {wrapper} = await open('/lists/2', world)
		const milk = row(wrapper, 'Milk')
		expect(milk.findAll('[data-mark]').map(mark => mark.attributes('aria-label'))).toEqual(['1 of 2 subtasks done', 'Has notes', '2 comments', '1 attachment'])
		expect(milk.find('[data-label]').text()).toBe('errands')
		expect(milk.find('[data-people]').attributes('aria-label')).toBe('Assigned to robin, Sam, Sam')
		expect(milk.findAll('[data-people] span').map(each => each.text())).toEqual(['R', 'S', 'S'])
		expect(row(wrapper, 'Bread').findAll('[data-mark], [data-label], [data-people]')).toHaveLength(0)
	})
})

describe('Today', () => {
	/** Tasks around "today" for someone in Honolulu, where it is still the 17th at this time. */
	const honolulu = (): World => ({
		zone: 'Pacific/Honolulu',
		inbox: 1,
		lists: [taskList(1, 'Inbox'), taskList(2, 'Groceries'), taskList(3, 'Shared', 0)],
		tasks: [
			task(1, 'All day today', {project_id: 1, due_date: '2026-12-17T10:00:00Z'}),
			task(2, 'At half past nine', {due_date: '2026-12-18T07:30:00Z', priority: 4}),
			// Midnight of the 18th in Berlin: the 17th in Honolulu by the clock, but not by what was meant.
			task(3, 'Tomorrow, saved in Berlin', {project_id: 1, due_date: '2026-12-17T23:00:00Z'}),
			task(4, 'Two days late', {project_id: 1, due_date: '2026-12-15T10:00:00Z'}),
			task(5, 'No date', {project_id: 1}),
			task(6, 'Made elsewhere', {project_id: 1, due_date: '2026-12-18T02:00:00Z'}),
			task(7, 'Someone else\'s', {project_id: 3, due_date: '2026-12-17T10:00:00Z', assignees: [{id: 2, username: 'sam'}]}),
			task(8, 'Mine in a shared list', {project_id: 3, due_date: '2026-12-17T10:00:00Z', assignees: [{id: 1, username: 'robin'}]}),
			task(9, 'In three days', {due_date: '2026-12-21T03:00:00Z'}),
			task(10, 'Finished', {project_id: 1, due_date: '2026-12-17T10:00:00Z', done: true}),
		],
		schedules: {
			1: {has_time: false, timezone: 'Pacific/Honolulu'},
			2: {has_time: true, timezone: 'Pacific/Honolulu'},
			3: {has_time: false, timezone: 'Europe/Berlin'},
			4: {has_time: false, timezone: 'Pacific/Honolulu'},
			7: {has_time: false, timezone: 'Pacific/Honolulu'},
			8: {has_time: false, timezone: 'Pacific/Honolulu'},
			9: {has_time: true, timezone: 'Pacific/Honolulu'},
			10: {has_time: false, timezone: 'Pacific/Honolulu'},
		},
	})

	beforeEach(() => setNow(new Date('2026-12-18T06:20:00Z')))

	it('shows what is late and what is due today where the person is', async () => {
		const {wrapper, sent} = await open('/today', honolulu())
		expect(wrapper.find('header p').text()).toBe('Thu 17 Dec')
		expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Overdue', 'Today'])
		expect(shown(wrapper, 'section section:nth-of-type(1)')).toEqual(['Two days late {Tue 15 Dec}'])
		expect(shown(wrapper, 'section section:nth-of-type(2)')).toEqual([
			'At half past nine {9:30 PM} @Groceries',
			'All day today',
			'Made elsewhere',
			'Mine in a shared list @Shared',
		])
		// Asked once each, in the account's time zone from the start: what is overdue, and what is due today.
		// Each is asked for a day's worth more than its days, so that no task without a time is missed.
		const asked = sent.asked.filter(address => address.startsWith('/tasks?')).map(address => new URL(address, 'http://x').searchParams.get('filter')).sort()
		expect(asked).toEqual([
			'done = false && due_date < \'2026-12-18T12:00:00.000Z\'',
			'done = false && due_date >= \'2026-12-16T08:00:00.000Z\' && due_date < \'2026-12-19T12:00:00.000Z\'',
		])
	})

	it('marks a task late: on a past day, or from the minute its time has passed', async () => {
		const {wrapper} = await open('/today', honolulu())
		const late = (title: string) => row(wrapper, title).find('[data-due]').classes().includes('text-danger')
		expect(late('Two days late')).toBe(true)
		expect(late('At half past nine')).toBe(false)
		setNow(new Date('2026-12-18T07:31:00Z'))
		await flushPromises()
		expect(late('At half past nine')).toBe(true)
	})

	it('has no headings on a day with nothing late, and can\'t check off what the person may only read', async () => {
		const world = honolulu()
		world.tasks = world.tasks.filter(each => each.id !== 4)
		const {wrapper} = await open('/today', world)
		expect(wrapper.findAll('h2')).toHaveLength(0)
		// With no heading, nothing points at one: the list names itself.
		expect(wrapper.find('section section').attributes('aria-labelledby')).toBeUndefined()
		expect(wrapper.find('section section ul').attributes('aria-label')).toBe('Due today')
		expect((row(wrapper, 'Mine in a shared list').find('input').element as HTMLInputElement).disabled).toBe(true)
		expect((row(wrapper, 'All day today').find('input').element as HTMLInputElement).disabled).toBe(false)
	})

	it('has no "Overdue" for a long day with nothing late', async () => {
		const world = honolulu()
		world.tasks = world.tasks.filter(each => each.id !== 4)
		// Parts of two: the question for what is overdue has more to give, all of it today's.
		world.perPage = 2
		const {wrapper, sent} = await open('/today', world)
		expect(wrapper.findAll('h2')).toHaveLength(0)
		expect(wrapper.findAll('button').filter(button => button.text() === 'Show more')).toHaveLength(1)
		expect(sent.asked.filter(address => address.startsWith('/tasks?') && address.includes('page=2'))).toEqual([])
	})

	it('checks a task off and takes it away, with a way back', async () => {
		const {wrapper} = await open('/today', honolulu())
		await check(wrapper, 'All day today')
		expect(shown(wrapper).some(each => each.startsWith('All day today'))).toBe(false)
		expect(toasts()).toEqual(['Task completed'])
		await undo()
		expect(shown(wrapper).some(each => each.startsWith('All day today'))).toBe(true)
	})

	it('adds a task that is due today, as a day and not a time, in the inbox', async () => {
		const {wrapper, sent} = await open('/today', honolulu())
		await wrapper.find('form input').setValue('Call the plumber')
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(sent).toEqual([
			{method: 'POST', path: '/projects/1/tasks', body: {title: 'Call the plumber', due_date: '2026-12-17T10:00:00.000Z'}},
			{method: 'PUT', path: '/tasks/11/schedule', body: {has_time: false, timezone: 'Pacific/Honolulu', rrule: '', repeat_from: 'due'}},
		])
		expect(shown(wrapper)).toContain('Call the plumber')
	})

	it('doesn\'t make the task twice when only its day couldn\'t be saved', async () => {
		const {wrapper, sent} = await open('/today', {...honolulu(), refuses: path => path.endsWith('/schedule')})
		await wrapper.find('form input').setValue('Call the plumber')
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		// It is there, the line is empty for the next one, and what went wrong is said.
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['POST /projects/1/tasks', 'PUT /tasks/11/schedule'])
		expect(shown(wrapper)).toContain('Call the plumber')
		expect((wrapper.find('form input').element as HTMLInputElement).value).toBe('')
		expect(wrapper.find('form [role="alert"]').exists()).toBe(false)
		expect(toasts()).toEqual(['The task was added, but its day couldn\'t be saved for your time zone. It may show a day off somewhere else.'])
	})

	it('shows what is due today without waiting for all that is overdue', async () => {
		const world = honolulu()
		// A long list of overdue tasks, and pages of two.
		for (let id = 20; id < 30; id++) {
			world.tasks.push(task(id, `Old ${id}`, {project_id: 1, due_date: '2026-12-01T10:00:00Z'}))
		}
		world.perPage = 6
		const {wrapper} = await open('/today', world)
		expect(shown(wrapper, 'section section:nth-of-type(1)')).toHaveLength(6)
		expect(shown(wrapper, 'section section:nth-of-type(2)').map(each => each.split(/ [{@]/)[0])).toEqual(['At half past nine', 'All day today', 'Made elsewhere', 'Mine in a shared list'])

		// The rest of what is overdue is a button away, under its own heading.
		await wrapper.find('section section:nth-of-type(1)').findAll('button').find(button => button.text() === 'Show more')!.trigger('click')
		await flushPromises()
		expect(shown(wrapper, 'section section:nth-of-type(1)')).toHaveLength(11)
	})

	it('can load the rest of what is overdue when none of the first part is the person\'s own', async () => {
		const sam = [{id: 2, username: 'sam'}]
		const {wrapper} = await open('/today', {
			zone: 'Pacific/Honolulu',
			inbox: 1,
			lists: [taskList(1, 'Inbox')],
			tasks: [
				task(1, 'Sam\'s, long ago', {project_id: 1, due_date: '2026-12-01T10:00:00Z', assignees: sam}),
				task(2, 'Sam\'s too', {project_id: 1, due_date: '2026-12-02T10:00:00Z', assignees: sam}),
				task(3, 'Mine, and late', {project_id: 1, due_date: '2026-12-03T10:00:00Z'}),
			],
			perPage: 2,
		})
		// Nothing to show yet, and not the empty day either: there is more to ask for.
		expect(shown(wrapper)).toEqual([])
		expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Overdue'])
		await wrapper.findAll('button').find(button => button.text() === 'Show more')!.trigger('click')
		await flushPromises()
		expect(shown(wrapper)).toEqual(['Mine, and late {Thu 3 Dec}'])
		expect(wrapper.findAll('button').some(button => button.text() === 'Show more')).toBe(false)
	})

	it('shows what is due today while what is overdue is still on its way', async () => {
		let answer = () => undefined as void
		const held = new Promise<void>(resolve => {
			answer = resolve
		})
		const {wrapper} = await open('/today', {...honolulu(), holds: (path, filter) => path === '/tasks' && !filter.includes('>=') ? held : undefined})
		expect(shown(wrapper).map(each => each.split(/ [{@]/)[0])).toEqual(['At half past nine', 'All day today', 'Made elsewhere', 'Mine in a shared list'])
		expect(wrapper.findAll('[role="status"]').map(each => each.text())).toEqual(['Loading what is overdue…'])

		answer()
		await flushPromises()
		expect(shown(wrapper)[0]).toBe('Two days late {Tue 15 Dec}')
		expect(wrapper.find('[role="status"]').exists()).toBe(false)
	})

	it('still shows what is due today when what is overdue can\'t be loaded', async () => {
		// The two are told apart by their filters: only the one for what is overdue has no lower end.
		const {wrapper} = await open('/today', {...honolulu(), fails: (path, filter) => path === '/tasks' && !filter.includes('>=')})
		expect(wrapper.findAll('[role="alert"]').map(each => each.text())).toEqual(['The server has a problem. Try again in a moment.'])
		expect(shown(wrapper).map(each => each.split(/ [{@]/)[0])).toEqual(['At half past nine', 'All day today', 'Made elsewhere', 'Mine in a shared list'])
	})

	it('celebrates a day with nothing left', async () => {
		const {wrapper} = await open('/today', {...honolulu(), tasks: []})
		expect(wrapper.find('h2').text()).toBe('Nothing left for today')
	})

	it('turns the page at midnight', async () => {
		const {wrapper} = await open('/today', honolulu())
		expect(shown(wrapper).some(each => each.startsWith('Tomorrow, saved in Berlin'))).toBe(false)
		// Midnight in Honolulu is 10:00 UTC.
		setNow(new Date('2026-12-18T10:00:30Z'))
		await flushPromises()
		expect(wrapper.find('header p').text()).toBe('Fri 18 Dec')
		expect(shown(wrapper, 'section section:nth-of-type(2)')).toEqual(['Tomorrow, saved in Berlin'])
		expect(shown(wrapper, 'section section:nth-of-type(1)').map(each => each.split(' {')[0])).toEqual(['Two days late', 'At half past nine', 'All day today', 'Made elsewhere', 'Mine in a shared list'])
	})
})

describe('Upcoming', () => {
	it('shows what is due after today, day by day', async () => {
		const {wrapper} = await open('/upcoming', {
			zone: 'Pacific/Honolulu',
			inbox: 1,
			lists: [taskList(1, 'Inbox'), taskList(2, 'Groceries')],
			tasks: [
				task(1, 'Today\'s', {due_date: '2026-12-17T10:00:00Z'}),
				task(2, 'Tomorrow, saved in Berlin', {project_id: 1, due_date: '2026-12-17T23:00:00Z'}),
				task(3, 'In three days at five', {due_date: '2026-12-21T03:00:00Z'}),
				task(4, 'In three days', {project_id: 1, due_date: '2026-12-20T10:00:00Z'}),
				task(5, 'Next year', {project_id: 1, due_date: '2027-01-04T10:00:00Z'}),
				task(6, 'Someone else\'s', {due_date: '2026-12-20T10:00:00Z', assignees: [{id: 2, username: 'sam'}]}),
			],
			schedules: {
				1: {has_time: false, timezone: 'Pacific/Honolulu'},
				2: {has_time: false, timezone: 'Europe/Berlin'},
				3: {has_time: true, timezone: 'Pacific/Honolulu'},
				4: {has_time: false, timezone: 'Pacific/Honolulu'},
				5: {has_time: false, timezone: 'Pacific/Honolulu'},
			},
		})
		setNow(new Date('2026-12-18T06:20:00Z'))
		await flushPromises()
		expect(wrapper.findAll('section[data-day]').map(day => [day.find('h2').text(), ...shown(day as unknown as VueWrapper, '')])).toEqual([
			['Tomorrow · Fri 18 Dec', 'Tomorrow, saved in Berlin'],
			['Sunday · 20 Dec', 'In three days at five {5:00 PM} @Groceries', 'In three days'],
			['Monday · 4 Jan 2027', 'Next year'],
		])
	})

	it('keeps the tasks that are loaded when asking for them again fails', async () => {
		const world: World = {inbox: 1, lists: [taskList(1, 'Inbox')], tasks: [
			task(1, 'Later', {project_id: 1, due_date: '2026-12-20T10:00:00Z'}),
			task(2, 'Later still', {project_id: 1, due_date: '2026-12-21T10:00:00Z'}),
		]}
		const {wrapper} = await open('/upcoming', world)
		world.fails = path => path === '/tasks'
		await check(wrapper, 'Later')
		expect(wrapper.find('[role="alert"]').exists()).toBe(true)
		expect(shown(wrapper).map(each => each.split(' {')[0])).toEqual(['Later still'])
	})

	it('says so when nothing is coming up', async () => {
		const {wrapper} = await open('/upcoming', {inbox: 1, lists: [taskList(1, 'Inbox')], tasks: []})
		expect(wrapper.find('h2').text()).toBe('Nothing coming up')
	})
})

describe('subtasks', () => {
	/** The rows shown, each indented as deep as it is under others. */
	const drawn = (wrapper: VueWrapper, within = 'section') => wrapper.findAll(`${within} li[data-task]`).map(each => '  '.repeat(Number(each.attributes('data-depth'))) + each.find('a').text())
	const said = (wrapper: VueWrapper) => wrapper.find('p[aria-live="polite"]').text()
	const relations = (sent: {method: string, path: string, body: unknown}[]) => sent.filter(each => each.path.includes('/relations')).map(each => `${each.method} ${each.path}${each.body ? ' ' + JSON.stringify(each.body) : ''}`)
	const at = (on: Element) => {
		on.getBoundingClientRect = () => ({top: 100, height: 40} as DOMRect)
	}
	const key = async (wrapper: VueWrapper, title: string, which: string) => {
		await row(wrapper, title).find('[data-handle]').trigger('keydown', {key: which})
		await flushPromises()
	}

	it('show under their parent, however the list is sorted, and are folded away with it', async () => {
		const world = groceries()
		world.parents = {3: [1]}
		const {wrapper} = await open('/lists/2', world)
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', 'Bread'])
		expect(row(wrapper, 'Milk').find('[data-mark="subtasks"]').attributes('aria-label')).toBe('0 of 1 subtask done')
		// Under its parent, it doesn't name it.
		expect(row(wrapper, 'Apples').find('[data-parent]').exists()).toBe(false)

		await sortBy(wrapper, 'A to Z')
		expect(drawn(wrapper)).toEqual(['Bread', 'Milk', '  Apples'])
		await sortBy(wrapper, 'Due date')
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', 'Bread'])

		const fold = row(wrapper, 'Milk').find('[data-fold]')
		expect(fold.attributes()).toMatchObject({'aria-expanded': 'true', 'aria-label': 'Hide the subtasks of Milk'})
		await fold.trigger('click')
		expect(drawn(wrapper)).toEqual(['Milk', 'Bread'])
		expect(row(wrapper, 'Milk').find('[data-fold]').attributes()).toMatchObject({'aria-expanded': 'false', 'aria-label': 'Show the 1 subtask of Milk'})
		expect(localStorage.getItem(FOLDED_KEY)).toBe('[1]')
		// A task with nothing under it has nothing to fold.
		expect(row(wrapper, 'Bread').find('[data-fold]').exists()).toBe(false)
		await row(wrapper, 'Milk').find('[data-fold]').trigger('click')
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', 'Bread'])
	})

	it('show in their own list with a link to a parent that is in another', async () => {
		const world = groceries()
		world.parents = {5: [1]}
		const {wrapper} = await open('/lists/3', world)
		expect(drawn(wrapper)).toEqual(['Report'])
		const parent = row(wrapper, 'Report').find('[data-parent]')
		expect(parent.text()).toBe('↳ Milk')
		expect(parent.attributes()).toMatchObject({href: '/tasks/1', 'aria-label': 'Subtask of Milk'})
		// And the parent counts it, in its own list.
		wrapper.unmount()
		const there = await open('/lists/2', world)
		expect(drawn(there.wrapper)).toEqual(['Milk', 'Bread', 'Apples'])
		expect(row(there.wrapper, 'Milk').find('[data-mark="subtasks"]').text()).toBe('0/1')
	})

	it('are made and taken out again with the arrow keys on a task\'s handle', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		// Nothing is above the first to go under, and it is under nothing.
		await key(wrapper, 'Milk', 'ArrowRight')
		await key(wrapper, 'Milk', 'ArrowLeft')
		expect(sent).toEqual([])

		await key(wrapper, 'Bread', 'ArrowRight')
		expect(relations(sent)).toEqual(['POST /tasks/2/relations {"other_task_id":1,"relation_kind":"parenttask"}'])
		expect(drawn(wrapper)).toEqual(['Milk', '  Bread', 'Apples'])
		expect(said(wrapper)).toBe('Bread is now a subtask of Milk.')
		expect(row(wrapper, 'Milk').find('[data-mark="subtasks"]').text()).toBe('0/1')

		// Apples goes under the task above it among those it is beside: Milk, not Bread.
		await key(wrapper, 'Apples', 'ArrowRight')
		expect(drawn(wrapper)).toEqual(['Milk', '  Bread', '  Apples'])
		// And then under Bread, a level deeper.
		await key(wrapper, 'Apples', 'ArrowRight')
		expect(drawn(wrapper)).toEqual(['Milk', '  Bread', '    Apples'])
		expect(relations(sent).slice(1)).toEqual([
			'POST /tasks/3/relations {"other_task_id":1,"relation_kind":"parenttask"}',
			// The new parent first, and then the old one is given up.
			'POST /tasks/3/relations {"other_task_id":2,"relation_kind":"parenttask"}',
			'DELETE /tasks/3/relations/parenttask/1',
		])

		// Out again: to beside what it was under.
		await key(wrapper, 'Apples', 'ArrowLeft')
		expect(drawn(wrapper)).toEqual(['Milk', '  Bread', '  Apples'])
		await key(wrapper, 'Bread', 'ArrowLeft')
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', 'Bread'])
		expect(said(wrapper)).toBe('Bread is no longer a subtask of Milk.')
		expect(relations(sent).at(-1)).toBe('DELETE /tasks/2/relations/parenttask/1')
	})

	it('move among the subtasks they are beside', async () => {
		const world = groceries()
		world.parents = {2: [1], 3: [1]}
		const {wrapper, sent} = await open('/lists/2', world)
		expect(drawn(wrapper)).toEqual(['Milk', '  Bread', '  Apples'])
		await key(wrapper, 'Bread', 'ArrowDown')
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', '  Bread'])
		expect(sent).toEqual([{method: 'PUT', path: '/tasks/2/position', body: {position: 300 + 2 ** 16, project_view_id: 102}}])
		expect(said(wrapper)).toBe('Bread is now 2 of 2.')
		// The only task at the top has nowhere to go.
		await key(wrapper, 'Milk', 'ArrowDown')
		expect(sent).toHaveLength(1)
	})

	it('are made by dropping a task onto the middle of another, and taken out by dropping it beside one', async () => {
		const {wrapper, sent} = await open('/lists/2', groceries())
		at(row(wrapper, 'Apples').element)
		await row(wrapper, 'Milk').trigger('dragstart')
		await row(wrapper, 'Apples').trigger('dragover', {clientY: 120})
		expect(row(wrapper, 'Apples').classes()).toContain('bg-primary-soft')
		await row(wrapper, 'Apples').trigger('drop')
		await flushPromises()
		expect(relations(sent)).toEqual(['POST /tasks/1/relations {"other_task_id":3,"relation_kind":"parenttask"}'])
		expect(drawn(wrapper)).toEqual(['Bread', 'Apples', '  Milk'])
		expect(said(wrapper)).toBe('Milk is now a subtask of Apples.')

		// A task doesn't go under what is under it.
		at(row(wrapper, 'Milk').element)
		await row(wrapper, 'Apples').trigger('dragstart')
		await row(wrapper, 'Milk').trigger('dragover', {clientY: 120})
		await row(wrapper, 'Milk').trigger('drop')
		await flushPromises()
		expect(relations(sent)).toHaveLength(1)

		// Dropped at the upper edge of a task at the top: beside it, and out from under its parent.
		at(row(wrapper, 'Bread').element)
		await row(wrapper, 'Milk').trigger('dragstart')
		await row(wrapper, 'Bread').trigger('dragover', {clientY: 105})
		await row(wrapper, 'Bread').trigger('drop')
		await flushPromises()
		expect(relations(sent).at(-1)).toBe('DELETE /tasks/1/relations/parenttask/3')
		expect(sent.at(-1)).toEqual({method: 'PUT', path: '/tasks/1/position', body: {position: 100, project_view_id: 102}})
		expect(drawn(wrapper)).toEqual(['Milk', 'Bread', 'Apples'])
	})

	it('are put back, and it is said, when the server won\'t have it', async () => {
		const {wrapper} = await open('/lists/2', {...groceries(), refuses: path => path.endsWith('/relations')})
		await key(wrapper, 'Bread', 'ArrowRight')
		await settled()
		expect(drawn(wrapper)).toEqual(['Milk', 'Bread', 'Apples'])
		expect(said(wrapper)).toBe('Bread couldn\'t be moved, and is back where it was.')
		expect(toasts()).toEqual(['Forbidden'])
	})

	it('leave a parent that is in another list when they are moved: a move leaves one parent, or none', async () => {
		const world = groceries()
		world.tasks.push(task(6, 'Slides', {project_id: 3}))
		world.parents = {5: [1]}
		const {wrapper, sent} = await open('/lists/3', world)
		expect(drawn(wrapper)).toEqual(['Report', 'Slides'])
		// Out from under Milk, which isn't shown here.
		await key(wrapper, 'Report', 'ArrowLeft')
		expect(relations(sent)).toEqual(['DELETE /tasks/5/relations/parenttask/1'])
		expect(said(wrapper)).toBe('Report is no longer a subtask of Milk.')
		expect(row(wrapper, 'Report').find('[data-parent]').exists()).toBe(false)

		// Under another task here: the parent elsewhere is given up for it.
		world.parents = {6: [1]}
		wrapper.unmount()
		const again = await open('/lists/3', world)
		await key(again.wrapper, 'Slides', 'ArrowRight')
		expect(relations(again.sent)).toEqual([
			'POST /tasks/6/relations {"other_task_id":5,"relation_kind":"parenttask"}',
			'DELETE /tasks/6/relations/parenttask/1',
		])
		expect(drawn(again.wrapper)).toEqual(['Report', '  Slides'])
		expect(world.parents).toEqual({6: [5]})
	})

	it('give up every other parent when they are moved, also several from the classic app', async () => {
		const world = groceries()
		// Apples is under Milk and under Report, which is in another list.
		world.parents = {3: [1, 5]}
		const {wrapper, sent} = await open('/lists/2', world)
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', 'Bread'])
		await key(wrapper, 'Apples', 'ArrowLeft')
		expect(relations(sent)).toEqual(['DELETE /tasks/3/relations/parenttask/1', 'DELETE /tasks/3/relations/parenttask/5'])
		expect(drawn(wrapper)).toEqual(['Milk', 'Bread', 'Apples'])
		expect(row(wrapper, 'Apples').find('[data-parent]').exists()).toBe(false)
	})

	it('stay under their parent when they can\'t go under another', async () => {
		const world = {...groceries(), parents: {3: [1]} as Record<number, number[]>, refuses: (path: string, method: string) => method === 'POST' && path.includes('/relations')}
		const {wrapper, sent} = await open('/lists/2', world)
		// Apples, onto the middle of Bread.
		at(row(wrapper, 'Bread').element)
		await row(wrapper, 'Apples').trigger('dragstart')
		await row(wrapper, 'Bread').trigger('dragover', {clientY: 120})
		await row(wrapper, 'Bread').trigger('drop')
		await settled()
		// The old parent wasn't given up for one it couldn't have: it is back where it was.
		expect(relations(sent)).toEqual(['POST /tasks/3/relations {"other_task_id":2,"relation_kind":"parenttask"}'])
		expect(world.parents).toEqual({3: [1]})
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', 'Bread'])
		expect(said(wrapper)).toBe('Apples couldn\'t be moved, and is back where it was.')
	})

	it('aren\'t moved to a place when they couldn\'t go under the task that is there, and that is said once', async () => {
		const world = {...groceries(), parents: {3: [1]} as Record<number, number[]>, refuses: (path: string) => path.includes('/relations')}
		const {wrapper, sent} = await open('/lists/2', world)
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', 'Bread'])
		// Bread, dropped at the lower edge of Apples: beside it, under Milk.
		at(row(wrapper, 'Apples').element)
		await row(wrapper, 'Bread').trigger('dragstart')
		await row(wrapper, 'Apples').trigger('dragover', {clientY: 135})
		await row(wrapper, 'Apples').trigger('drop')
		await settled()
		expect(sent.map(each => each.path)).toEqual(['/tasks/2/relations'])
		expect(toasts()).toEqual(['Forbidden'])
		expect(drawn(wrapper)).toEqual(['Milk', '  Apples', 'Bread'])
	})

	it('are shown again under a task they are put under, where its subtasks were folded away', async () => {
		const world = {...groceries(), parents: {3: [1]} as Record<number, number[]>}
		const {wrapper} = await open('/lists/2', world)
		await row(wrapper, 'Milk').find('[data-fold]').trigger('click')
		expect(drawn(wrapper)).toEqual(['Milk', 'Bread'])
		await key(wrapper, 'Bread', 'ArrowRight')
		expect(drawn(wrapper)).toEqual(['Milk', '  Bread', '  Apples'])
	})

	it('keep a parent that is in another list when they are only put at another place', async () => {
		const world = groceries()
		// Bread is under Report, which is in another list.
		world.parents = {2: [5]}
		const {wrapper, sent} = await open('/lists/2', world)
		expect(drawn(wrapper)).toEqual(['Milk', 'Bread', 'Apples'])
		at(row(wrapper, 'Milk').element)
		await row(wrapper, 'Bread').trigger('dragstart')
		await row(wrapper, 'Milk').trigger('dragover', {clientY: 105})
		await row(wrapper, 'Milk').trigger('drop')
		await settled()
		expect(relations(sent)).toEqual([])
		expect(sent.map(each => each.path)).toEqual(['/tasks/2/position'])
		expect(world.parents).toEqual({2: [5]})
		expect(drawn(wrapper)).toEqual(['Bread', 'Milk', 'Apples'])
	})

	it('say how far a move got when a later step of it failed: the task isn\'t back where it was', async () => {
		// The old parent can't be given up.
		const world = {...groceries(), parents: {3: [1]} as Record<number, number[]>, refuses: (path: string, method: string) => method === 'DELETE' && path.includes('/relations')}
		const {wrapper} = await open('/lists/2', world)
		at(row(wrapper, 'Bread').element)
		await row(wrapper, 'Apples').trigger('dragstart')
		await row(wrapper, 'Bread').trigger('dragover', {clientY: 120})
		await row(wrapper, 'Bread').trigger('drop')
		await settled()
		expect(world.parents).toEqual({3: [1, 2]})
		expect(said(wrapper)).toBe('Apples is now a subtask of Bread, and still a subtask of Milk too.')
		expect(toasts()).toEqual(['Apples is now a subtask of Bread, and still a subtask of Milk too. Forbidden'])
		wrapper.unmount()

		// The parent is changed, the place isn't.
		const placed = {...groceries(), parents: {3: [1]} as Record<number, number[]>, refuses: (path: string) => path.endsWith('/position')}
		const again = await open('/lists/2', placed)
		at(row(again.wrapper, 'Apples').element)
		await row(again.wrapper, 'Bread').trigger('dragstart')
		await row(again.wrapper, 'Apples').trigger('dragover', {clientY: 135})
		await row(again.wrapper, 'Apples').trigger('drop')
		await settled()
		expect(placed.parents).toEqual({3: [1], 2: [1]})
		expect(said(again.wrapper)).toBe('Bread is now a subtask of Milk, but couldn\'t be put in its place.')
		expect(toasts().slice(-1)).toEqual(['Bread is now a subtask of Milk, but couldn\'t be put in its place. Forbidden'])
	})

	it('are counted as done on their parent as soon as they are checked off', async () => {
		const world = groceries()
		world.parents = {2: [1], 3: [1]}
		const {wrapper} = await open('/lists/2', world)
		expect(row(wrapper, 'Milk').find('[data-mark="subtasks"]').text()).toBe('0/2')
		let answer = (): void => undefined
		world.holdsChange = () => new Promise<void>(done => {
			answer = done
		})
		await row(wrapper, 'Bread').find('input[type="checkbox"]').setValue(true)
		await settled()
		// Before the server has answered.
		expect(row(wrapper, 'Milk').find('[data-mark="subtasks"]').attributes('aria-label')).toBe('1 of 2 subtasks done')
		answer()
		await settled()
		world.holdsChange = undefined
		// Checking the parent off asks nothing of its subtasks: they stay, each its own task.
		await check(wrapper, 'Milk')
		expect(drawn(wrapper)).toEqual(['Apples'])
		expect(row(wrapper, 'Apples').find('input[type="checkbox"]').element).toHaveProperty('checked', false)
	})

	it('show under their parent in Today where both are due, and name it in Upcoming where only they are', async () => {
		const world = groceries()
		world.tasks.push(task(6, 'Skim', {due_date: '2026-12-18T00:00:00Z'}))
		world.parents = {6: [1], 3: [1]}
		const today = await open('/today', world)
		expect(drawn(today.wrapper)).toEqual(['Milk', '  Skim'])
		today.wrapper.unmount()
		const upcoming = await open('/upcoming', world)
		expect(drawn(upcoming.wrapper)).toEqual(['Apples'])
		expect(row(upcoming.wrapper, 'Apples').find('[data-parent]').text()).toBe('↳ Milk')
	})
})
