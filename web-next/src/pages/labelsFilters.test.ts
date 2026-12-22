import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {useChangeTask} from '@/client/queries/task'
import {useAddTask} from '@/client/queries/tasks'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import FilterNav from '@/components/filters/FilterNav.vue'
import {useToasts} from '@/components/ui/toasts'
import {standInDialogs} from '@/lists/testServer'
import FilterPage from '@/pages/FilterPage.vue'
import LabelPage from '@/pages/LabelPage.vue'
import LabelsPage from '@/pages/LabelsPage.vue'
import ListPage from '@/pages/ListPage.vue'
import TodayPage from '@/pages/TodayPage.vue'
import {resetDoneChoices} from '@/tasks/doneShown'
import {resetFolded} from '@/tasks/folded'
import {setNow} from '@/tasks/now'
import {resetSorts} from '@/tasks/sorts'
import {server, type StoredTask, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const routes = [
	{path: '/today', name: 'today', component: TodayPage},
	{path: '/lists/:id', name: 'list', component: ListPage},
	{path: '/labels', name: 'labels', component: LabelsPage},
	{path: '/labels/:id', name: 'label', component: LabelPage},
	{path: '/filters/:id', name: 'filter', component: FilterPage},
	{path: '/tasks/:id', name: 'task', component: TodayPage},
]

type Page = typeof LabelsPage

async function open(path: string, world: World, component?: Page) {
	const sent = server(world)
	// The screens are shown once the account is loaded (PersonGate, in the layout).
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes})
	await router.push(path)
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const global = {plugins: [router, [VueQueryPlugin, {queryClient}]] as [typeof router, [typeof VueQueryPlugin, {queryClient: QueryClient}]]}
	const wrapper = mount(component ?? router.currentRoute.value.matched[0]!.components!.default as Page, {global, attachTo: document.body})
	// What a task's panel changes a task with, over the same screen.
	let change!: ReturnType<typeof useChangeTask>
	// And what the add bar, which is on every screen, adds one with.
	let add!: ReturnType<typeof useAddTask>
	mount({setup: () => {
		change = useChangeTask()
		add = useAddTask()
		return () => null
	}}, {global})
	await flushPromises()
	return {wrapper, sent, router, change, add, queryClient, global}
}

function task(id: number, title: string, more: Partial<StoredTask> = {}): StoredTask {
	return {id, title, project_id: 2, position: id * 100, ...more}
}

const errands = {id: 7, title: 'Errands', hex_color: 'D2574E', created_by: {id: 1, username: 'robin'}}
const garden = {id: 8, title: 'Garden', created_by: {id: 1, username: 'robin'}}
const theirs = {id: 9, title: 'Budget', created_by: {id: 2, username: 'sam', name: 'Sam Doe'}}
const sam = {id: 2, username: 'sam', name: 'Sam Doe'}

const home = (): World => ({
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'House'), taskList(3, 'Work')],
	labels: [garden, errands, theirs],
	people: {2: [{id: 1, username: 'robin'}, sam]},
	tasks: [
		task(1, 'Post the parcel', {labels: [errands], priority: 4, due_date: '2026-12-18T12:00:00Z'}),
		task(2, 'Rake the leaves', {labels: [garden], priority: 3, assignees: [sam], due_date: '2026-12-22T12:00:00Z'}),
		task(3, 'Buy stamps', {labels: [errands, garden], due_date: '2026-12-10T12:00:00Z'}),
		task(4, 'Sweep', {}),
		task(5, 'Returned the keys', {labels: [errands], done: true, done_at: '2026-12-17T10:00:00Z', priority: 4}),
		task(6, 'File the report', {project_id: 3, labels: [errands], priority: 5}),
	],
	filters: [
		{id: 3, title: 'Urgent', filters: {filter: 'priority >= 4', sort_by: ['priority'], order_by: ['desc']}},
		{id: 2, title: 'Errands to run', filters: {filter: 'done = false && labels in 7'}},
	],
})

/** The rows shown, each as "title @list". */
function shown(wrapper: VueWrapper): string[] {
	return wrapper.findAll('li[data-task]').map(row => {
		const list = row.find('[data-list]')
		return row.find('a').text() + (list.exists() ? ` @${list.text()}` : '')
	})
}

