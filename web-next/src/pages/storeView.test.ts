import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {useAddTask} from '@/client/queries/tasks'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import DepartmentsDialog from '@/components/departments/DepartmentsDialog.vue'
import DepartmentField from '@/components/tasks/panel/DepartmentField.vue'
import {useToasts} from '@/components/ui/toasts'
import {standInDialogs} from '@/lists/testServer'
import ListPage from '@/pages/ListPage.vue'
import TodayPage from '@/pages/TodayPage.vue'
import {resetDoneChoices} from '@/tasks/doneShown'
import {resetFolded} from '@/tasks/folded'
import {setNow} from '@/tasks/now'
import {resetSorts, SORTS_KEY} from '@/tasks/sorts'
import {server, type StoredTask, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const routes = [
	{path: '/today', name: 'today', component: TodayPage},
	{path: '/lists/:id', name: 'list', component: ListPage},
	{path: '/inbox', name: 'inbox', component: ListPage},
	{path: '/tasks/:id', name: 'task', component: TodayPage},
]

async function open(world: World, path = '/lists/2') {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes})
	await router.push(path)
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const global = {plugins: [router, [VueQueryPlugin, {queryClient}]] as [typeof router, [typeof VueQueryPlugin, {queryClient: QueryClient}]]}
	const wrapper = mount(ListPage, {global, attachTo: document.body})
	// What the add bar adds a task with.
	let add!: ReturnType<typeof useAddTask>
	mount({setup: () => {
		add = useAddTask()
		return () => null
	}}, {global})
	await flushPromises()
	return {wrapper, sent, add, global}
}

function item(id: number, title: string, more: Partial<StoredTask> = {}): StoredTask {
	return {id, title, project_id: 2, position: id * 100, ...more}
}

/** A corner shop: fruit by the door, then the dairy, the freezers last. One list beside it that is no store. */
const shop = (): World => ({
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'Corner shop'), taskList(3, 'Work')],
	departments: [
		{id: 11, project_id: 2, title: 'Dairy', position: 2},
		{id: 10, project_id: 2, title: 'Produce', position: 1},
		{id: 12, project_id: 2, title: 'Frozen', position: 3},
		{id: 13, project_id: 2, title: 'Bakery', position: 4},
	],
	inDepartment: {1: 10, 2: 11, 3: 10, 5: 12, 6: 13},
	tasks: [
		item(1, 'Bananas'),
		item(2, 'Milk'),
		item(3, 'Apples'),
		item(4, 'Candles'),
		item(5, 'Ice'),
		item(6, 'Bread', {done: true, done_at: '2026-12-18T10:00:00Z'}),
		{id: 7, title: 'Write the report', project_id: 3, position: 100},
	],
})

/** The list is shown by department, as the person chose it. */
function byDepartment(list = 2): void {
	localStorage.setItem(SORTS_KEY, JSON.stringify({[`1:${list}`]: 'department'}))
	resetSorts()
}

/** What is to get, as the store is walked: each department with its items. */
function walk(wrapper: VueWrapper): string[] {
	return wrapper.findAll('section[data-department]').map(section =>
		`${section.find('h2').text().replace(/\s*\d+$/, '')}: ${section.findAll('li[data-task]').map(row => row.find('a').text()).join(', ')}`)
}

const checkedOff = (wrapper: VueWrapper) => wrapper.findAll('ul[aria-label="Completed tasks"] li[data-task]').map(row => row.find('a').text())
const changes = (sent: {method: string, path: string, body: unknown}[]) => sent.map(each => `${each.method} ${each.path} ${JSON.stringify(each.body)}`)
const toasts = () => useToasts().toasts.value.map(toast => toast.text)
const dialog = (wrapper: VueWrapper) => wrapper.findAll('dialog').find(each => each.attributes('open') !== undefined)!
/** Chooses a department for an item, at its row: the choices are there once its select is used. */
async function place(wrapper: VueWrapper, title: string, department: number): Promise<void> {
	const select = row(wrapper, title).find('select')
	await select.trigger('focus')
	await select.setValue(String(department))
	await flushPromises()
}

const row = (wrapper: VueWrapper, title: string) => wrapper.findAll('li[data-task]').find(each => each.find('a').text() === title)!
const names = (wrapper: VueWrapper) => dialog(wrapper).findAll('li[data-department]').map(each => each.find('span').text())

async function addDepartment(wrapper: VueWrapper, name: string): Promise<void> {
	await dialog(wrapper).find('form:last-of-type input').setValue(name)
	await dialog(wrapper).find('form:last-of-type').trigger('submit')
	await flushPromises()
}

beforeEach(() => {
	standInDialogs()
	localStorage.clear()
	resetSorts()
	resetDoneChoices()
	resetFolded()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
	setNow(new Date('2026-12-18T18:00:00Z'))
	useToasts().toasts.value.forEach(toast => useToasts().dismiss(toast.id))
})

afterEach(() => vi.unstubAllGlobals())

describe('a store', () => {
	it('shows what is to get in the order it is walked: by department, items in none last, what is checked off at the bottom', async () => {
		byDepartment()
		const {wrapper} = await open(shop())
		// A department with nothing to get (the bakery) isn't shown.
		expect(walk(wrapper)).toEqual(['Produce: Apples, Bananas', 'Dairy: Milk', 'Frozen: Ice', 'No department: Candles'])
		expect(checkedOff(wrapper)).toEqual(['Bread'])
		// Nothing is moved by hand in this order.
		expect(wrapper.find('[data-handle]').exists()).toBe(false)
	})

	it('asks which item is in which department once for the list, not once for each item', async () => {
		byDepartment()
		const {sent} = await open(shop())
		expect(sent.asked.filter(path => path.startsWith('/projects/2/departments/tasks'))).toEqual(['/projects/2/departments/tasks?page=1'])
		expect(sent.asked.filter(path => /^\/tasks\/\d+\/department/.test(path))).toEqual([])
	})

	it('is shown whole: every page of items, and of their departments, is asked for', async () => {
		byDepartment()
		const {wrapper, sent} = await open({...shop(), perPage: 2})
		expect(walk(wrapper)).toEqual(['Produce: Apples, Bananas', 'Dairy: Milk', 'Frozen: Ice', 'No department: Candles'])
		expect(wrapper.text()).not.toContain('Show more')
		expect(sent.asked.filter(path => path.startsWith('/projects/2/departments/tasks'))).toHaveLength(2)
	})

	it('offers the order by department only for a list that has departments', async () => {
		const {wrapper} = await open(shop(), '/lists/3')
		expect(wrapper.findAll('select[id$="-sort"] option').map(each => each.text())).toEqual(['Manual', 'A to Z', 'Due date', 'Priority'])
		wrapper.unmount()
		const store = await open(shop())
		expect(store.wrapper.findAll('select[id$="-sort"] option').map(each => each.text())).toEqual(['Manual', 'A to Z', 'Due date', 'Priority', 'Department'])
		// And is in its usual order until the person chooses that one.
		expect(store.wrapper.find('section[data-department]').exists()).toBe(false)
		await store.wrapper.find('select[id$="-sort"]').setValue('department')
		await flushPromises()
		expect(walk(store.wrapper)[0]).toBe('Produce: Apples, Bananas')
	})

	it('goes back to the usual order when its departments are gone', async () => {
		byDepartment()
		const {wrapper} = await open({...shop(), departments: [], inDepartment: {}})
		expect(wrapper.find('section[data-department]').exists()).toBe(false)
		expect((wrapper.find('select[id$="-sort"]').element as HTMLSelectElement).value).toBe('manual')
		expect(wrapper.findAll('ul[aria-label="Open tasks"] li[data-task]')).toHaveLength(5)
		// And forgets the order: the next time, its tasks aren't asked for by department first.
		expect(localStorage.getItem(SORTS_KEY)).toBe('{}')
	})

	it('moves an item to another department in one gesture, and remembers it for the name', async () => {
		byDepartment()
		const world = shop()
		const {wrapper, sent} = await open(world)
		const select = row(wrapper, 'Candles').find('select')
		expect(select.attributes('aria-label')).toBe('Department of Candles')
		// Until it is used, a row's select says only its own department; then, every one.
		expect(wrapper.findAll('li[data-task] select option')).toHaveLength(5)
		await select.trigger('focus')
		expect(select.findAll('option').map(each => each.text())).toEqual(['Produce', 'Dairy', 'Frozen', 'Bakery', 'No department'])
		expect(wrapper.findAll('li[data-task] select option')).toHaveLength(9)
		await select.trigger('blur')
		expect(wrapper.findAll('li[data-task] select option')).toHaveLength(5)
		await select.trigger('focus')
		await select.setValue('12')
		await flushPromises()
		expect(changes(sent)).toEqual(['PUT /tasks/4/department {"department_id":12}'])
		expect(walk(wrapper)).toEqual(['Produce: Apples, Bananas', 'Dairy: Milk', 'Frozen: Candles, Ice'])
		expect(world.remembered).toEqual({'2:candle': 12})
		expect(wrapper.find('section ~ p[aria-live]').text()).toBe('Candles is now under Frozen.')

		// And out of every department.
		await place(wrapper, 'Milk', 0)
		expect(changes(sent).at(-1)).toBe('DELETE /tasks/2/department undefined')
		expect(walk(wrapper).at(-1)).toBe('No department: Milk')
	})

	it('keeps an item where it was moved to when the departments were asked for while the move was on its way', async () => {
		byDepartment()
		const world = shop()
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		world.holdsChange = path => path === '/tasks/4/department' ? waits : undefined
		const {wrapper, global} = await open(world)
		await place(wrapper, 'Candles', 12)
		// Asked meanwhile, and answered as it was before the move.
		await global.plugins[1][1].queryClient.refetchQueries({queryKey: ['departments', 2, 'tasks']})
		await flushPromises()
		letGo()
		await flushPromises()
		expect(walk(wrapper)).toEqual(['Produce: Apples, Bananas', 'Dairy: Milk', 'Frozen: Candles, Ice'])
	})

	it('puts an item back, and says so, when the server refuses the move', async () => {
		byDepartment()
		const {wrapper} = await open({...shop(), refuses: path => path === '/tasks/4/department'})
		await place(wrapper, 'Candles', 12)
		expect(walk(wrapper).at(-1)).toBe('No department: Candles')
		expect(toasts()).toEqual(['Forbidden'])
	})

	it('puts a new "milk" under the department milk was last put in', async () => {
		byDepartment()
		const world = {...shop(), remembered: {'2:milk': 11, '2:pea': 12}}
		const {wrapper, sent, add} = await open(world)
		await add.mutateAsync({list: 2, title: 'milk'})
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /projects/2/tasks {"title":"milk"}', 'PUT /tasks/8/department {"department_id":11}'])
		expect(walk(wrapper)[1]).toBe('Dairy: milk, Milk')
		// Which item is in which was asked once, when the list was opened: the new one is written in.
		expect(sent.asked.filter(path => path.startsWith('/projects/2/departments/tasks'))).toHaveLength(1)

		// A name the store hasn't seen is left for the person to place.
		await add.mutateAsync({list: 2, title: 'Shoelaces'})
		await flushPromises()
		expect(changes(sent).slice(2)).toEqual(['POST /projects/2/tasks {"title":"Shoelaces"}'])
		expect(walk(wrapper).at(-1)).toBe('No department: Candles, Shoelaces')
	})

	it('puts a name the store hasn\'t seen where the server\'s language model says', async () => {
		byDepartment()
		const {wrapper, sent, add} = await open({...shop(), guesses: {'oat milk': 11}})
		await add.mutateAsync({list: 2, title: 'Oat milk'})
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /projects/2/tasks {"title":"Oat milk"}', 'PUT /tasks/8/department {"department_id":11}'])
		expect(walk(wrapper)[1]).toBe('Dairy: Milk, Oat milk')
	})

	it('leaves an item where the person put it while the model was still picking', async () => {
		byDepartment()
		const world: World = {...shop(), guesses: {'oat milk': 11}}
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		world.holds = path => path === '/projects/2/departments/suggest' ? waits : undefined
		const {wrapper, sent, add} = await open(world)
		await add.mutateAsync({list: 2, title: 'Oat milk'})
		await flushPromises()
		expect(walk(wrapper).at(-1)).toBe('No department: Candles, Oat milk')
		await place(wrapper, 'Oat milk', 12)
		letGo()
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /projects/2/tasks {"title":"Oat milk"}', 'PUT /tasks/8/department {"department_id":12}'])
		expect(walk(wrapper).slice(2)).toEqual(['Frozen: Ice, Oat milk', 'No department: Candles'])
	})

	it('shows the model\'s pick in the task\'s open panel too, and there keeps what the person picked meanwhile', async () => {
		byDepartment()
		const world: World = {...shop(), guesses: {'oat milk': 11, 'rye bread': 13}}
		let letGo = () => {}
		let waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		world.holds = path => path === '/projects/2/departments/suggest' ? waits : undefined
		const {sent, add, global} = await open(world)
		const chosen = (panel: VueWrapper) => (panel.find('select').element as HTMLSelectElement).value

		// The panel is open, on no department, while the model picks: the pick shows in it.
		await add.mutateAsync({list: 2, title: 'Oat milk'})
		await flushPromises()
		const panel = mount(DepartmentField, {props: {task: 8, list: 2}, global, attachTo: document.body})
		await flushPromises()
		expect(chosen(panel)).toBe('0')
		letGo()
		await flushPromises()
		expect(chosen(panel)).toBe('11')
		panel.unmount()

		// Picked by hand in the panel while the model picks: that stands, and the model's pick is not sent.
		waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		await add.mutateAsync({list: 2, title: 'Rye bread'})
		await flushPromises()
		const second = mount(DepartmentField, {props: {task: 9, list: 2}, global, attachTo: document.body})
		await flushPromises()
		await second.find('select').setValue('12')
		await flushPromises()
		letGo()
		await flushPromises()
		expect(chosen(second)).toBe('12')
		expect(changes(sent).filter(each => each.includes('/tasks/9/'))).toEqual(['PUT /tasks/9/department {"department_id":12}'])
	})

	it('sends what the person chose after the model\'s pick that was already on its way, so theirs is the last word', async () => {
		byDepartment()
		const world: World = {...shop(), guesses: {'oat milk': 11}}
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		// The model's pick is held on its way to the server.
		let held = 0
		world.holdsChange = path => path === '/tasks/8/department' && held++ === 0 ? waits : undefined
		const {wrapper, sent, add} = await open(world)
		await add.mutateAsync({list: 2, title: 'Oat milk'})
		await flushPromises()
		await place(wrapper, 'Oat milk', 12)
		// It shows where the person put it at once, and nothing of theirs is sent before the pick has arrived.
		expect(walk(wrapper).slice(2)).toEqual(['Frozen: Ice, Oat milk', 'No department: Candles'])
		expect(changes(sent)).toEqual(['POST /projects/2/tasks {"title":"Oat milk"}'])
		letGo()
		await flushPromises()
		expect(changes(sent)).toEqual([
			'POST /projects/2/tasks {"title":"Oat milk"}',
			'PUT /tasks/8/department {"department_id":11}',
			'PUT /tasks/8/department {"department_id":12}',
		])
		expect(walk(wrapper).slice(2)).toEqual(['Frozen: Ice, Oat milk', 'No department: Candles'])
	})

	it('keeps to what the person chose last when an earlier choice of theirs fails while the model is still picking', async () => {
		byDepartment()
		const world: World = {...shop(), guesses: {'oat milk': 11}}
		let letModelGo = () => {}
		const modelWaits = new Promise<void>(resolve => {
			letModelGo = resolve
		})
		world.holds = path => path === '/projects/2/departments/suggest' ? modelWaits : undefined
		// The person's first move (to Frozen) is held on its way, and refused when it arrives.
		let letFirstGo = () => {}
		const firstWaits = new Promise<void>(resolve => {
			letFirstGo = resolve
		})
		let failing = false
		world.holdsChange = (path, body) => path === '/tasks/8/department' && (body as {department_id?: number}).department_id === 12
			? firstWaits.then(() => {
				failing = true
			})
			: undefined
		world.refuses = () => {
			const now = failing
			failing = false
			return now
		}
		const {wrapper, sent, add} = await open(world)
		await add.mutateAsync({list: 2, title: 'Oat milk'})
		await flushPromises()
		await place(wrapper, 'Oat milk', 12)
		await place(wrapper, 'Oat milk', 10)
		letFirstGo()
		await flushPromises()
		letModelGo()
		await flushPromises()
		// The second move stands: the model's pick (Dairy) is never sent over it.
		expect(changes(sent)).toEqual([
			'POST /projects/2/tasks {"title":"Oat milk"}',
			'PUT /tasks/8/department {"department_id":10}',
			'PUT /tasks/8/department {"department_id":12}',
		])
		expect(walk(wrapper)[0]).toBe('Produce: Apples, Bananas, Oat milk')
	})

	it('asks nothing about departments when a task is added to a list that is no store, after the first time', async () => {
		const {sent, add} = await open(shop(), '/lists/3')
		await add.mutateAsync({list: 3, title: 'File it'})
		await add.mutateAsync({list: 3, title: 'File it again'})
		await flushPromises()
		expect(sent.asked.filter(path => path.includes('/departments'))).toEqual(['/projects/3/departments'])
		expect(changes(sent)).toEqual(['POST /projects/3/tasks {"title":"File it"}', 'POST /projects/3/tasks {"title":"File it again"}'])
	})

	it('adds the task all the same when its department can\'t be asked for', async () => {
		byDepartment()
		const {wrapper, add} = await open({...shop(), fails: path => path === '/projects/2/departments/suggest'})
		const {missed} = await add.mutateAsync({list: 2, title: 'milk'})
		await flushPromises()
		expect(missed).toEqual([])
		expect(walk(wrapper).at(-1)).toBe('No department: Candles, milk')
	})

	it('puts an item that is unchecked back under its department', async () => {
		byDepartment()
		const {wrapper, sent} = await open(shop())
		await wrapper.find('ul[aria-label="Completed tasks"] input[type="checkbox"]').setValue(false)
		await flushPromises()
		expect(walk(wrapper)).toContain('Bakery: Bread')
		// And one that is checked off goes to the bottom. Nothing is asked about departments for that:
		// the rest are where they were.
		const before = sent.asked.length
		await row(wrapper, 'Milk').find('input[type="checkbox"]').setValue(true)
		await flushPromises()
		expect(walk(wrapper).some(line => line.startsWith('Dairy'))).toBe(false)
		expect(checkedOff(wrapper)).toEqual(['Milk'])
		expect(sent.asked.slice(before).filter(path => path.includes('/departments'))).toEqual([])
	})

	it('is shown in the usual order, with that said in the picker, when its departments can\'t be loaded', async () => {
		byDepartment()
		const {wrapper} = await open({...shop(), fails: path => path === '/projects/2/departments'})
		expect(wrapper.find('section[data-department]').exists()).toBe(false)
		expect((wrapper.find('select[id$="-sort"]').element as HTMLSelectElement).value).toBe('manual')
		expect(wrapper.findAll('ul[aria-label="Open tasks"] li[data-task]')).toHaveLength(5)
	})

	it('doesn\'t show its items as in no department while, or when, their departments can\'t be told', async () => {
		byDepartment()
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const world = {...shop(), holds: (path: string) => path === '/projects/2/departments' ? waits : undefined}
		const {wrapper} = await open(world)
		// The departments themselves are on their way: nothing is laid out yet.
		expect(wrapper.find('section[data-department]').exists()).toBe(false)
		expect(wrapper.find('li[data-task] select').exists()).toBe(false)
		letGo()
		await flushPromises()
		expect(walk(wrapper)[0]).toBe('Produce: Apples, Bananas')
		wrapper.unmount()

		const failed = await open({...shop(), fails: path => path === '/projects/2/departments/tasks'})
		expect(failed.wrapper.find('[role="alert"]').text()).toContain('The server has a problem.')
		expect(failed.wrapper.find('section[data-department]').exists()).toBe(false)
	})

	it('hides what is checked off, and shows it again, from a button beside its heading: kept for the next visit', async () => {
		byDepartment()
		const {wrapper} = await open(shop())
		const toggle = () => wrapper.find('[data-checked-off-toggle]')
		expect(toggle().text()).toBe('Hide')
		expect(toggle().attributes('aria-expanded')).toBe('true')
		await toggle().trigger('click')
		await flushPromises()
		expect(checkedOff(wrapper)).toEqual([])
		expect(wrapper.text()).toContain('Checked off')
		expect(toggle().text()).toBe('Show')
		expect(toggle().attributes('aria-expanded')).toBe('false')
		// What is still to get stays as it was.
		expect(walk(wrapper)[0]).toBe('Produce: Apples, Bananas')
		wrapper.unmount()

		resetDoneChoices()
		const again = await open(shop())
		expect(checkedOff(again.wrapper)).toEqual([])
		// What is hidden isn't asked for either.
		const done = () => again.sent.asked.filter(path => decodeURIComponent(path).replace(/\+/g, ' ').includes('done = true'))
		expect(done()).toEqual([])
		await again.wrapper.find('[data-checked-off-toggle]').trigger('click')
		await flushPromises()
		expect(checkedOff(again.wrapper)).toEqual(['Bread'])
		expect(done()).toHaveLength(1)
	})

	it('has a menu beside its name, and the inbox has none', async () => {
		byDepartment()
		const {wrapper} = await open(shop())
		expect(wrapper.find('button[aria-haspopup="menu"][aria-label="More for Corner shop"]').exists()).toBe(true)
		wrapper.unmount()
		const inbox = await open(shop(), '/inbox')
		expect(inbox.wrapper.find('h1').text()).toBe('Inbox')
		expect(inbox.wrapper.find('button[aria-haspopup="menu"][aria-label^="More for"]').exists()).toBe(false)
		inbox.wrapper.unmount()
		// Nor when it is opened by its id, as a link to a list does.
		const byId = await open(shop(), '/lists/1')
		expect(byId.wrapper.find('h1').text()).toBe('Inbox')
		expect(byId.wrapper.find('button[aria-haspopup="menu"][aria-label^="More for"]').exists()).toBe(false)
	})

	it('has its departments in the menu beside its name only, also when nothing is left to get', async () => {
		byDepartment()
		const world = shop()
		world.tasks = world.tasks.filter(each => each.done || each.project_id !== 2)
		const {wrapper} = await open(world)
		expect(wrapper.text()).toContain('No tasks here yet')
		expect(wrapper.findAll('button').filter(each => each.text() === 'Departments…')).toEqual([])
		await wrapper.find('button[aria-haspopup="menu"][aria-label="More for Corner shop"]').trigger('click')
		expect(wrapper.findAll('[role="menuitem"]').map(each => each.text())).toContain('Departments…')
	})

	it('stays in department order, with what it holds, when asking again fails: the signal in a shop is poor', async () => {
		byDepartment()
		const world = shop()
		const {wrapper, global} = await open(world)
		world.fails = path => path.includes('/departments')
		await global.plugins[1][1].queryClient.refetchQueries({queryKey: ['departments']})
		await flushPromises()
		expect(walk(wrapper)).toEqual(['Produce: Apples, Bananas', 'Dairy: Milk', 'Frozen: Ice', 'No department: Candles'])
		expect((wrapper.find('select[id$="-sort"]').element as HTMLSelectElement).value).toBe('department')
		expect(wrapper.find('[role="alert"]').exists()).toBe(false)
	})

	it('gives someone who may only read the list nothing to move', async () => {
		byDepartment()
		const world = shop()
		world.lists[1]!.max_permission = 0
		const {wrapper} = await open(world)
		expect(walk(wrapper)[0]).toBe('Produce: Apples, Bananas')
		expect(wrapper.find('li[data-task] select').exists()).toBe(false)
		// Nor a way to the departments: a menu with nothing in it for them isn't shown at all.
		expect(wrapper.find('button[aria-haspopup="menu"][aria-label^="More for"]').exists()).toBe(false)
		expect(wrapper.text()).not.toContain('Departments…')
	})
})