const changes = (sent: {method: string, path: string, body: unknown}[]) => sent.map(each => `${each.method} ${each.path} ${JSON.stringify(each.body)}`)
const toasts = () => useToasts().toasts.value.map(toast => toast.text)

async function choose(wrapper: VueWrapper, within: string, entry: string): Promise<void> {
	await wrapper.find(`${within} button[aria-haspopup="menu"]`).trigger('click')
	await wrapper.findAll(`${within} [role="menuitem"]`).find(each => each.text() === entry)!.trigger('click')
	await flushPromises()
}

/** The dialog that is open. */
const dialog = (wrapper: VueWrapper) => wrapper.findAll('dialog').find(each => each.attributes('open') !== undefined)!

async function submit(wrapper: VueWrapper): Promise<void> {
	await dialog(wrapper).find('form').trigger('submit')
	await flushPromises()
}

async function press(wrapper: VueWrapper, label: string): Promise<void> {
	await dialog(wrapper).findAll('button').find(each => each.text() === label)!.trigger('click')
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
	// Noon in Chicago, on a Friday.
	setNow(new Date('2026-12-18T18:00:00Z'))
	useToasts().toasts.value.forEach(toast => useToasts().dismiss(toast.id))
})

afterEach(() => vi.unstubAllGlobals())