describe('the departments of a list', () => {
	async function opened(world: World) {
		byDepartment()
		const all = await open(world)
		// From the menu beside the list's name: the list has no button of its own for them.
		await all.wrapper.find('button[aria-haspopup="menu"][aria-label="More for Corner shop"]').trigger('click')
		await all.wrapper.findAll('[role="menuitem"]').find(each => each.text() === 'Departments…')!.trigger('click')
		await flushPromises()
		return all
	}

	/** The dialog by itself, open, without a list behind it. */
	async function alone(world: World) {
		const sent = server(world)
		await startSession()
		await flushPromises()
		const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
		const wrapper = mount(DepartmentsDialog, {
			props: {list: {id: 2, title: 'Corner shop'}, open: true},
			global: {plugins: [[VueQueryPlugin, {queryClient}]]},
			attachTo: document.body,
		})
		await flushPromises()
		return {wrapper, sent}
	}

	it('are listed in walking order', async () => {
		const {wrapper} = await opened(shop())
		expect(dialog(wrapper).find('h2').text()).toBe('Departments of Corner shop')
		expect(names(wrapper)).toEqual(['Produce', 'Dairy', 'Frozen', 'Bakery'])
	})

	it('are put in order with a keyboard: each has a button up and a button down', async () => {
		const {wrapper, sent} = await opened(shop())
		const frozen = () => dialog(wrapper).find('li[data-department="12"]')
		expect(frozen().find('[data-up]').attributes('aria-label')).toBe('Move Frozen up')
		await frozen().find('[data-up]').trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['PUT /projects/2/departments/order {"department_ids":[10,12,11,13]}'])
		expect(names(wrapper)).toEqual(['Produce', 'Frozen', 'Dairy', 'Bakery'])
		// The keyboard stays on the button, to go on.
		expect(document.activeElement).toBe(frozen().find('[data-up]').element)
		expect(dialog(wrapper).find('p[aria-live]').text()).toBe('Frozen is now 2 of 4.')
		// The list behind it is walked in the new order.
		expect(walk(wrapper)).toEqual(['Produce: Apples, Bananas', 'Frozen: Ice', 'Dairy: Milk', 'No department: Candles'])

		await frozen().find('[data-up]').trigger('click')
		await flushPromises()
		// At the top there is no further up: the keyboard goes to what still does something.
		expect(frozen().find('[data-up]').attributes('disabled')).toBeDefined()
		expect(document.activeElement).toBe(frozen().find('[data-down]').element)
		expect(dialog(wrapper).find('li[data-department="13"] [data-down]').attributes('disabled')).toBeDefined()
	})

	it('are put back, and it is said, when the server refuses the order', async () => {
		const {wrapper} = await opened({...shop(), refuses: path => path.endsWith('/order')})
		await dialog(wrapper).find('li[data-department="12"] [data-down]').trigger('click')
		await flushPromises()
		expect(names(wrapper)).toEqual(['Produce', 'Dairy', 'Frozen', 'Bakery'])
		expect(dialog(wrapper).find('p[aria-live]').text()).toBe('Frozen couldn\'t be moved, and is back where it was.')
		expect(toasts()).toEqual(['Forbidden'])
	})

	it('end in the last order asked for when two moves follow each other before the first has its answer', async () => {
		const world = shop()
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		let held = 0
		world.holdsChange = () => held++ === 0 ? waits : undefined
		const {wrapper, sent} = await opened(world)
		const frozen = () => dialog(wrapper).find('li[data-department="12"]')
		await frozen().find('[data-up]').trigger('click')
		await flushPromises()
		await frozen().find('[data-up]').trigger('click')
		await flushPromises()
		expect(names(wrapper)).toEqual(['Frozen', 'Produce', 'Dairy', 'Bakery'])
		letGo()
		await flushPromises()
		// One after the other, and the answer to the first doesn't put the second back.
		expect(changes(sent)).toEqual([
			'PUT /projects/2/departments/order {"department_ids":[10,12,11,13]}',
			'PUT /projects/2/departments/order {"department_ids":[12,10,11,13]}',
		])
		expect(names(wrapper)).toEqual(['Frozen', 'Produce', 'Dairy', 'Bakery'])
		expect(world.departments!.sort((a, b) => a.position - b.position).map(each => each.title)).toEqual(['Frozen', 'Produce', 'Dairy', 'Bakery'])
	})

	it('say nothing of an earlier order that failed while a later one was on its way', async () => {
		const world = shop()
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		let held = 0
		let refused = 0
		world.holdsChange = () => held++ === 0 ? waits : undefined
		world.refuses = () => refused++ === 0
		const {wrapper} = await opened(world)
		const frozen = () => dialog(wrapper).find('li[data-department="12"]')
		await frozen().find('[data-up]').trigger('click')
		await flushPromises()
		await frozen().find('[data-up]').trigger('click')
		await flushPromises()
		letGo()
		await flushPromises()
		expect(names(wrapper)).toEqual(['Frozen', 'Produce', 'Dairy', 'Bakery'])
		expect(toasts()).toEqual([])
		expect(dialog(wrapper).find('p[aria-live]').text()).toBe('Frozen is now 1 of 4.')
	})

	it('are dragged into order with a mouse', async () => {
		const {wrapper, sent} = await opened(shop())
		const bakery = dialog(wrapper).find('li[data-department="13"]')
		const produce = dialog(wrapper).find('li[data-department="10"]')
		await bakery.trigger('dragstart')
		await produce.trigger('dragover', {clientY: 0})
		await produce.trigger('drop')
		await flushPromises()
		expect(changes(sent)).toEqual(['PUT /projects/2/departments/order {"department_ids":[13,10,11,12]}'])
	})

	it('get a new one, last', async () => {
		const {wrapper, sent} = await opened(shop())
		await addDepartment(wrapper, ' Deli ')
		expect(changes(sent)).toEqual(['POST /projects/2/departments {"title":"Deli"}'])
		expect(names(wrapper)).toEqual(['Produce', 'Dairy', 'Frozen', 'Bakery', 'Deli'])
		expect((dialog(wrapper).find('form:last-of-type input').element as HTMLInputElement).value).toBe('')
	})

	it('take no new one until they are known', async () => {
		byDepartment()
		const {wrapper, sent} = await alone({...shop(), fails: path => path === '/projects/2/departments'})
		expect(dialog(wrapper).find('[role="alert"]').text()).toContain('The server has a problem.')
		await addDepartment(wrapper, 'Deli')
		expect(sent).toEqual([])
		expect(dialog(wrapper).find('form:last-of-type button').attributes('disabled')).toBeDefined()
	})

	it('take no second department of a name, whatever the case, and none without a name', async () => {
		const {wrapper, sent} = await opened(shop())
		await addDepartment(wrapper, 'dairy')
		expect(dialog(wrapper).find('form:last-of-type [id$="-error"]').text()).toBe('This list already has a department with this name.')
		await addDepartment(wrapper, '  ')
		expect(dialog(wrapper).find('form:last-of-type [id$="-error"]').text()).toBe('Give the department a name.')
		expect(sent).toEqual([])
	})

	it('are renamed in place', async () => {
		const {wrapper, sent} = await opened(shop())
		await dialog(wrapper).find('li[data-department="11"] [data-rename]').trigger('click')
		await flushPromises()
		const field = dialog(wrapper).find('li[data-department="11"] input')
		expect(document.activeElement).toBe(field.element)
		expect((field.element as HTMLInputElement).value).toBe('Dairy')
		await field.setValue('Milk and eggs')
		await dialog(wrapper).find('li[data-department="11"] form').trigger('submit')
		await flushPromises()
		expect(changes(sent)).toEqual(['PUT /projects/2/departments/11 {"title":"Milk and eggs"}'])
		expect(names(wrapper)).toEqual(['Produce', 'Milk and eggs', 'Frozen', 'Bakery'])
		expect(walk(wrapper)[1]).toBe('Milk and eggs: Milk')
	})

	it('are deleted after asking, and their items stay, in no department', async () => {
		const {wrapper, sent} = await opened(shop())
		await dialog(wrapper).find('li[data-department="10"] [data-delete]').trigger('click')
		expect(dialog(wrapper).find('li[data-department="10"]').text()).toContain('Delete Produce? Its items stay on the list, in no department.')
		expect(sent).toEqual([])
		await dialog(wrapper).find('li[data-department="10"] [data-confirm]').trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['DELETE /projects/2/departments/10 undefined'])
		expect(names(wrapper)).toEqual(['Dairy', 'Frozen', 'Bakery'])
		expect(walk(wrapper)).toEqual(['Dairy: Milk', 'Frozen: Ice', 'No department: Apples, Bananas, Candles'])
	})

	it('make a list a store with the first of them: it is then shown by department', async () => {
		const {wrapper, sent} = await alone({...shop(), departments: [], inDepartment: {}})
		expect(dialog(wrapper).text()).toContain('None yet. Add the first one below.')
		await addDepartment(wrapper, 'Produce')
		expect(changes(sent)).toEqual(['POST /projects/2/departments {"title":"Produce"}'])
		expect(JSON.parse(localStorage.getItem(SORTS_KEY)!)).toEqual({'1:2': 'department'})
		// A second one doesn't choose the order again: the person may have changed it since.
		localStorage.removeItem(SORTS_KEY)
		await addDepartment(wrapper, 'Dairy')
		expect(localStorage.getItem(SORTS_KEY)).toBeNull()
	})
})