describe('the labels', () => {
	const rows = (wrapper: VueWrapper) => wrapper.findAll('li[data-label]').map(row => row.findAll('a > span').map(each => each.text()).filter(Boolean).join(' '))

	it('are listed by name; someone else\'s says whose it is and can\'t be changed', async () => {
		const {wrapper} = await open('/labels', home())
		expect(rows(wrapper)).toEqual(['Budget by Sam Doe', 'Errands', 'Garden'])
		expect(wrapper.find('[data-label="9"] button[aria-haspopup="menu"]').exists()).toBe(false)
		expect(wrapper.find('[data-label="7"] button[aria-haspopup="menu"]').exists()).toBe(true)
		expect(wrapper.find('[data-label="7"] a').attributes('href')).toBe('/labels/7')
	})

	it('makes a label with a name and a colour', async () => {
		const {wrapper, sent} = await open('/labels', home())
		await wrapper.find('[data-label-new]').trigger('click')
		await flushPromises()
		await dialog(wrapper).find('input:not([type="radio"])').setValue('  Calls ')
		await dialog(wrapper).find('input[aria-label="Blue"]').setValue(true)
		await submit(wrapper)
		expect(changes(sent)).toEqual(['POST /labels {"title":"Calls","hex_color":"4A86C5"}'])
		expect(rows(wrapper)).toEqual(['Budget by Sam Doe', 'Calls', 'Errands', 'Garden'])
	})

	it('doesn\'t make a second label of a name the person has', async () => {
		const {wrapper, sent} = await open('/labels', home())
		await wrapper.find('[data-label-new]').trigger('click')
		await flushPromises()
		await dialog(wrapper).find('input:not([type="radio"])').setValue('errands')
		await submit(wrapper)
		expect(dialog(wrapper).text()).toContain('You already have a label with this name.')
		// Someone else's name is free.
		await dialog(wrapper).find('input:not([type="radio"])').setValue('Budget')
		await submit(wrapper)
		expect(changes(sent)).toEqual(['POST /labels {"title":"Budget"}'])
	})

	it('renames and recolours one, and asks for the tasks again: they hold a copy', async () => {
		const {wrapper, sent} = await open('/labels', home())
		await choose(wrapper, '[data-label="7"]', 'Edit…')
		const name = dialog(wrapper).find('input:not([type="radio"])')
		expect((name.element as HTMLInputElement).value).toBe('Errands')
		expect((dialog(wrapper).find('input[aria-label="Red"]').element as HTMLInputElement).checked).toBe(true)
		await name.setValue('Out and about')
		await dialog(wrapper).find('input[aria-label="No colour"]').setValue(true)
		await submit(wrapper)
		expect(changes(sent)).toEqual(['PUT /labels/7 {"title":"Out and about","hex_color":""}'])
		expect(rows(wrapper)).toEqual(['Budget by Sam Doe', 'Garden', 'Out and about'])
	})

	it('says how many tasks a label comes off before it is deleted, and deletes it only then', async () => {
		const world = home()
		const {wrapper, sent} = await open('/labels', world)
		await choose(wrapper, '[data-label="7"]', 'Delete…')
		expect(dialog(wrapper).find('[data-label-use]').text()).toBe('It comes off the 4 tasks it is on, finished ones too.')
		expect(dialog(wrapper).text()).toContain('The tasks themselves stay.')
		expect(sent).toEqual([])
		await press(wrapper, 'Delete')
		expect(changes(sent)).toEqual(['DELETE /labels/7 undefined'])
		expect(rows(wrapper)).toEqual(['Budget by Sam Doe', 'Garden'])
		expect(world.tasks.map(each => (each.labels ?? []).map(label => label.title).join('+'))).toEqual(['', 'Garden', 'Garden', '', '', ''])
		expect(toasts()).toEqual(['“Errands” is deleted.'])
	})

	it('says so of a label that is on no task, and leaves it when the person thinks again', async () => {
		const world = home()
		world.labels!.push({id: 10, title: 'Unused', created_by: {id: 1}})
		const {wrapper, sent} = await open('/labels', world)
		await choose(wrapper, '[data-label="10"]', 'Delete…')
		expect(dialog(wrapper).find('[data-label-use]').text()).toBe('It is on no task.')
		await press(wrapper, 'Cancel')
		expect(sent).toEqual([])
		expect(rows(wrapper)).toContain('Unused')
	})

	it('says so in the dialog when the server refuses, and keeps the label', async () => {
		const {wrapper} = await open('/labels', {...home(), refuses: path => path === '/labels/7'})
		await choose(wrapper, '[data-label="7"]', 'Delete…')
		await press(wrapper, 'Delete')
		expect(dialog(wrapper).find('[role="alert"]').exists()).toBe(true)
		expect(rows(wrapper)).toContain('Errands')
	})

	it('show their open tasks, from every list', async () => {
		const {wrapper} = await open('/labels/7', home())
		expect(wrapper.find('h1').text()).toBe('Errands')
		// The soonest due first; what has no date last.
		expect(shown(wrapper)).toEqual(['Buy stamps @House', 'Post the parcel @House', 'File the report @Work'])
	})

	it('lose a task from their screen when the label is taken off it elsewhere', async () => {
		const {wrapper, change, sent} = await open('/labels/7', home())
		// Not asked for again after what a label's tasks aren't listed by.
		const before = sent.asked.length
		await change.set(1, {description: 'By Friday'})
		await flushPromises()
		expect(sent.asked.slice(before).filter(path => path.startsWith('/tasks?'))).toEqual([])
		await change.label(1, errands, false)
		await flushPromises()
		expect(shown(wrapper)).toEqual(['Buy stamps @House', 'File the report @Work'])
	})

	it('get a task that is added with the label from the add bar', async () => {
		const {wrapper, add} = await open('/labels/7', home())
		await add.mutateAsync({list: 2, title: 'Return the keys', labels: [7]})
		await flushPromises()
		expect(shown(wrapper)).toContain('Return the keys @House')
	})

	it('says so of a label that isn\'t there', async () => {
		const {wrapper} = await open('/labels/99', home())
		expect(wrapper.find('h1').text()).toBe('This label isn\'t here')
		expect(wrapper.findAll('li[data-task]')).toHaveLength(0)
	})
})