describe('a task\'s department, in its panel', () => {
	async function field(world: World, task: number, list: number) {
		const sent = server(world)
		await startSession()
		await flushPromises()
		const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
		const wrapper = mount(DepartmentField, {props: {task, list}, global: {plugins: [[VueQueryPlugin, {queryClient}]]}, attachTo: document.body})
		await flushPromises()
		return {wrapper, sent}
	}

	it('is chosen among its list\'s', async () => {
		const {wrapper, sent} = await field(shop(), 2, 2)
		const select = wrapper.find('select')
		expect(select.findAll('option').map(each => each.text())).toEqual(['None', 'Produce', 'Dairy', 'Frozen', 'Bakery'])
		expect((select.element as HTMLSelectElement).value).toBe('11')
		await select.setValue('12')
		await flushPromises()
		expect(changes(sent)).toEqual(['PUT /tasks/2/department {"department_id":12}'])
		expect((select.element as HTMLSelectElement).value).toBe('12')
	})

	it('reads as none when its department is gone', async () => {
		const {wrapper} = await field({...shop(), inDepartment: {2: 99}}, 2, 2)
		expect((wrapper.find('select').element as HTMLSelectElement).value).toBe('0')
	})

	it('says so when it can\'t be loaded, and can be chosen all the same', async () => {
		const {wrapper, sent} = await field({...shop(), fails: path => path === '/tasks/2/department'}, 2, 2)
		expect(wrapper.find('[role="alert"]').text()).toContain('The server has a problem.')
		const select = wrapper.find('select')
		expect(select.attributes('disabled')).toBeUndefined()
		await select.setValue('12')
		await flushPromises()
		expect(changes(sent)).toEqual(['PUT /tasks/2/department {"department_id":12}'])
		expect((select.element as HTMLSelectElement).value).toBe('12')
	})

	it('isn\'t there, and isn\'t asked for, in a list that is no store', async () => {
		const {wrapper, sent} = await field(shop(), 7, 3)
		expect(wrapper.find('select').exists()).toBe(false)
		expect(sent.asked).toEqual(['/user', '/projects/3/departments'])
	})

	it('goes back, and says so, when it can\'t be saved', async () => {
		const {wrapper} = await field({...shop(), refuses: () => true}, 2, 2)
		await wrapper.find('select').setValue('12')
		await flushPromises()
		expect((wrapper.find('select').element as HTMLSelectElement).value).toBe('11')
		expect(toasts()).toEqual(['Forbidden'])
	})
})