describe('a saved filter', () => {
	it('shows the tasks it finds, finished ones too where it doesn\'t leave them out, asked as the classic app asks', async () => {
		const {wrapper, sent} = await open('/filters/3', home())
		expect(wrapper.find('h1').text()).toBe('Urgent')
		// In the order of the filter's list view (a task's place in it), which is what the classic app shows.
		expect(shown(wrapper)).toEqual(['Post the parcel @House', 'Returned the keys @House', 'File the report @Work'])
		expect(wrapper.find('li[data-task="5"] input[type="checkbox"]').element).toHaveProperty('checked', true)
		// Of the filter's list view, with no filter of the app's own added.
		expect(sent.asked.filter(path => path.startsWith('/projects/-4/'))).toEqual(['/projects/-4/views/503/tasks?page=1&expand=comment_count&sort_by=position&sort_by=id&order_by=asc&order_by=asc'])
	})

	it('is asked for in its own order when its list view is gone', async () => {
		const world = home()
		world.filters![0]!.noView = true
		const {wrapper, sent} = await open('/filters/3', world)
		// The most urgent first, as the filter says.
		expect(shown(wrapper)).toEqual(['File the report @Work', 'Post the parcel @House', 'Returned the keys @House'])
		expect(sent.asked.filter(path => path.startsWith('/projects/-4/'))).toEqual(['/projects/-4/tasks?page=1&expand=comment_count'])
	})

	it('is changed: its name and what it asks, with the rest of it kept', async () => {
		const world = home()
		const {wrapper, sent} = await open('/filters/3', world)
		await choose(wrapper, 'section', 'Edit…')
		const query = dialog(wrapper).find('[data-filter-query]')
		expect((query.element as HTMLTextAreaElement).value).toBe('priority >= 4')
		await dialog(wrapper).find('input').setValue('Most urgent')
		await query.setValue('priority >= 5')
		await submit(wrapper)
		expect(changes(sent)).toEqual(['PUT /filters/3 {"title":"Most urgent","filters":{"filter":"priority >= 5","sort_by":["priority"],"order_by":["desc"]}}'])
		expect(wrapper.find('h1').text()).toBe('Most urgent')
		expect(shown(wrapper)).toEqual(['File the report @Work'])
	})

	it('says what the server can\'t read under what was typed, and keeps the dialog open', async () => {
		const {wrapper} = await open('/filters/3', home())
		await choose(wrapper, 'section', 'Edit…')
		await dialog(wrapper).find('[data-filter-query]').setValue('importance = 3')
		await submit(wrapper)
		expect(dialog(wrapper).find('[role="alert"]').text()).toBe('The task field \'importance\' is invalid.')
		expect(dialog(wrapper).find('[data-filter-query]').attributes('aria-invalid')).toBe('true')
		expect(wrapper.find('h1').text()).toBe('Urgent')
	})

	it('leaves what is being typed when the filter is asked for again meanwhile', async () => {
		const world = home()
		const {wrapper, queryClient} = await open('/filters/3', world)
		await choose(wrapper, 'section', 'Edit…')
		await dialog(wrapper).find('[data-filter-query]').setValue('priority >= 5')
		// Changed elsewhere, and asked for again (the window was looked at again).
		world.filters![0]!.filters.filter = 'priority >= 2'
		await queryClient.invalidateQueries({queryKey: ['filter', 3]})
		await flushPromises()
		expect((dialog(wrapper).find('[data-filter-query]').element as HTMLTextAreaElement).value).toBe('priority >= 5')
		// The next time it opens, it starts from the filter as it is then.
		await press(wrapper, 'Cancel')
		await choose(wrapper, 'section', 'Edit…')
		expect((dialog(wrapper).find('[data-filter-query]').element as HTMLTextAreaElement).value).toBe('priority >= 2')
		// And as it is on the server by then: changed elsewhere again, without this app being told.
		await press(wrapper, 'Cancel')
		world.filters![0]!.filters.filter = 'priority >= 1'
		await choose(wrapper, 'section', 'Edit…')
		expect((dialog(wrapper).find('[data-filter-query]').element as HTMLTextAreaElement).value).toBe('priority >= 1')
	})

	it('puts the cursor in the name the first time it opens, when the filter has arrived', async () => {
		const {wrapper} = await open('/filters/3', home())
		await choose(wrapper, 'section', 'Edit…')
		expect(document.activeElement).toBe(dialog(wrapper).find('input').element)
	})

	it('says under the name what the server refuses of the name', async () => {
		const {wrapper} = await open('/filters/3', home())
		await choose(wrapper, 'section', 'Edit…')
		await dialog(wrapper).find('input').setValue('n'.repeat(251))
		await submit(wrapper)
		expect(dialog(wrapper).find('input').attributes('aria-invalid')).toBe('true')
		expect(dialog(wrapper).find('[data-filter-query]').attributes('aria-invalid')).not.toBe('true')
		expect(dialog(wrapper).find('[data-filter-problem]').exists()).toBe(false)
	})

	it('says a failure that isn\'t about what was typed apart from the fields', async () => {
		const {wrapper} = await open('/filters/3', {...home(), refuses: path => path === '/filters/3'})
		await choose(wrapper, 'section', 'Edit…')
		await submit(wrapper)
		expect(dialog(wrapper).find('[data-filter-problem]').exists()).toBe(true)
		expect(dialog(wrapper).find('input').attributes('aria-invalid')).toBeUndefined()
	})

	it('is changed twice in a row, each time from what the server has', async () => {
		const world = home()
		const {wrapper, sent} = await open('/filters/3', world)
		await choose(wrapper, 'section', 'Edit…')
		await dialog(wrapper).find('[data-filter-query]').setValue('priority >= 5')
		await submit(wrapper)
		await choose(wrapper, 'section', 'Edit…')
		expect((dialog(wrapper).find('[data-filter-query]').element as HTMLTextAreaElement).value).toBe('priority >= 5')
		await dialog(wrapper).find('input').setValue('Now')
		await submit(wrapper)
		// Changed, not made anew.
		expect(sent.map(each => `${each.method} ${each.path}`)).toEqual(['PUT /filters/3', 'PUT /filters/3'])
		expect(world.filters!.map(each => each.title)).toEqual(['Now', 'Errands to run'])
	})

	it('is deleted after asking, and its screen is left', async () => {
		const world = home()
		const {wrapper, sent, router} = await open('/filters/3', world)
		await choose(wrapper, 'section', 'Delete…')
		expect(sent).toEqual([])
		await press(wrapper, 'Delete')
		expect(changes(sent)).toEqual(['DELETE /filters/3 undefined'])
		expect(world.filters!.map(each => each.title)).toEqual(['Errands to run'])
		expect(router.currentRoute.value.name).toBe('today')
		expect(toasts()).toEqual(['“Urgent” is deleted.'])
	})

	it('says so when it isn\'t there', async () => {
		const {wrapper} = await open('/filters/99', home())
		expect(wrapper.find('h1').text()).toBe('This filter isn\'t here')
		expect(wrapper.find('button[aria-haspopup="menu"]').exists()).toBe(false)
	})

	it('is asked for again when a task changes in a way no screen of the app\'s own goes by: a filter can go by anything', async () => {
		const {wrapper, change} = await open('/filters/2', home())
		expect(shown(wrapper)).toContain('Post the parcel @House')
		await change.label(1, errands, false)
		await flushPromises()
		expect(shown(wrapper)).toEqual(['Buy stamps @House', 'File the report @Work'])
	})

	it('that was just made is asked for its tasks once, when its views are known', async () => {
		const world = home()
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {sent, router, global} = await open('/filters/3', world)
		// Made elsewhere on the screen (the sidebar), and opened: the lists are still being asked for again.
		world.holds = path => path === '/projects' ? waits : undefined
		const nav = mount(FilterNav, {global, attachTo: document.body})
		await flushPromises()
		await nav.find('[data-filter-new]').trigger('click')
		await flushPromises()
		const made = nav.findAll('dialog').find(each => each.attributes('open') !== undefined)!
		await made.find('input').setValue('Garden work')
		await made.find('[data-filter-query]').setValue('done = false && labels in 8')
		await made.find('form').trigger('submit')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/filters/4')
		// Listed already, but its tasks wait.
		expect(nav.findAll('li[data-filter]').map(row => row.text())).toContain('Garden work')
		expect(sent.asked.filter(path => path.startsWith('/projects/-5/'))).toEqual([])
		letGo()
		await flushPromises()
		expect(sent.asked.filter(path => path.startsWith('/projects/-5/'))).toHaveLength(1)
		expect(sent.asked.find(path => path.startsWith('/projects/-5/'))).toContain('/views/504/tasks')
	})

	it('that was just made doesn\'t wait for its views when the lists can\'t be asked for again', async () => {
		const world = home()
		const {sent, router, global} = await open('/filters/3', world)
		world.fails = path => path === '/projects'
		const nav = mount(FilterNav, {global, attachTo: document.body})
		await flushPromises()
		await nav.find('[data-filter-new]').trigger('click')
		await flushPromises()
		const made = nav.findAll('dialog').find(each => each.attributes('open') !== undefined)!
		await made.find('input').setValue('Garden work')
		await made.find('[data-filter-query]').setValue('done = false && labels in 8')
		await made.find('form').trigger('submit')
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/filters/4')
		// In its own order, without a view.
		expect(sent.asked.filter(path => path.startsWith('/projects/-5/')).map(path => path.split('?')[0])).toEqual(['/projects/-5/tasks'])
	})

	it('isn\'t asked for again after a task\'s notes alone: they are saved at every pause in typing', async () => {
		const {sent, change} = await open('/filters/2', home())
		const before = sent.asked.length
		await change.set(1, {description: 'By Friday'})
		await flushPromises()
		// The change itself is sent; no list of tasks is asked for.
		expect(sent.asked.slice(before).filter(path => path.includes('/tasks?') || path.endsWith('/tasks'))).toEqual([])
	})

	it('gets a task that is added from the add bar and matches', async () => {
		const {wrapper, add} = await open('/filters/2', home())
		await add.mutateAsync({list: 2, title: 'Return the keys', labels: [7]})
		await flushPromises()
		expect(shown(wrapper)).toContain('Return the keys @House')
	})

	it('is checked off like any task', async () => {
		const world = home()
		const {wrapper} = await open('/filters/2', world)
		expect(shown(wrapper)).toEqual(['Post the parcel @House', 'Buy stamps @House', 'File the report @Work'])
		await wrapper.find('li[data-task="3"] input[type="checkbox"]').setValue(true)
		await flushPromises()
		expect(world.tasks.find(each => each.id === 3)!.done).toBe(true)
	})
})

describe('the filters in the sidebar', () => {
	const listed = (wrapper: VueWrapper) => wrapper.findAll('li[data-filter]').map(row => `${row.text()} ${row.find('a').attributes('href')}`)

	it('are listed by name, each a way to its tasks', async () => {
		const {wrapper} = await open('/today', home(), FilterNav as unknown as Page)
		expect(listed(wrapper)).toEqual(['Errands to run /filters/2', 'Urgent /filters/3'])
	})

	it('marks the one that is looked at', async () => {
		const {wrapper} = await open('/filters/3', home(), FilterNav as unknown as Page)
		expect(wrapper.find('li[data-filter="3"] a').attributes('aria-current')).toBe('page')
		expect(wrapper.find('li[data-filter="2"] a').attributes('aria-current')).toBeUndefined()
	})

	it('makes a new one, and opens it', async () => {
		const {wrapper, sent, router} = await open('/today', home(), FilterNav as unknown as Page)
		await wrapper.find('[data-filter-new]').trigger('click')
		await flushPromises()
		// It starts from the open tasks.
		expect((dialog(wrapper).find('[data-filter-query]').element as HTMLTextAreaElement).value).toBe('done = false')
		await dialog(wrapper).find('input').setValue('Garden work')
		await dialog(wrapper).find('[data-filter-query]').setValue('done = false && labels in 8')
		await submit(wrapper)
		expect(changes(sent)).toEqual(['POST /filters {"title":"Garden work","filters":{"filter":"done = false && labels in 8"}}'])
		expect(router.currentRoute.value.fullPath).toBe('/filters/4')
		expect(listed(wrapper)).toEqual(['Errands to run /filters/2', 'Garden work /filters/4', 'Urgent /filters/3'])
	})

	it('asks for a name and for what it shows before anything is sent', async () => {
		const {wrapper, sent} = await open('/today', home(), FilterNav as unknown as Page)
		await wrapper.find('[data-filter-new]').trigger('click')
		await flushPromises()
		await submit(wrapper)
		expect(dialog(wrapper).text()).toContain('Give the filter a name.')
		await dialog(wrapper).find('input').setValue('Empty')
		await dialog(wrapper).find('[data-filter-query]').setValue('  ')
		await submit(wrapper)
		expect(dialog(wrapper).text()).toContain('Say which tasks it shows.')
		expect(sent).toEqual([])
	})
})

describe('a list that is narrowed', () => {
	const titles = (wrapper: VueWrapper, which = 'Open tasks') => wrapper.findAll(`ul[aria-label="${which}"] li[data-task]`).map(row => row.find('a').text())

	async function narrowing(world = home()) {
		const opened = await open('/lists/2', world)
		await opened.wrapper.find('[data-narrow-toggle]').trigger('click')
		await flushPromises()
		return opened
	}

	async function pick(wrapper: VueWrapper, field: string, value: string): Promise<void> {
		await wrapper.find(`[data-narrow-${field}]`).setValue(value)
		await flushPromises()
	}

	it('asks for the labels and the people only once the choices are shown', async () => {
		const {wrapper, sent} = await open('/lists/2', home())
		expect(wrapper.find('[data-narrow]').exists()).toBe(false)
		expect(sent.asked.filter(path => path.startsWith('/labels') || path.includes('/users/'))).toEqual([])
		await wrapper.find('[data-narrow-toggle]').trigger('click')
		await flushPromises()
		expect(sent.asked.filter(path => path.startsWith('/labels') || path.includes('/users/'))).toHaveLength(2)
		expect(wrapper.find('[data-narrow-toggle]').attributes('aria-expanded')).toBe('true')
	})

	it('shows the tasks with any of the labels chosen, and all of them again when it is cleared', async () => {
		const {wrapper} = await narrowing()
		expect(titles(wrapper)).toEqual(['Post the parcel', 'Rake the leaves', 'Buy stamps', 'Sweep'])
		await wrapper.find('[data-narrow-label="7"]').setValue(true)
		await flushPromises()
		expect(titles(wrapper)).toEqual(['Post the parcel', 'Buy stamps'])
		expect(wrapper.find('[data-narrow-toggle]').text().replace(/\s+/g, ' ')).toBe('Filter · 1')
		await wrapper.find('[data-narrow-label="8"]').setValue(true)
		await flushPromises()
		expect(titles(wrapper)).toEqual(['Post the parcel', 'Rake the leaves', 'Buy stamps'])
		await wrapper.find('[data-narrow-clear]').trigger('click')
		await flushPromises()
		expect(titles(wrapper)).toHaveLength(4)
	})

	it('has no handles to move a task by: a task\'s place is among all of the list', async () => {
		const {wrapper} = await narrowing()
		expect(wrapper.findAll('[data-handle]')).toHaveLength(4)
		await pick(wrapper, 'level', '1')
		expect(titles(wrapper)).toEqual(['Post the parcel'])
		expect(wrapper.findAll('[data-handle]')).toHaveLength(0)
	})

	it('narrows by who a task is given to, by priority, and by both', async () => {
		const {wrapper} = await narrowing()
		expect(wrapper.findAll('[data-narrow-person] option').map(option => option.text())).toEqual(['Anyone', 'robin', 'Sam Doe'])
		await pick(wrapper, 'person', 'sam')
		expect(titles(wrapper)).toEqual(['Rake the leaves'])
		await pick(wrapper, 'level', '4')
		expect(titles(wrapper)).toEqual([])
		expect(wrapper.text()).toContain('Nothing open matches the filter')
		await pick(wrapper, 'person', '')
		// P4 is every task without a priority.
		expect(titles(wrapper)).toEqual(['Buy stamps', 'Sweep'])
	})

	it('narrows by when a task is due, by the day it falls on where the person is', async () => {
		const world = home()
		// Due at the very start of a day in Chicago, which is 06:00 in UTC.
		world.tasks.push(task(7, 'Water the fern', {due_date: '2026-12-18T06:00:00Z'}), task(8, 'Late already', {due_date: '2026-12-17T06:00:00Z'}))
		const {wrapper} = await narrowing({...world, zone: 'America/Chicago'})
		await pick(wrapper, 'due', 'today')
		expect(titles(wrapper)).toEqual(['Post the parcel', 'Water the fern'])
		await pick(wrapper, 'due', 'late')
		expect(titles(wrapper)).toEqual(['Buy stamps', 'Late already'])
		await pick(wrapper, 'due', 'week')
		expect(titles(wrapper)).toEqual(['Post the parcel', 'Rake the leaves', 'Water the fern'])
	})

	it('keeps the way to more of the list when none of what is loaded falls on the days asked for', async () => {
		// The server is asked for a day more on either side: the first page has only those.
		const world: World = {...home(), perPage: 2, tasks: [
			task(1, 'Yesterday', {due_date: '2026-12-17T12:00:00Z'}),
			task(2, 'Tomorrow', {due_date: '2026-12-19T12:00:00Z'}),
			task(3, 'Today', {due_date: '2026-12-18T12:00:00Z'}),
		]}
		const {wrapper} = await narrowing(world)
		await pick(wrapper, 'due', 'today')
		expect(titles(wrapper)).toEqual([])
		expect(wrapper.text()).not.toContain('Nothing open matches the filter')
		await wrapper.findAll('button').find(each => each.text() === 'Show more')!.trigger('click')
		await flushPromises()
		expect(titles(wrapper)).toEqual(['Today'])
	})

	it('loses a task that no longer matches: its priority was changed in its panel', async () => {
		const {wrapper, change} = await narrowing()
		await pick(wrapper, 'level', '1')
		expect(titles(wrapper)).toEqual(['Post the parcel'])
		await change.set(1, {priority: 0})
		await flushPromises()
		expect(titles(wrapper)).toEqual([])
		// And one that is given to someone shows where the list is narrowed to them.
		await pick(wrapper, 'level', '')
		await pick(wrapper, 'person', 'sam')
		expect(titles(wrapper)).toEqual(['Rake the leaves'])
		await change.person(4, sam, true)
		await flushPromises()
		expect(titles(wrapper)).toEqual(['Rake the leaves', 'Sweep'])
	})

	it('isn\'t asked for again after a label or a person changes while nothing shows that goes by them', async () => {
		const {wrapper, sent, change} = await open('/lists/2', home())
		const asked = () => sent.asked.filter(path => path.includes('/tasks?')).length
		const before = asked()
		await change.label(4, garden, true)
		await change.person(4, sam, true)
		await flushPromises()
		expect(asked()).toBe(before)
		// The row has them all the same: shown ahead of the answer.
		expect(wrapper.find('li[data-task="4"]').text()).toContain('Garden')
	})

	it('narrowed to days alone isn\'t asked for again after a label changes: it doesn\'t go by labels', async () => {
		const {wrapper, sent, change} = await narrowing()
		await pick(wrapper, 'due', 'today')
		const before = sent.asked.length
		await change.label(4, garden, true)
		await flushPromises()
		expect(sent.asked.slice(before).filter(path => path.includes('/tasks?'))).toEqual([])
	})

	it('narrows the finished tasks too', async () => {
		const world = home()
		world.tasks.push(task(9, 'Mowed', {labels: [garden], done: true, done_at: '2026-12-16T10:00:00Z'}))
		const {wrapper} = await narrowing(world)
		await wrapper.findAll('button').find(each => each.text() === 'Show completed')!.trigger('click')
		await flushPromises()
		expect(titles(wrapper, 'Completed tasks')).toEqual(['Returned the keys', 'Mowed'])
		await wrapper.find('[data-narrow-label="8"]').setValue(true)
		await flushPromises()
		expect(titles(wrapper, 'Completed tasks')).toEqual(['Mowed'])
	})

	it('is kept as a filter when the person says so: of this list\'s open tasks, with the day counted from now', async () => {
		const {wrapper, sent} = await narrowing()
		expect(wrapper.find('[data-narrow-save]').attributes('disabled')).toBeDefined()
		await wrapper.find('[data-narrow-label="7"]').setValue(true)
		await pick(wrapper, 'due', 'week')
		await wrapper.find('[data-narrow-save]').trigger('click')
		await flushPromises()
		expect((dialog(wrapper).find('[data-filter-query]').element as HTMLTextAreaElement).value)
			.toBe('done = false && project = 2 && labels in 7 && due_date >= now/d && due_date < now/d+7d')
		expect(sent).toEqual([])
	})

	it('saves it and opens the new filter', async () => {
		const {wrapper, sent, router} = await narrowing()
		await pick(wrapper, 'level', '1')
		await wrapper.find('[data-narrow-save]').trigger('click')
		await flushPromises()
		await dialog(wrapper).find('input').setValue('House, urgent')
		await submit(wrapper)
		expect(changes(sent)).toEqual(['POST /filters {"title":"House, urgent","filters":{"filter":"done = false && project = 2 && priority >= 4"}}'])
		expect(router.currentRoute.value.fullPath).toBe('/filters/4')
	})
})
