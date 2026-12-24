// @vitest-environment jsdom
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {oneKey} from '@/client/queries/keys'
import {taskEverywhere, type One} from '@/client/queries/tasks'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import TaskPanel from '@/components/tasks/TaskPanel.vue'
import {useToasts} from '@/components/ui/toasts'
import {editable} from '@/notes/html'
import {setNow} from '@/tasks/now'
import {server, type StoredTask, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const home = (task: Partial<StoredTask> = {}): World => ({
	zone: 'America/Chicago',
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'House'), taskList(3, 'Read only', 0), {...taskList(4, 'Put away'), is_archived: true}],
	tasks: [{id: 5, title: 'Water the plants', project_id: 2, description: '<p>The fern <strong>too</strong></p>', created: '2026-12-01T12:00:00Z', created_by: {id: 2, username: 'sam', name: 'Sam Doe'}, ...task}],
	labels: [{id: 7, title: 'Errands', hex_color: 'e8384f'}, {id: 8, title: 'Garden'}],
	people: {2: [{id: 1, username: 'robin'}, {id: 2, username: 'sam', name: 'Sam Doe'}]},
})

async function open(world: World, id = 5) {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes: [
		{path: '/today', name: 'today', component: {template: '<i />'}},
		{path: '/tasks/:id', name: 'task', component: {template: '<i />'}},
	]})
	await router.push(`/tasks/${id}`)
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const wrapper = mount(TaskPanel, {
		props: {id},
		global: {plugins: [router, [VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent, router, queryClient}
}

/** Sets a field the way a person does: its value, then the event that says it changed. */
async function set(wrapper: VueWrapper, selector: string, value: string, at = 0): Promise<void> {
	const field = wrapper.findAll(selector)[at]!
	;(field.element as HTMLInputElement).value = value
	await field.trigger('change')
	await flushPromises()
}

async function fold(wrapper: VueWrapper, selector: string): Promise<void> {
	const details = wrapper.find(selector).element as HTMLDetailsElement
	details.open = true
	await wrapper.find(selector).trigger('toggle')
	await flushPromises()
}

const toasts = () => useToasts().toasts.value.map(toast => toast.text)
const changes = (sent: {method: string, path: string, body: unknown}[]) => sent.map(each => `${each.method} ${each.path} ${JSON.stringify(each.body)}`)

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
	// Noon in Chicago, on a Friday.
	setNow(new Date('2026-12-18T18:00:00Z'))
	useToasts().toasts.value.forEach(toast => useToasts().dismiss(toast.id))
})

afterEach(() => vi.unstubAllGlobals())

describe('the task panel', () => {
	it('shows the task: its title, notes, list, and who made it', async () => {
		const {wrapper} = await open(home({priority: 3}))
		expect((wrapper.find('textarea').element as HTMLTextAreaElement).value).toBe('Water the plants')
		expect(wrapper.find('.tiptap').text()).toBe('The fern too')
		expect((wrapper.find('[data-field="list"]').element as HTMLSelectElement).value).toBe('2')
		expect((wrapper.find('[data-field="priority"]').element as HTMLSelectElement).value).toBe('2')
		expect(wrapper.text()).toContain('Made Tue 1 Dec by Sam Doe.')
		expect(document.title).toBe('Water the plants · Cria')
	})

	it('offers the lists a task can be put in: not one that is read-only or archived', async () => {
		const {wrapper} = await open(home())
		expect(wrapper.findAll('[data-field="list"] option').map(option => option.text())).toEqual(['Inbox', 'House'])
	})

	it('saves a new title when the keyboard leaves it, and nothing else of the task', async () => {
		const {wrapper, sent} = await open(home())
		await wrapper.find('textarea').setValue('  Water   the fern ')
		await wrapper.find('textarea').trigger('blur')
		await flushPromises()
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/title","value":"Water the fern"}]'])
	})

	it('puts an emptied title back, and saves nothing', async () => {
		const {wrapper, sent} = await open(home())
		await wrapper.find('textarea').setValue('   ')
		await wrapper.find('textarea').trigger('blur')
		await flushPromises()
		expect((wrapper.find('textarea').element as HTMLTextAreaElement).value).toBe('Water the plants')
		expect(sent).toEqual([])
	})

	it('doesn\'t undo a title that someone else changed while the keyboard was in the field', async () => {
		const {wrapper, sent, queryClient} = await open(home())
		const field = wrapper.find('textarea')
		;(field.element as HTMLTextAreaElement).focus()
		taskEverywhere(queryClient, 5, task => ({...task, title: 'Water the fern'}))
		await flushPromises()
		// Nothing was typed: the field still says the old title, and leaving it saves nothing.
		expect((field.element as HTMLTextAreaElement).value).toBe('Water the plants')
		;(field.element as HTMLTextAreaElement).blur()
		await field.trigger('blur')
		await flushPromises()
		expect(sent).toEqual([])
		expect((field.element as HTMLTextAreaElement).value).toBe('Water the fern')
	})

	it('saves a title still being written when the panel closes', async () => {
		const {wrapper, sent} = await open(home())
		await wrapper.find('textarea').setValue('Water the fern')
		wrapper.unmount()
		await flushPromises()
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/title","value":"Water the fern"}]'])
	})

	it('saves a due day without a time as that day, where the person is', async () => {
		const {wrapper, sent} = await open(home())
		await set(wrapper, '[data-when="day"]', '2026-12-24')
		expect(changes(sent)).toEqual([
			'PATCH /tasks/5/schedule [{"op":"add","path":"/has_time","value":false},{"op":"add","path":"/timezone","value":"America/Chicago"}]',
			'PATCH /tasks/5 [{"op":"add","path":"/due_date","value":"2026-12-24T06:00:00.000Z"}]',
		])
	})

	it('saves a time with the day as a task with a time', async () => {
		const {wrapper, sent} = await open(home({due_date: '2026-12-24T06:00:00Z'}))
		await set(wrapper, '[data-when="time"]', '17:30')
		expect(changes(sent)).toEqual([
			'PATCH /tasks/5/schedule [{"op":"add","path":"/has_time","value":true},{"op":"add","path":"/timezone","value":"America/Chicago"}]',
			'PATCH /tasks/5 [{"op":"add","path":"/due_date","value":"2026-12-24T23:30:00.000Z"}]',
		])
		expect((wrapper.find('[data-when="time"]').element as HTMLInputElement).value).toBe('17:30')
	})

	it('takes the due date away, and its time with it', async () => {
		const world = home({due_date: '2026-12-24T23:30:00Z'})
		world.schedules = {5: {has_time: true, timezone: 'America/Chicago'}}
		const {wrapper, sent} = await open(world)
		await wrapper.find('[data-when="clear"]').trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual([
			'PATCH /tasks/5/schedule [{"op":"add","path":"/has_time","value":false},{"op":"add","path":"/timezone","value":"America/Chicago"}]',
			'PATCH /tasks/5 [{"op":"add","path":"/due_date","value":null}]',
		])
		expect((wrapper.find('[data-when="day"]').element as HTMLInputElement).value).toBe('')
	})

	it('shows a task\'s dates in the task\'s own time zone, and says the time where the person is', async () => {
		const world = home({due_date: '2026-12-24T16:30:00Z'})
		world.schedules = {5: {has_time: true, timezone: 'Europe/Paris'}}
		const {wrapper} = await open(world)
		expect((wrapper.find('[data-when="day"]').element as HTMLInputElement).value).toBe('2026-12-24')
		expect((wrapper.find('[data-when="time"]').element as HTMLInputElement).value).toBe('17:30')
		expect(wrapper.find('fieldset p').text()).toBe('In Europe/Paris time. Where you are, that is Thursday 10:30 AM.')
	})

	it('keeps what the clock says when the time zone is changed', async () => {
		const world = home({due_date: '2026-12-24T23:30:00Z', end_date: '2026-12-25T01:00:00Z'})
		world.schedules = {5: {has_time: true, timezone: 'America/Chicago'}}
		const {wrapper, sent} = await open(world)
		expect(wrapper.find('[data-field="zone"]').exists()).toBe(false)
		await fold(wrapper, '[data-more]')
		await set(wrapper, '[data-field="zone"]', 'Europe/Paris')
		expect(changes(sent)).toEqual([
			'PATCH /tasks/5/schedule [{"op":"add","path":"/has_time","value":true},{"op":"add","path":"/timezone","value":"Europe/Paris"}]',
			'PATCH /tasks/5 [{"op":"add","path":"/due_date","value":"2026-12-24T16:30:00.000Z"},{"op":"add","path":"/end_date","value":"2026-12-24T18:00:00.000Z"}]',
		])
	})

	it('saves a start date as a day for a task without a time', async () => {
		const {wrapper, sent} = await open(home({due_date: '2026-12-24T06:00:00Z'}))
		await fold(wrapper, '[data-more]')
		await set(wrapper, '[data-more] [data-when="day"]', '2026-12-20')
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/start_date","value":"2026-12-20T06:00:00.000Z"}]'])
		expect(wrapper.findAll('[data-more] [data-when="time"]')).toHaveLength(0)
	})

	it('saves the priority as the server counts it', async () => {
		const {wrapper, sent} = await open(home())
		await set(wrapper, '[data-field="priority"]', '1')
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/priority","value":4}]'])
	})

	it('moves the task to another list', async () => {
		const {wrapper, sent} = await open(home())
		await set(wrapper, '[data-field="list"]', '1')
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/project_id","value":1}]'])
		expect(wrapper.find('header span').text()).toBe('Inbox')
	})

	it('asks for the labels only when they are folded out, and puts one on and takes it off by itself', async () => {
		const {wrapper, sent} = await open(home({labels: [{id: 8, title: 'Garden'}]}))
		expect(sent.asked).not.toContain('/labels?page=1')
		expect(wrapper.findAll('[data-field="labels"] [data-picked] li').map(chip => chip.text())).toEqual(['Garden'])
		await fold(wrapper, '[data-field="labels"] details')
		expect(sent.asked).toContain('/labels?page=1')
		await wrapper.findAll('[data-field="labels"] details input[type="checkbox"]')[0]!.setValue(true)
		await flushPromises()
		await wrapper.find('[data-field="labels"] [data-picked] button').trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /tasks/5/labels {"label_id":7}', 'DELETE /tasks/5/labels/8 undefined'])
		expect(wrapper.findAll('[data-field="labels"] [data-picked] li').map(chip => chip.text())).toEqual(['Errands'])
	})

	it('makes a label that isn\'t there yet, and puts it on', async () => {
		const {wrapper, sent} = await open(home())
		await fold(wrapper, '[data-field="labels"] details')
		await wrapper.find('[data-field="labels"] input[type="search"]').setValue('Fresh')
		await wrapper.find('[data-field="labels"] [data-create]').trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /labels {"title":"Fresh"}', 'POST /tasks/5/labels {"label_id":9}'])
		expect(wrapper.findAll('[data-field="labels"] [data-picked] li').map(chip => chip.text())).toEqual(['Fresh'])
	})

	it('doesn\'t offer to make a label that there is, whatever its case', async () => {
		const {wrapper} = await open(home())
		await fold(wrapper, '[data-field="labels"] details')
		await wrapper.find('[data-field="labels"] input[type="search"]').setValue('errands')
		expect(wrapper.find('[data-field="labels"] [data-create]').exists()).toBe(false)
	})

	it('gives the task to someone the list is shared with', async () => {
		const {wrapper, sent} = await open(home())
		await fold(wrapper, '[data-field="people"] details')
		expect(wrapper.findAll('[data-field="people"] details label').map(label => label.text())).toEqual(['robin', 'Sam Doe (sam)'])
		await wrapper.findAll('[data-field="people"] details input[type="checkbox"]')[1]!.setValue(true)
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /tasks/5/assignees {"user_id":2}'])
		expect(wrapper.findAll('[data-field="people"] [data-picked] li').map(chip => chip.text())).toEqual(['Sam Doe (sam)'])
	})

	it('adds a reminder that counts from the due date, and takes one away', async () => {
		const {wrapper, sent} = await open(home({due_date: '2026-12-24T06:00:00Z', reminders: [{reminder: '2026-12-23T15:00:00Z', relative_to: '', relative_period: 0}]}))
		expect(wrapper.findAll('[data-reminders] li').map(chip => chip.text())).toEqual(['Wednesday 9:00 AM'])
		await set(wrapper, 'select[aria-label="When to remind"]', 'due_date')
		await wrapper.find('input[aria-label="How long"]').setValue('2')
		await wrapper.findAll('form').find(form => form.find('input[aria-label="How long"]').exists())!.trigger('submit')
		await flushPromises()
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/reminders","value":[{"reminder":"2026-12-23T15:00:00Z","relative_to":"","relative_period":0},{"relative_to":"due_date","relative_period":-7200}]}]'])
		expect(wrapper.findAll('[data-reminders] li').map(chip => chip.text())).toEqual(['Wednesday 9:00 AM', '2 hours before it is due'])
		await wrapper.find('[data-reminders] button').trigger('click')
		await flushPromises()
		expect(wrapper.findAll('[data-reminders] li').map(chip => chip.text())).toEqual(['2 hours before it is due'])
	})

	it('offers a reminder only from a date the task has', async () => {
		const {wrapper} = await open(home())
		expect(wrapper.findAll('select[aria-label="When to remind"] option').map(option => option.text())).toEqual(['At a set time'])
	})

	it('says a change that the server refuses, and shows the task as it is again', async () => {
		const world = home()
		world.refuses = () => true
		const {wrapper} = await open(world)
		await set(wrapper, '[data-field="priority"]', '1')
		expect(toasts()).toEqual(['Forbidden'])
		expect((wrapper.find('[data-field="priority"]').element as HTMLSelectElement).value).toBe('4')
	})

	it('sends changes one after the other, in the order they were made', async () => {
		const world = home()
		const {wrapper, sent} = await open(world)
		void set(wrapper, '[data-field="priority"]', '1')
		void set(wrapper, '[data-field="list"]', '1')
		await flushPromises()
		expect(changes(sent)).toEqual([
			'PATCH /tasks/5 [{"op":"add","path":"/priority","value":4}]',
			'PATCH /tasks/5 [{"op":"add","path":"/project_id","value":1}]',
		])
	})

	it('says where the task\'s calendar event is, with a link to it', async () => {
		const world = home({due_date: '2026-12-24T23:30:00Z'})
		world.schedules = {5: {has_time: true, timezone: 'America/Chicago'}}
		world.events = {5: {state: 'synced', link: 'https://calendar.example.com/event?eid=abc', user_id: 1}}
		const {wrapper} = await open(world)
		expect(wrapper.find('[data-event]').text()).toBe('In your Google Calendar. Open the event')
		expect(wrapper.find('[data-event] a').attributes('href')).toBe('https://calendar.example.com/event?eid=abc')
	})

	it('asks for an event that is about to be written again for a minute, and again from the task\'s next change', async () => {
		vi.useFakeTimers({toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'], now: new Date('2026-12-18T18:00:00Z')})
		try {
			const world = home({due_date: '2026-12-24T23:30:00Z'})
			world.schedules = {5: {has_time: true, timezone: 'America/Chicago'}}
			world.events = {5: {state: 'pending'}}
			const {wrapper, sent} = await open(world)
			const asks = () => sent.asked.filter(address => address === '/tasks/5/calendar-event').length
			expect(wrapper.find('[data-event]').text()).toBe('Being written to Google Calendar…')
			expect(asks()).toBe(1)
			await vi.advanceTimersByTimeAsync(5 * 60_000)
			// Every five seconds for a minute, and then no more.
			const first = asks()
			expect(first).toBeGreaterThanOrEqual(12)
			expect(first).toBeLessThanOrEqual(14)
			await vi.advanceTimersByTimeAsync(5 * 60_000)
			expect(asks()).toBe(first)

			await set(wrapper, '[data-when="time"]', '18:00')
			await vi.advanceTimersByTimeAsync(20_000)
			expect(asks()).toBeGreaterThan(first + 2)
		} finally {
			vi.useRealTimers()
		}
	})

	it('says nothing of a calendar event the task hasn\'t got, and links to nothing that isn\'t a web address', async () => {
		const none = await open(home({due_date: '2026-12-24T23:30:00Z'}))
		expect(none.wrapper.find('[data-event]').exists()).toBe(false)
		// A task without a time has no event: none is asked for.
		expect(none.sent.asked).not.toContain('/tasks/5/calendar-event')
		none.wrapper.unmount()

		const world = home({due_date: '2026-12-24T23:30:00Z'})
		world.schedules = {5: {has_time: true, timezone: 'America/Chicago'}}
		world.events = {5: {state: 'synced', link: 'javascript:alert(1)', user_id: 2}}
		const {wrapper} = await open(world)
		expect(wrapper.find('[data-event]').text()).toBe('In the Google Calendar of whoever made the task.')
		expect(wrapper.find('[data-event] a').exists()).toBe(false)
	})

	it('moves the task to the trash, and brings it back', async () => {
		const world = home()
		const {wrapper, sent} = await open(world)
		await wrapper.find('[aria-haspopup="menu"]').trigger('click')
		await wrapper.findAll('[role="menuitem"]').find(item => item.text() === 'Delete')!.trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['DELETE /tasks/5 undefined'])
		// A task in the trash isn't asked for again: it was read once, with its schedule, when the panel opened.
		expect(sent.asked.filter(address => address === '/tasks/5/schedule')).toHaveLength(1)
		expect(wrapper.emitted('close')).toHaveLength(1)
		expect(toasts()).toEqual(['Task deleted'])
		useToasts().act(useToasts().toasts.value[0]!.id)
		await flushPromises()
		expect(world.tasks[0]!.deleted).toBe(false)
	})

	it('makes the copy after a title that is on its way', async () => {
		const world = home()
		let letGo!: () => void
		const until = new Promise<void>(resolve => {
			letGo = resolve
		})
		world.holdsChange = (_path, body) => JSON.stringify(body ?? '').includes('/title') ? until : undefined
		const {wrapper, sent} = await open(world)
		await wrapper.find('textarea').setValue('Water the fern')
		await wrapper.find('textarea').trigger('blur')
		await wrapper.find('[aria-haspopup="menu"]').trigger('click')
		await wrapper.findAll('[role="menuitem"]').find(item => item.text() === 'Duplicate')!.trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual([])
		letGo()
		await flushPromises()
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/title","value":"Water the fern"}]', 'POST /tasks/5/duplicate undefined'])
		expect(world.tasks[1]!.title).toBe('Water the fern')
	})

	it('makes a copy, and offers to open it', async () => {
		const {wrapper, sent, router} = await open(home())
		await wrapper.find('[aria-haspopup="menu"]').trigger('click')
		await wrapper.findAll('[role="menuitem"]').find(item => item.text() === 'Duplicate')!.trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /tasks/5/duplicate undefined'])
		expect(toasts()).toEqual(['Task duplicated'])
		useToasts().act(useToasts().toasts.value[0]!.id)
		await flushPromises()
		expect(router.currentRoute.value.fullPath).toBe('/tasks/6')
	})

	it('checks the task off, with an Undo', async () => {
		const {wrapper, sent} = await open(home())
		await wrapper.find('input[type="checkbox"]').setValue(true)
		await flushPromises()
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"replace","path":"/done","value":true}]'])
		expect(toasts()).toEqual(['Task completed'])
		expect(wrapper.find('textarea').classes()).toContain('line-through')
	})

	it('keeps a change on screen that is made while the task is being asked for again', async () => {
		const world = home()
		let asking = false
		const never = new Promise<void>(() => undefined)
		// The task's own answer never comes, once it is asked for after a change.
		world.holds = path => asking && path === '/tasks/5' ? never : undefined
		world.holdsChange = (_path, body) => JSON.stringify(body).includes('/project_id') ? never : undefined
		const {wrapper} = await open(world)
		asking = true
		await set(wrapper, '[data-field="priority"]', '1')
		await set(wrapper, '[data-field="list"]', '1')
		// The asking was given up for the change; giving it up didn't put the old list back over it.
		expect((wrapper.find('[data-field="list"]').element as HTMLSelectElement).value).toBe('1')
		expect(wrapper.find('header span').text()).toBe('Inbox')
		expect((wrapper.find('[data-field="priority"]').element as HTMLSelectElement).value).toBe('1')
	})

	it('keeps a check that is made while the task is being asked for again, and asks again after it', async () => {
		const world = home()
		let letGo!: () => void
		const until = new Promise<void>(resolve => {
			letGo = resolve
		})
		let asking = false
		world.holds = path => asking && path === '/tasks/5' ? until : undefined
		const {wrapper, sent} = await open(world)
		asking = true
		await set(wrapper, '[data-field="priority"]', '1')
		// A whole reading of the task ends with its schedule.
		const readings = () => sent.asked.filter(address => address === '/tasks/5/schedule').length
		const before = readings()
		await wrapper.find('input[type="checkbox"]').setValue(true)
		await flushPromises()
		asking = false
		letGo()
		await flushPromises()
		expect((wrapper.find('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(true)
		// The asking that was under way was given up; the task was read again after the check.
		expect(readings()).toBe(before + 1)
	})

	it('sends a check after a title that is on its way, not beside it', async () => {
		const world = home()
		let letGo!: () => void
		const until = new Promise<void>(resolve => {
			letGo = resolve
		})
		// The server takes its time over the title.
		world.holdsChange = (_path, body) => JSON.stringify(body).includes('/title') ? until : undefined
		const {wrapper, sent} = await open(world)
		await wrapper.find('textarea').setValue('Water the fern')
		await wrapper.find('textarea').trigger('blur')
		await wrapper.find('input[type="checkbox"]').setValue(true)
		await flushPromises()
		// The check hasn't set out: the server would write it from a task that hasn't the new title.
		expect(changes(sent)).toEqual([])
		letGo()
		await flushPromises()
		expect(changes(sent)).toEqual([
			'PATCH /tasks/5 [{"op":"add","path":"/title","value":"Water the fern"}]',
			'PATCH /tasks/5 [{"op":"replace","path":"/done","value":true}]',
		])
	})

	it('shows a change made to the task elsewhere in the app, as a check in its list', async () => {
		const {wrapper, queryClient} = await open(home())
		taskEverywhere(queryClient, 5, task => ({...task, done: true, title: 'Watered'}))
		await flushPromises()
		expect((wrapper.find('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(true)
		expect((wrapper.find('textarea').element as HTMLTextAreaElement).value).toBe('Watered')
	})

	it('leaves Enter and Escape to an input method that is putting text together', async () => {
		const {wrapper, sent} = await open(home())
		const title = wrapper.find('textarea')
		;(title.element as HTMLTextAreaElement).focus()
		await title.setValue('Water the 植')
		await title.trigger('keydown', {key: 'Enter', isComposing: true})
		// The title is still being written: the keyboard stays, nothing is saved.
		expect(document.activeElement).toBe(title.element)
		await title.trigger('keydown', {key: 'Escape', isComposing: true})
		await flushPromises()
		expect(sent).toEqual([])
		expect(wrapper.emitted('close')).toBeUndefined()

		// Nor is a label made of a line that is half written.
		await fold(wrapper, '[data-field="labels"]')
		const line = wrapper.find('[data-field="labels"] input:not([type="checkbox"])')
		await line.setValue('Fres')
		await line.trigger('keydown', {key: 'Enter', isComposing: true})
		await flushPromises()
		expect(changes(sent)).toEqual([])
		await line.trigger('keydown', {key: 'Enter'})
		await flushPromises()
		expect(changes(sent)[0]).toContain('POST /labels')
	})

	it('gives Escape in the labels to the labels: what was typed goes, then the choices fold, and the task stays open', async () => {
		const {wrapper} = await open(home())
		await fold(wrapper, '[data-field="labels"] details')
		const folded = wrapper.find('[data-field="labels"] details').element as HTMLDetailsElement
		const line = wrapper.find('[data-field="labels"] input:not([type="checkbox"])')
		await line.setValue('Err')
		await line.trigger('keydown', {key: 'Escape'})
		expect((line.element as HTMLInputElement).value).toBe('')
		expect(folded.open).toBe(true)
		await line.trigger('keydown', {key: 'Escape'})
		expect(folded.open).toBe(false)
		expect(wrapper.emitted('close')).toBeUndefined()
		// With nothing of its own left to take back, Escape is the panel's.
		await wrapper.find('[data-field="labels"] summary').trigger('keydown', {key: 'Escape'})
		expect(wrapper.emitted('close')).toHaveLength(1)
	})

	it('writes only the date when the day changes and the kind of time and the zone don\'t', async () => {
		const world = home({due_date: '2026-12-24T06:00:00Z'})
		world.schedules = {5: {has_time: false, timezone: 'America/Chicago'}}
		const {wrapper, sent} = await open(world)
		await set(wrapper, '[data-when="day"]', '2026-12-26')
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/due_date","value":"2026-12-26T06:00:00.000Z"}]'])
	})

	it('sets how the task repeats, on its schedule, and says the rule the server gives back', async () => {
		const world = home({due_date: '2026-12-24T06:00:00Z'})
		world.schedules = {5: {has_time: false, timezone: 'America/Chicago'}}
		const {wrapper, sent} = await open(world)
		// 24 December 2026 is a Thursday.
		await set(wrapper, '[data-field="repeat"]', 'weekly')
		expect(changes(sent)).toEqual(['PATCH /tasks/5/schedule [{"op":"add","path":"/rrule","value":"FREQ=WEEKLY;BYDAY=TH"},{"op":"add","path":"/repeat_from","value":"due"}]'])
		expect(wrapper.find('[data-repeat-says]').text()).toBe('Every Thursday.')
		expect((wrapper.find('[data-field="repeat"]').element as HTMLSelectElement).value).toBe('weekly')
		expect(wrapper.find('[data-repeat-stalled]').exists()).toBe(false)
	})

	it('gives a schedule that has no time zone the one the rule was made in', async () => {
		// The task was made elsewhere: it has a due date, and no schedule of its own yet.
		const {wrapper, sent} = await open(home({due_date: '2026-12-24T06:00:00Z'}))
		await set(wrapper, '[data-field="repeat"]', 'weekly')
		expect(changes(sent)).toEqual(['PATCH /tasks/5/schedule ' + JSON.stringify([
			{op: 'add', path: '/rrule', value: 'FREQ=WEEKLY;BYDAY=TH'},
			{op: 'add', path: '/repeat_from', value: 'due'},
			{op: 'add', path: '/has_time', value: false},
			{op: 'add', path: '/timezone', value: 'America/Chicago'},
		])])
	})

	it('saves nothing when a task that doesn\'t repeat is said not to', async () => {
		const world = home({due_date: '2026-12-24T06:00:00Z'})
		const {wrapper, sent} = await open(world)
		await set(wrapper, '[data-field="repeat"]', 'custom')
		const before = sent.asked.length
		await set(wrapper, '[data-field="repeat"]', '')
		expect(sent).toEqual([])
		// Nor is the task asked for again.
		expect(sent.asked).toHaveLength(before)
	})

	it('stops a repeat from the classic app, which has no rule to take away', async () => {
		const world = home({due_date: '2026-12-24T06:00:00Z', repeat_after: 86_400 * 3})
		world.schedules = {5: {has_time: false, timezone: 'America/Chicago'}}
		const {wrapper, sent} = await open(world)
		expect((wrapper.find('[data-field="repeat"]').element as HTMLSelectElement).value).toBe('classic')
		await set(wrapper, '[data-field="repeat"]', '')
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/repeat_after","value":0},{"op":"add","path":"/repeat_mode","value":0}]'])
		expect((wrapper.find('[data-field="repeat"]').element as HTMLSelectElement).value).toBe('')
		expect(wrapper.find('[data-repeat-says]').exists()).toBe(false)
	})

	it('warns when the server says the rule gives no next date, asking again until it says', async () => {
		const world = home({due_date: '2026-12-24T06:00:00Z'})
		world.schedules = {5: {has_time: false, timezone: 'America/Chicago', rrule: 'FREQ=MONTHLY;BYMONTHDAY=31', rule_stalled: true}}
		world.unsettledFor = 2
		const {wrapper, sent} = await open(world)
		for (let turn = 0; turn < 6; turn++) {
			await flushPromises()
		}
		expect(sent.asked.filter(address => address.startsWith('/tasks/schedules'))).toHaveLength(2)
		expect(wrapper.find('[data-repeat-stalled]').text()).toContain('Completing the task will end the repeat.')
		expect(sent).toEqual([])
	})

	it('takes the warning down when the due date is moved, until the server says again', async () => {
		const world = home({due_date: '2026-12-24T06:00:00Z'})
		world.schedules = {5: {has_time: false, timezone: 'America/Chicago', rrule: 'FREQ=MONTHLY;BYMONTHDAY=31', rule_stalled: true}}
		const {wrapper, sent} = await open(world)
		expect(wrapper.find('[data-repeat-stalled]').exists()).toBe(true)

		const read = () => sent.asked.filter(address => address === '/tasks/5').length
		const before = read()
		const day = wrapper.find('[data-when="day"]')
		;(day.element as HTMLInputElement).value = '2026-12-31'
		await day.trigger('change')
		// Before the task is read again: what the server said was about the date before.
		for (let turn = 0; turn < 20 && wrapper.find('[data-repeat-stalled]').exists() && read() === before; turn++) {
			await Promise.resolve()
		}
		expect(read()).toBe(before)
		expect(wrapper.find('[data-repeat-stalled]').exists()).toBe(false)

		// And then as the server has it.
		await flushPromises()
		expect(read()).toBeGreaterThan(before)
		expect(wrapper.find('[data-repeat-stalled]').exists()).toBe(true)
	})

	it('shows a rule it can\'t hold in words, and changes nothing by being opened', async () => {
		const world = home({due_date: '2026-12-24T06:00:00Z'})
		world.schedules = {5: {has_time: false, timezone: 'America/Chicago', rrule: 'FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1', repeat_from: 'completion'}}
		const {wrapper, sent} = await open(world)
		expect(wrapper.find('[data-repeat-says]').text()).toBe('By a rule set elsewhere: FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1, counted from the day it is finished. It stays as it is until you choose another.')
		wrapper.unmount()
		await flushPromises()
		expect(sent).toEqual([])
	})

	it('closes on Escape, and with its button', async () => {
		const {wrapper} = await open(home())
		await wrapper.find('[data-task-panel]').trigger('keydown', {key: 'Escape'})
		await wrapper.find('[data-close]').trigger('click')
		expect(wrapper.emitted('close')).toHaveLength(2)
	})

	it('says what the server says of a task that isn\'t there', async () => {
		const {wrapper} = await open(home(), 99)
		expect(wrapper.find('[role="alert"]').text()).toBe('This task does not exist')
		expect(wrapper.findAll('button').map(button => button.attributes('aria-label') ?? button.text())).toEqual(['Close the task'])
	})

	it('says so when a task it had open is gone, and shows nothing of what it held', async () => {
		const world = home()
		const {wrapper, queryClient} = await open(world)
		world.tasks[0]!.deleted = true
		await queryClient.invalidateQueries({queryKey: oneKey(5)})
		await flushPromises()
		expect(wrapper.find('[role="alert"]').text()).toBe('This task is in the trash.')
		expect(wrapper.find('textarea').exists()).toBe(false)
		expect(wrapper.find('[aria-haspopup="menu"]').exists()).toBe(false)
	})

	it('offers to try again when the server has a problem', async () => {
		const world = home()
		world.fails = path => path === '/tasks/5'
		const {wrapper} = await open(world)
		expect(wrapper.find('[role="alert"]').text()).toBe('The server has a problem. Try again in a moment.')
		world.fails = undefined
		await wrapper.findAll('button').find(button => button.text() === 'Try again')!.trigger('click')
		await flushPromises()
		expect((wrapper.find('textarea').element as HTMLTextAreaElement).value).toBe('Water the plants')
	})
})

describe('a task that can only be read', () => {
	const shared = (): World => {
		const world = home({
			project_id: 3,
			priority: 4,
			due_date: '2026-12-24T23:30:00Z',
			labels: [{id: 7, title: 'Errands'}],
			assignees: [{id: 2, username: 'sam', name: 'Sam Doe'}],
			reminders: [{relative_to: 'due_date', relative_period: -3600, reminder: '2026-12-24T22:30:00Z'}],
		})
		world.schedules = {5: {has_time: true, timezone: 'America/Chicago'}}
		return world
	}

	it('says what the task is', async () => {
		const world = shared()
		world.schedules![5]!.rrule = 'FREQ=WEEKLY;INTERVAL=2;BYDAY=TH'
		world.schedules![5]!.rule_stalled = true
		const {wrapper} = await open(world)
		expect(wrapper.find('h2').text()).toBe('Water the plants')
		expect(wrapper.findAll('dt').map(name => `${name.text()}: ${wrapper.find(`[data-fact="${name.text()}"]`).text()}`)).toEqual([
			'Due: Thursday 5:30 PM',
			'Repeats: Every other Thursday · This rule gives no next date from where the task is now. Completing the task will end the repeat.',
			'List: Read only',
			'Priority: P1 · Urgent',
			'Labels: Errands',
			'Assigned to: Sam Doe (sam)',
		])
		expect(wrapper.find('[data-notes="shown"]').text()).toBe('The fern too')
		expect(wrapper.findAll('[data-reminders] li').map(chip => chip.text())).toEqual(['1 hour before it is due'])
	})

	it('has nothing to change it with, and makes no editor for its notes', async () => {
		const {wrapper} = await open(shared())
		expect(wrapper.findComponent({name: 'NotesEditor'}).exists()).toBe(false)
		expect(wrapper.findAll('input, select, textarea, summary, [contenteditable="true"], [role="menuitem"], [aria-haspopup]')).toHaveLength(0)
		expect(wrapper.findAll('button').map(button => button.attributes('aria-label'))).toEqual(['Close the task'])
	})
})

describe('notes', () => {
	it('are saved a moment after the last key', async () => {
		vi.useFakeTimers({toFake: ['setTimeout', 'clearTimeout']})
		try {
			const {wrapper, sent} = await open(home())
			const editor = wrapper.findComponent({name: 'EditorContent'}).props('editor') as {commands: {setContent: (html: string, options: {emitUpdate: boolean}) => void}}
			editor.commands.setContent('<p>The fern and the <em>ivy</em></p>', {emitUpdate: true})
			await flushPromises()
			expect(sent).toEqual([])
			vi.advanceTimersByTime(1500)
			await flushPromises()
			expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/description","value":"<p>The fern and the <em>ivy</em></p>"}]'])
		} finally {
			vi.useRealTimers()
		}
	})

	it('keep a link as an address alone: no class that came with it', async () => {
		const {wrapper, sent} = await open(home())
		const editor = wrapper.findComponent({name: 'EditorContent'}).props('editor') as {commands: {setContent: (html: string, options: {emitUpdate: boolean}) => void}}
		editor.commands.setContent('<p><a href="https://example.com/" class="fixed inset-0">Pasted</a></p>', {emitUpdate: true})
		wrapper.unmount()
		await flushPromises()
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/description","value":"<p><a target=\\"_blank\\" rel=\\"noopener noreferrer nofollow\\" href=\\"https://example.com/\\">Pasted</a></p>"}]'])
	})

	it('that are still being written are saved when the panel closes', async () => {
		const {wrapper, sent} = await open(home())
		const editor = wrapper.findComponent({name: 'EditorContent'}).props('editor') as {commands: {setContent: (html: string, options: {emitUpdate: boolean}) => void}}
		editor.commands.setContent('<p>Only the ivy</p>', {emitUpdate: true})
		wrapper.unmount()
		await flushPromises()
		expect(changes(sent)).toEqual(['PATCH /tasks/5 [{"op":"add","path":"/description","value":"<p>Only the ivy</p>"}]'])
	})

	it('that were not changed are not saved, however the editor would write them', async () => {
		const {wrapper, sent} = await open(home({description: '<p>Old <b>bold</b></p>'}))
		await wrapper.find('.tiptap').trigger('blur')
		wrapper.unmount()
		await flushPromises()
		expect(sent).toEqual([])
	})

	it('are not written over when they were changed elsewhere into something this editor can\'t hold', async () => {
		const {wrapper, sent, queryClient} = await open(home())
		const editor = wrapper.findComponent({name: 'EditorContent'}).props('editor') as {commands: {setContent: (html: string, options: {emitUpdate: boolean}) => void}}
		editor.commands.setContent('<p>Only the ivy</p>', {emitUpdate: true})
		queryClient.setQueryData<One>(oneKey(5), one => one && {...one, task: {...one.task, description: '<table><tbody><tr><td>Fern</td></tr></tbody></table>'}})
		await flushPromises()
		expect(wrapper.find('[data-notes="shown"]').text()).toBe('Fern')
		expect(sent).toEqual([])
	})

	it('that are an image alone say so, not that there are none', async () => {
		const {wrapper} = await open(home({description: '<p><img src="https://example.com/chart.png"></p>'}))
		expect(wrapper.find('[data-notes="shown"]').text()).toBe('[image]')
	})

	it('keep only the links that notes edited here may have, so what is saved can be edited again', async () => {
		const world = home()
		const {wrapper} = await open(world)
		const editor = wrapper.findComponent({name: 'EditorContent'}).props('editor') as {commands: {insertContent: (html: string) => void}}
		// As pasted: links of kinds the editor doesn't keep, among ones it does.
		editor.commands.insertContent('<p><a href="sms:+15550100">text me</a> <a href="/elsewhere">here</a> <a href="#top">up</a> <a href="xmpp:someone@example.com">chat</a> <a href="https://example.com/a">site</a> <a href="mailto:someone@example.com">mail</a></p>')
		await wrapper.find('.tiptap').trigger('blur')
		await flushPromises()
		const saved = world.tasks[0]!.description ?? ''
		expect(editable(saved)).toBe(true)
		const links = [...new DOMParser().parseFromString(saved, 'text/html').querySelectorAll('a')].map(link => link.getAttribute('href'))
		expect(links).toEqual(['https://example.com/a', 'mailto:someone@example.com'])
		// The words of the others stay.
		expect(saved).toContain('text me')
		expect(saved).toContain('chat')
	})

	it('don\'t undo a change made elsewhere while the keyboard was in them', async () => {
		const world = home({description: '<p>Old</p>'})
		const {wrapper, sent, queryClient} = await open(world)
		const editor = wrapper.findComponent({name: 'EditorContent'}).props('editor') as {isFocused: boolean, commands: {insertContentAt: (at: number, html: string) => void}}
		const field = wrapper.find('.tiptap')
		;(field.element as HTMLElement).focus()
		await field.trigger('focus')
		expect(editor.isFocused).toBe(true)
		queryClient.setQueryData<One>(oneKey(5), one => one && {...one, task: {...one.task, description: '<p>Theirs</p>'}})
		await flushPromises()
		// Not put under the keyboard.
		expect(wrapper.find('.tiptap').text()).toBe('Old')
		;(field.element as HTMLElement).blur()
		await field.trigger('blur')
		await flushPromises()
		// Nothing was written: nothing is saved, and theirs is what shows.
		expect(sent).toEqual([])
		expect(wrapper.find('.tiptap').text()).toBe('Theirs')
		// What is written next is added to theirs.
		editor.commands.insertContentAt(1, 'And ')
		await wrapper.find('.tiptap').trigger('blur')
		await flushPromises()
		expect(world.tasks[0]!.description).toBe('<p>And Theirs</p>')
	})

	it('say so when what was written here isn\'t saved, because they became notes this editor can\'t hold', async () => {
		const {wrapper, sent, queryClient} = await open(home({description: '<p>Old</p>'}))
		const editor = wrapper.findComponent({name: 'EditorContent'}).props('editor') as {commands: {insertContentAt: (at: number, html: string) => void}}
		const field = wrapper.find('.tiptap')
		;(field.element as HTMLElement).focus()
		await field.trigger('focus')
		editor.commands.insertContentAt(1, 'Mine and ')
		// Someone gives the notes a table meanwhile: the editor is taken away with what was typed in it.
		queryClient.setQueryData<One>(oneKey(5), one => one && {...one, task: {...one.task, description: '<table><tr><td>Theirs</td></tr></table>'}})
		await flushPromises()
		expect(wrapper.find('[data-notes="foreign"]').exists()).toBe(true)
		expect(sent).toEqual([])
		expect(toasts()).toEqual(['The notes were changed elsewhere, so what you wrote wasn\'t saved.'])
		const copied = vi.fn(() => Promise.resolve())
		vi.stubGlobal('navigator', {clipboard: {writeText: copied}})
		useToasts().act(useToasts().toasts.value[0]!.id)
		expect(copied).toHaveBeenCalledWith('Mine and Old')
	})

	it('take a change back to what was last saved from here as the change it is', async () => {
		const {wrapper, queryClient} = await open(home())
		const editor = wrapper.findComponent({name: 'EditorContent'}).props('editor') as {commands: {setContent: (html: string, options: {emitUpdate: boolean}) => void}}
		editor.commands.setContent('<p>Mine</p>', {emitUpdate: true})
		await wrapper.find('.tiptap').trigger('blur')
		await flushPromises()
		const elsewhere = (description: string) => queryClient.setQueryData<One>(oneKey(5), one => one && {...one, task: {...one.task, description}})
		elsewhere('<p>Theirs</p>')
		await flushPromises()
		expect(wrapper.find('.tiptap').text()).toBe('Theirs')
		elsewhere('<p>Mine</p>')
		await flushPromises()
		expect(wrapper.find('.tiptap').text()).toBe('Mine')
	})

	it('with something this editor can\'t hold are shown, safe, and not edited', async () => {
		const {wrapper} = await open(home({description: '<table><tbody><tr><td>Fern</td></tr></tbody></table><p onclick="x()">after</p>'}))
		expect(wrapper.findComponent({name: 'NotesEditor'}).exists()).toBe(false)
		expect(wrapper.find('[data-notes="foreign"] a').attributes('href')).toBe('/classic/tasks/5')
		expect(wrapper.find('[data-notes="shown"]').text()).toContain('Fern')
		expect(wrapper.find('[data-notes="shown"]').html()).not.toContain('onclick')
	})
})

describe('subtasks in the panel', () => {
	/** Water the plants (5) with Fern under it in its list, and Cactus, finished, in the inbox. */
	const plants = (): World => {
		const world = home()
		world.tasks.push({id: 6, title: 'Fern', project_id: 2, priority: 4}, {id: 7, title: 'Cactus', project_id: 1, done: true})
		world.parents = {6: [5], 7: [5]}
		return world
	}
	const listed = (wrapper: VueWrapper) => wrapper.findAll('[data-subtask]').map(each => each.text().replace(/\s+/g, ' ') + ((each.find('input[type="checkbox"]').element as HTMLInputElement).checked ? ' ✓' : ''))

	it('lists them, each checked off and opened as a task of its own', async () => {
		const world = plants()
		const {wrapper, sent} = await open(world)
		expect(listed(wrapper)).toEqual(['Fern', 'CactusInbox ✓'])
		expect(wrapper.find('[data-subtasks] h3').text().replace(/\s+/g, ' ')).toBe('Subtasks 1 of 2 done')
		expect(wrapper.find('[data-subtask="6"] a').attributes('href')).toBe('/tasks/6')
		// The task is under nothing itself.
		expect(wrapper.find('[data-under]').exists()).toBe(false)

		await wrapper.find('[data-subtask="6"] input[type="checkbox"]').setValue(true)
		await flushPromises()
		expect(changes(sent)).toEqual(['PATCH /tasks/6 [{"op":"replace","path":"/done","value":true}]'])
		expect(listed(wrapper)).toEqual(['Fern ✓', 'CactusInbox ✓'])
		expect(wrapper.find('[data-subtasks] h3').text()).toContain('2 of 2 done')
		// The task itself is as it was.
		expect(world.tasks[0]!.done).toBeFalsy()
	})

	it('adds one in the task\'s own list, and is ready for the next', async () => {
		const {wrapper, sent} = await open(plants())
		const form = wrapper.find('[data-add-subtask]')
		expect(form.find('button').attributes('disabled')).toBeDefined()
		await form.find('input').setValue('  Ficus ')
		await form.trigger('submit')
		await flushPromises()
		expect(changes(sent)).toEqual([
			'POST /projects/2/tasks {"title":"Ficus"}',
			'POST /tasks/8/relations {"other_task_id":5,"relation_kind":"parenttask"}',
		])
		expect(listed(wrapper)).toEqual(['Fern', 'CactusInbox ✓', 'Ficus'])
		expect((form.find('input').element as HTMLInputElement).value).toBe('')
	})

	it('keeps what was typed when the task can\'t be made, and says when it was made but not put under', async () => {
		const failing = await open({...plants(), refuses: path => path.endsWith('/tasks')})
		const form = failing.wrapper.find('[data-add-subtask]')
		await form.find('input').setValue('Ficus')
		await form.trigger('submit')
		await flushPromises()
		expect((form.find('input').element as HTMLInputElement).value).toBe('Ficus')
		expect(useToasts().toasts.value.map(toast => toast.text)).toEqual(['Forbidden'])
		failing.wrapper.unmount()
		useToasts().toasts.value.forEach(toast => useToasts().dismiss(toast.id))

		const world = {...plants(), refuses: (path: string) => path.endsWith('/relations')}
		const half = await open(world)
		await half.wrapper.find('[data-add-subtask] input').setValue('Ficus')
		await half.wrapper.find('[data-add-subtask]').trigger('submit')
		for (let turn = 0; turn < 6; turn++) {
			await flushPromises()
		}
		// It is in the list, and isn't made a second time by trying again.
		expect(world.tasks.map(task => task.title)).toContain('Ficus')
		expect((half.wrapper.find('[data-add-subtask] input').element as HTMLInputElement).value).toBe('')
		expect(useToasts().toasts.value.map(toast => toast.text)).toEqual(['The task was added to the list, but couldn\'t be made a subtask.'])
		expect(listed(half.wrapper)).toEqual(['Fern', 'CactusInbox ✓'])
	})

	it('takes one out, which leaves it a task', async () => {
		const world = plants()
		const {wrapper, sent} = await open(world)
		const out = wrapper.find('[data-subtask="7"] [data-out]')
		expect(out.attributes('aria-label')).toBe('Take Cactus out: it stays a task, and is no longer a subtask')
		await out.trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['DELETE /tasks/7/relations/parenttask/5 undefined'])
		expect(listed(wrapper)).toEqual(['Fern'])
		expect(world.tasks.find(task => task.id === 7)?.deleted).toBeFalsy()
	})

	it('has nothing to change a subtask with that is in a list the person can only read', async () => {
		const world = plants()
		world.tasks.push({id: 9, title: 'Orchid', project_id: 3}, {id: 10, title: 'Moss', project_id: 4})
		world.parents = {...world.parents, 9: [5], 10: [5]}
		const {wrapper} = await open(world)
		expect(listed(wrapper)).toEqual(['Fern', 'CactusInbox ✓', 'OrchidRead only', 'MossPut away'])
		// Read only, and archived: checking off and taking out are changes to the subtask.
		for (const id of [9, 10]) {
			expect(wrapper.find(`[data-subtask="${id}"] input[type="checkbox"]`).attributes('disabled')).toBeDefined()
			expect(wrapper.find(`[data-subtask="${id}"] [data-out]`).exists()).toBe(false)
		}
		expect(wrapper.find('[data-subtask="7"] [data-out]').exists()).toBe(true)
		expect(wrapper.find('[data-subtask="6"] input[type="checkbox"]').attributes('disabled')).toBeUndefined()
	})

	it('says the next date of a repeating subtask that a list has loaded', async () => {
		const world = plants()
		world.tasks[1]!.due_date = '2026-12-24T06:00:00Z'
		world.schedules = {6: {has_time: false, timezone: 'America/Chicago', rrule: 'FREQ=DAILY'}}
		const {wrapper, queryClient} = await open(world)
		// As a list that shows it holds it.
		queryClient.setQueryData(['tasks', 'list', 2, 'open', 'manual'], {pageParams: [1], pages: [{tasks: [], schedules: [{task_id: 6, ...world.schedules[6]}], page: 1, pages: 1}]})
		await wrapper.find('[data-subtask="6"] input[type="checkbox"]').setValue(true)
		await flushPromises()
		expect(useToasts().toasts.value.map(toast => toast.text)).toEqual(['Done. Next: Fri 25 Dec'])
	})

	it('brings a checked subtask to its parent\'s row in a list, also when the subtask is held nowhere itself', async () => {
		const {wrapper, queryClient} = await open(plants())
		// A list holds the parent; the subtask is only in the parent's copies.
		const parent = queryClient.getQueryData<One>(oneKey(5))!.task
		const key = ['tasks', 'list', 2, 'open', 'manual']
		queryClient.setQueryData(key, {pageParams: [1], pages: [{tasks: [parent], schedules: [], page: 1, pages: 1}]})
		const inList = () => queryClient.getQueryData<{pages: {tasks: One['task'][]}[]}>(key)!.pages[0]!.tasks[0]!.related_tasks?.subtask?.find(each => each.id === 6)?.done
		expect(inList()).toBeFalsy()
		await wrapper.find('[data-subtask="6"] input[type="checkbox"]').setValue(true)
		await flushPromises()
		expect(inList()).toBe(true)
	})

	it('says so when one can\'t be taken out, and shows it again', async () => {
		const {wrapper} = await open({...plants(), refuses: path => path.includes('/relations')})
		await wrapper.find('[data-subtask="7"] [data-out]').trigger('click')
		for (let turn = 0; turn < 6; turn++) {
			await flushPromises()
		}
		expect(useToasts().toasts.value.map(toast => toast.text)).toEqual(['Forbidden'])
		expect(listed(wrapper)).toEqual(['Fern', 'CactusInbox ✓'])
	})

	it('says what the task is under itself, and takes it out from there', async () => {
		const {wrapper, sent} = await open(plants(), 6)
		const under = wrapper.find('[data-under="5"]')
		expect(under.text().replace(/\s+/g, ' ')).toBe('Subtask ofWater the plants Take out')
		expect(under.find('a').attributes('href')).toBe('/tasks/5')
		await under.find('[data-leave]').trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['DELETE /tasks/6/relations/parenttask/5 undefined'])
		expect(wrapper.find('[data-under]').exists()).toBe(false)
	})

	it('shows them to someone who may only read the task, with nothing to change them', async () => {
		const world = plants()
		world.tasks[0]!.project_id = 3
		const {wrapper, sent} = await open(world)
		expect(wrapper.find('[data-read-only]').exists()).toBe(true)
		expect(listed(wrapper)).toEqual(['FernHouse', 'CactusInbox ✓'])
		expect(wrapper.find('[data-add-subtask]').exists()).toBe(false)
		expect(wrapper.find('[data-out]').exists()).toBe(false)
		expect(wrapper.find('[data-subtask="6"] input[type="checkbox"]').attributes('disabled')).toBeDefined()
		expect(sent).toEqual([])

		// And nothing at all of subtasks where there are none to show.
		wrapper.unmount()
		const none = await open(home({project_id: 3}))
		expect(none.wrapper.find('[data-subtasks]').exists()).toBe(false)
	})
})

describe('comments in the panel', () => {
	const sam = {id: 2, username: 'sam', name: 'Sam Doe'}
	const robin = {id: 1, username: 'robin'}
	/** Water the plants (5) with a comment by Sam and a later one by the person, Robin. */
	const talked = (): World => ({
		...home(),
		comments: {5: [
			{id: 1, comment: '<p>Did the fern get any?</p>', author: sam, created: '2026-12-17T15:00:00Z', updated: '2026-12-17T15:00:00Z'},
			{id: 2, comment: '<p>Yes, <mention-user data-id="sam" data-label="Sam Doe"></mention-user></p>', author: robin, created: '2026-12-18T16:30:00Z', updated: '2026-12-18T16:30:00Z'},
		]},
	})
	const said = (wrapper: VueWrapper) => wrapper.findAll('[data-comment]').map(each => each.text().replace(/\s+/g, ' '))
	const bodies = (wrapper: VueWrapper) => wrapper.findAll('[data-comment-body]').map(each => each.element.innerHTML)
	const box = (wrapper: VueWrapper) => wrapper.find('[data-comment-new] [data-comment-text]')
	/** Writes in a comment's field the way a person does, with the caret at the end. */
	async function write(field: ReturnType<VueWrapper['find']>, text: string): Promise<void> {
		const element = field.element as HTMLTextAreaElement
		element.value = text
		element.setSelectionRange(text.length, text.length)
		await field.trigger('input')
	}

	it('lists them oldest first, with who and when', async () => {
		const {wrapper} = await open(talked())
		expect(said(wrapper)).toEqual([
			'Sam DoeYesterday, 9:00 AMDid the fern get any?',
			'robinToday, 10:30 AMYes, @Sam Doe Change Delete',
		])
		expect(wrapper.find('[data-comments] h3').text().replace(/\s+/g, ' ')).toBe('Comments 2')
		expect(wrapper.find('[data-comment="1"] time').attributes('datetime')).toBe('2026-12-17T15:00:00Z')
	})

	it('shows what is in one as text: markup in it can\'t run, and loads nothing', async () => {
		const world = talked()
		world.comments![5]![0]!.comment = '<p onclick="alert(1)">Look<script>alert(1)</script><img src="https://example.com/x.png" onerror="alert(1)"></p><a href="javascript:alert(1)">here</a><iframe src="https://example.com"></iframe>'
		const {wrapper} = await open(world)
		expect(bodies(wrapper)[0]).toBe('<p>Look[image]</p><a target="_blank" rel="noopener noreferrer nofollow">here</a>')
		expect(wrapper.find('[data-comments]').html()).not.toMatch(/script|onclick|onerror|iframe|example\.com/)
	})

	it('sends what is written as text, and tells the people named with an @', async () => {
		const {wrapper, sent} = await open(talked())
		await box(wrapper).trigger('focus')
		await flushPromises()
		;(box(wrapper).element as HTMLTextAreaElement).focus()
		await write(box(wrapper), 'Thanks @sam!\n<b>Done</b>')
		await wrapper.find('[data-comment-new]').trigger('submit')
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /tasks/5/comments {"comment":"<p>Thanks <mention-user data-id=\\"sam\\" data-label=\\"Sam Doe\\"></mention-user>!</p><p>&lt;b&gt;Done&lt;/b&gt;</p>"}'])
		expect(said(wrapper)[2]).toBe('robinToday, 12:01 PMThanks @Sam Doe!<b>Done</b> Change Delete')
		// The keyboard is still in the field: the next comment is written without reaching for it.
		expect(document.activeElement).toBe(box(wrapper).element)
		expect((box(wrapper).element as HTMLTextAreaElement).value).toBe('')
	})

	it('offers the people who can see the task after an @, and writes the one chosen', async () => {
		const {wrapper} = await open(talked())
		await box(wrapper).trigger('focus')
		await flushPromises()
		await write(box(wrapper), 'Ask @')
		expect(wrapper.findAll('[data-comment-new] [data-mention]').map(each => each.attributes('data-mention'))).toEqual(['robin', 'sam'])
		expect(box(wrapper).attributes('aria-expanded')).toBe('true')
		await write(box(wrapper), 'Ask @do')
		expect(wrapper.findAll('[data-comment-new] [data-mention]').map(each => each.text().replace(/\s+/g, ' '))).toEqual(['Sam Doe@sam'])
		await box(wrapper).trigger('keydown', {key: 'Enter'})
		await flushPromises()
		expect((box(wrapper).element as HTMLTextAreaElement).value).toBe('Ask @sam ')
		expect(box(wrapper).attributes('aria-expanded')).toBe('false')
	})

	it('closes the offer with Escape, and not the task', async () => {
		const {wrapper} = await open(talked())
		await box(wrapper).trigger('focus')
		await flushPromises()
		await write(box(wrapper), '@')
		// As a key is pressed: down, and up again.
		await box(wrapper).trigger('keydown', {key: 'Escape'})
		await box(wrapper).trigger('keyup', {key: 'Escape'})
		expect(box(wrapper).attributes('aria-expanded')).toBe('false')
		expect(wrapper.emitted('close')).toBeUndefined()
		expect((box(wrapper).element as HTMLTextAreaElement).value).toBe('@')
	})

	it('keeps the task open on Escape while a comment is written and not sent', async () => {
		const {wrapper} = await open(talked())
		// Nothing written: Escape closes the task, as anywhere in it.
		await box(wrapper).trigger('keydown', {key: 'Escape'})
		expect(wrapper.emitted('close')).toHaveLength(1)
		await write(box(wrapper), 'Half a thought')
		await box(wrapper).trigger('keydown', {key: 'Escape'})
		expect(wrapper.emitted('close')).toHaveLength(1)
		expect((box(wrapper).element as HTMLTextAreaElement).value).toBe('Half a thought')
	})

	it('is on the first person again when other letters are written', async () => {
		const world = talked()
		world.people = {2: [robin, {id: 3, username: 'rae'}, sam, {id: 4, username: 'sol'}]}
		const {wrapper} = await open(world)
		await box(wrapper).trigger('focus')
		await flushPromises()
		await write(box(wrapper), '@')
		await box(wrapper).trigger('keydown', {key: 'ArrowDown'})
		await box(wrapper).trigger('keydown', {key: 'ArrowDown'})
		// On the third of all four: sam.
		expect(wrapper.find('[data-comment-new] [aria-selected="true"]').attributes('data-mention')).toBe('sam')
		await write(box(wrapper), '@r')
		expect(wrapper.find('[data-comment-new] [aria-selected="true"]').attributes('data-mention')).toBe('robin')
		await box(wrapper).trigger('keydown', {key: 'Enter'})
		await flushPromises()
		expect((box(wrapper).element as HTMLTextAreaElement).value).toBe('@robin ')
	})

	it('keeps what was written when it couldn\'t be sent', async () => {
		const {wrapper} = await open({...talked(), refuses: path => path.endsWith('/comments')})
		await write(box(wrapper), 'Hello')
		await wrapper.find('[data-comment-new]').trigger('submit')
		await flushPromises()
		expect(toasts()).toEqual(['Forbidden'])
		expect((box(wrapper).element as HTMLTextAreaElement).value).toBe('Hello')
		expect(said(wrapper)).toHaveLength(2)
	})

	it('lets a person change their own, as the text it was written as', async () => {
		const {wrapper, sent} = await open(talked())
		// Not someone else's.
		expect(wrapper.find('[data-comment="1"] [data-comment-change]').exists()).toBe(false)
		expect(wrapper.find('[data-comment="1"] [data-comment-delete]').exists()).toBe(false)
		await wrapper.find('[data-comment="2"] [data-comment-change]').trigger('click')
		const field = wrapper.find('[data-comment="2"] [data-comment-text]')
		expect((field.element as HTMLTextAreaElement).value).toBe('Yes, @sam')
		await field.trigger('focus')
		await flushPromises()
		await write(field, 'Yes, @sam. Twice.')
		await wrapper.find('[data-comment="2"] form').trigger('submit')
		await flushPromises()
		expect(changes(sent)).toEqual(['PUT /tasks/5/comments/2 {"comment":"<p>Yes, <mention-user data-id=\\"sam\\" data-label=\\"Sam Doe\\"></mention-user>. Twice.</p>"}'])
		expect(said(wrapper)[1]).toBe('robinToday, 10:30 AM(changed)Yes, @Sam Doe. Twice. Change Delete')
	})

	it('keeps who a comment names through a change, also someone who isn\'t among the people now', async () => {
		const world = talked()
		// Sam can no longer be found among the list's people.
		world.people = {2: [robin]}
		const {wrapper, sent} = await open(world)
		await wrapper.find('[data-comment="2"] [data-comment-change]').trigger('click')
		await flushPromises()
		// Saved without the keyboard ever having been in the field.
		await wrapper.find('[data-comment="2"] form').trigger('submit')
		await flushPromises()
		expect(changes(sent)).toEqual(['PUT /tasks/5/comments/2 {"comment":"<p>Yes, <mention-user data-id=\\"sam\\" data-label=\\"Sam Doe\\"></mention-user></p>"}'])
	})

	it('doesn\'t send what names someone until the people are known: it would go as text, and tell no one', async () => {
		let letGo = () => {}
		const held = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {wrapper, sent} = await open({...talked(), holds: path => path.includes('/users/search') ? held : undefined})
		await box(wrapper).trigger('focus')
		await write(box(wrapper), 'Hi @sam')
		expect(wrapper.find('[data-comment-new] [data-comment-send]').attributes('disabled')).toBeDefined()
		await box(wrapper).trigger('keydown', {key: 'Enter', ctrlKey: true})
		await flushPromises()
		expect(sent).toEqual([])
		letGo()
		await flushPromises()
		expect(wrapper.find('[data-comment-new] [data-comment-send]').attributes('disabled')).toBeUndefined()
		await box(wrapper).trigger('keydown', {key: 'Enter', ctrlKey: true})
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /tasks/5/comments {"comment":"<p>Hi <mention-user data-id=\\"sam\\" data-label=\\"Sam Doe\\"></mention-user></p>"}'])
	})

	it('leaves the keys of an input method that is putting text together to it', async () => {
		const {wrapper} = await open(talked())
		await box(wrapper).trigger('focus')
		await flushPromises()
		await write(box(wrapper), '@sa')
		await box(wrapper).trigger('keydown', {key: 'Enter', isComposing: true})
		await flushPromises()
		expect((box(wrapper).element as HTMLTextAreaElement).value).toBe('@sa')
		expect(box(wrapper).attributes('aria-expanded')).toBe('true')
	})

	it('keeps the keyboard where the person is: in the field of a change, on the second Delete', async () => {
		const {wrapper} = await open(talked())
		await wrapper.find('[data-comment="2"] [data-comment-change]').trigger('click')
		await flushPromises()
		expect(document.activeElement).toBe(wrapper.find('[data-comment="2"] [data-comment-text]').element)
		await wrapper.find('[data-comment="2"] [data-comment-cancel]').trigger('click')
		await flushPromises()
		expect(document.activeElement).toBe(wrapper.find('[data-comment="2"] [data-comment-change]').element)
		await wrapper.find('[data-comment="2"] [data-comment-delete]').trigger('click')
		await flushPromises()
		expect(document.activeElement).toBe(wrapper.find('[data-comment="2"] [data-comment-delete-yes]').element)
		await wrapper.find('[data-comment="2"] [data-comment-delete-yes]').trigger('click')
		await flushPromises()
		expect(document.activeElement).toBe(wrapper.find('[data-comments] h3').element)
	})

	it('leaves a change with Cancel or Escape, and the task stays open', async () => {
		const {wrapper, sent} = await open(talked())
		await wrapper.find('[data-comment="2"] [data-comment-change]').trigger('click')
		await write(wrapper.find('[data-comment="2"] [data-comment-text]'), 'Other')
		await wrapper.find('[data-comment="2"] [data-comment-text]').trigger('keydown', {key: 'Escape'})
		expect(wrapper.find('[data-comment="2"] [data-comment-text]').exists()).toBe(false)
		expect(wrapper.emitted('close')).toBeUndefined()
		expect(sent).toEqual([])
		expect(said(wrapper)[1]).toContain('Yes, @Sam Doe')
	})

	it('sends one written in the classic app with more than text there to be changed', async () => {
		const world = talked()
		world.comments![5]![1]!.comment = '<p>Yes, <strong>twice</strong></p>'
		const {wrapper} = await open(world)
		expect(wrapper.find('[data-comment="2"] [data-comment-change]').exists()).toBe(false)
		expect(wrapper.find('[data-comment="2"] [data-comment-foreign]').attributes('href')).toBe('/classic/tasks/5')
		expect(wrapper.find('[data-comment="2"] [data-comment-delete]').exists()).toBe(true)
	})

	it('deletes a person\'s own once they have said so twice', async () => {
		const {wrapper, sent} = await open(talked())
		await wrapper.find('[data-comment="2"] [data-comment-delete]').trigger('click')
		expect(sent).toEqual([])
		expect(wrapper.find('[data-comment="2"]').text()).toContain('Delete this comment?')
		await wrapper.find('[data-comment="2"] [data-comment-delete-yes]').trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['DELETE /tasks/5/comments/2 undefined'])
		expect(said(wrapper)).toEqual(['Sam DoeYesterday, 9:00 AMDid the fern get any?'])
	})

	it('brings the count on the task\'s row along', async () => {
		const {wrapper, queryClient} = await open(talked())
		const key = ['tasks', 'list', 2, 'open', 'manual']
		queryClient.setQueryData(key, {pageParams: [1], pages: [{tasks: [{id: 5, title: 'Water the plants', project_id: 2, comment_count: 2}], schedules: [], page: 1, pages: 1}]})
		const counted = () => queryClient.getQueryData<{pages: {tasks: One['task'][]}[]}>(key)!.pages[0]!.tasks[0]!.comment_count
		await write(box(wrapper), 'One more')
		await wrapper.find('[data-comment-new]').trigger('submit')
		await flushPromises()
		expect(counted()).toBe(3)
		await wrapper.find('[data-comment="2"] [data-comment-delete]').trigger('click')
		await wrapper.find('[data-comment="2"] [data-comment-delete-yes]').trigger('click')
		await flushPromises()
		expect(counted()).toBe(2)
	})

	it('is brought to the comment its address names, which a notification opens', async () => {
		const world = talked()
		server(world)
		await startSession()
		await flushPromises()
		const router = createRouter({history: createMemoryHistory(), routes: [{path: '/tasks/:id', name: 'task', component: {template: '<i />'}}]})
		await router.push('/tasks/5#comment-1')
		const wrapper = mount(TaskPanel, {
			props: {id: 5},
			global: {plugins: [router, [VueQueryPlugin, {queryClient: new QueryClient({defaultOptions: {queries: {retry: false}}})}]]},
			attachTo: document.body,
		})
		await flushPromises()
		expect(document.activeElement).toBe(wrapper.find('[data-comment="1"]').element)
		expect(wrapper.find('[data-comment="1"]').classes()).toContain('bg-primary-soft')
		expect(wrapper.find('[data-comment="2"]').classes()).not.toContain('bg-primary-soft')
	})

	it('shows them to someone who can only read the task, with nothing to write in', async () => {
		const world = talked()
		world.tasks[0]!.project_id = 3
		const {wrapper} = await open(world)
		expect(said(wrapper)).toEqual([
			'Sam DoeYesterday, 9:00 AMDid the fern get any?',
			'robinToday, 10:30 AMYes, @Sam Doe',
		])
		expect(wrapper.find('[data-comment-text]').exists()).toBe(false)
		world.comments = {}
		wrapper.unmount()
		const none = await open(world)
		expect(none.wrapper.find('[data-comments]').text().replace(/\s+/g, ' ')).toBe('Comments None')
	})
})

describe('finding a time for a task', () => {
	const times = {
		slots: [
			{start: '2026-12-23T15:00:00Z', end: '2026-12-23T16:00:00Z', reason: 'A quiet <b>morning</b>.'},
			{start: '2026-12-24T23:30:00Z', end: '2026-12-25T00:30:00Z', reason: ''},
		],
	}
	const finding = (finds: NonNullable<World['ai']>['finds'], more: Partial<World> = {}): World => ({...home(), ai: {ready: true, finds}, ...more})
	const look = async (wrapper: VueWrapper) => {
		await wrapper.find('[data-find="ask"]').trigger('click')
		await flushPromises()
	}
	const offered = (wrapper: VueWrapper) => wrapper.findAll('[data-find="time"]').map(each => each.findAll('span').map(span => span.text()))

	it('isn\'t offered where the server has no language model', async () => {
		const {wrapper} = await open(home())
		expect(wrapper.find('[data-find]').exists()).toBe(false)
		const ready = await open({...home(), ai: {ready: true}})
		expect(ready.wrapper.find('[data-find="ask"]').text()).toBe('Find a time')
	})

	it('shows the times that are free, in the task\'s time zone, with the model\'s reason as text', async () => {
		const asked: unknown[] = []
		const {wrapper, sent} = await open(finding((task, zone) => {
			asked.push([task, zone])
			return times
		}))
		await look(wrapper)
		expect(asked).toEqual([[5, 'America/Chicago']])
		const shown = offered(wrapper)
		expect(shown).toHaveLength(2)
		expect(shown[0]?.[0]).toMatch(/, 9:00 AM to 10:00 AM$/)
		expect(shown[0]?.[1]).toBe('A quiet <b>morning</b>.')
		expect(shown[1]).toHaveLength(1)
		expect(shown[1]?.[0]).toMatch(/, 5:30 PM to 6:30 PM$/)
		expect(wrapper.find('[data-find="missing"]').exists()).toBe(false)
		// Looking changes nothing.
		expect(changes(sent)).toEqual(['POST /ai/schedule {"task_id":5,"timezone":"America/Chicago"}'])
	})

	it('asks once more when a search that was given up is still ending on the server', async () => {
		const world = finding(() => times)
		world.ai!.busy = 1
		const {wrapper, sent} = await open(world)
		await look(wrapper)
		await new Promise(resolve => setTimeout(resolve, 450))
		await flushPromises()
		expect(offered(wrapper)).toHaveLength(2)
		expect(changes(sent)).toHaveLength(2)

		// Twice busy is someone's other search: said, not asked for ever.
		const other = finding(() => times)
		other.ai!.busy = 2
		const again = await open(other)
		await look(again.wrapper)
		await new Promise(resolve => setTimeout(resolve, 450))
		await flushPromises()
		expect(offered(again.wrapper)).toHaveLength(0)
		expect(again.wrapper.find('[data-find]').exists()).toBe(true)
	})

	it('asks for times as long as the task takes, where it says', async () => {
		const world = finding(() => times)
		world.tasks = [{...world.tasks![0]!, due_date: '2026-12-24T15:00:00Z', end_date: '2026-12-24T18:00:00Z'}]
		world.schedules = {5: {has_time: true, timezone: 'America/Chicago'}}
		const {wrapper, sent} = await open(world)
		await look(wrapper)
		expect(changes(sent)).toEqual(['POST /ai/schedule {"task_id":5,"timezone":"America/Chicago","minutes":180}'])
	})

	it('isn\'t offered for a task that takes longer than a time is found for', async () => {
		const world = finding(() => times)
		world.tasks = [{...world.tasks![0]!, due_date: '2026-12-24T15:00:00Z', end_date: '2026-12-25T01:00:00Z'}]
		world.schedules = {5: {has_time: true, timezone: 'America/Chicago'}}
		const {wrapper} = await open(world)
		expect(wrapper.find('[data-find]').exists()).toBe(false)
	})

	it('sets when the task is due, and when it ends, to the time that is taken', async () => {
		const {wrapper, sent} = await open(finding(() => times))
		await look(wrapper)
		await wrapper.findAll('[data-find="time"]')[1]!.trigger('click')
		await flushPromises()
		expect(changes(sent).slice(1)).toEqual([
			'PATCH /tasks/5/schedule [{"op":"add","path":"/has_time","value":true},{"op":"add","path":"/timezone","value":"America/Chicago"}]',
			'PATCH /tasks/5 [{"op":"add","path":"/due_date","value":"2026-12-24T23:30:00.000Z"},{"op":"add","path":"/end_date","value":"2026-12-25T00:30:00.000Z"}]',
		])
		expect((wrapper.find('[data-when="day"]').element as HTMLInputElement).value).toBe('2026-12-24')
		expect((wrapper.find('[data-when="time"]').element as HTMLInputElement).value).toBe('17:30')
		expect(wrapper.find('[data-find="time"]').exists()).toBe(false)
	})

	it('looks where the person is, and shows the times where the task is', async () => {
		const asked: unknown[] = []
		const {wrapper} = await open(finding((task, zone) => {
			asked.push(zone)
			return times
		}, {schedules: {5: {has_time: true, timezone: 'Europe/Berlin'}}}))
		await look(wrapper)
		expect(asked).toEqual(['America/Chicago'])
		expect(offered(wrapper)[0]?.[0]).toMatch(/, 4:00 PM to 5:00 PM$/)
	})

	it('says whose calendar couldn\'t be looked at, and when no time is free', async () => {
		const {wrapper} = await open(finding(() => ({...times, calendars_missing: ['sam']})))
		await look(wrapper)
		expect(wrapper.find('[data-find="missing"]').text()).toContain('sam\'s calendar couldn\'t be looked at')

		const two = await open(finding(() => ({slots: [], calendars_missing: ['robin', 'sam']})))
		await look(two.wrapper)
		expect(two.wrapper.find('[data-find="none"]').text()).toBe('No time is free in the days ahead.')
		expect(two.wrapper.find('[data-find="missing"]').text()).toContain('The calendars of robin and sam couldn\'t be looked at')

		expect(two.wrapper.find('[data-find="private"]').exists()).toBe(false)

		const kept = await open(finding(() => ({...times, not_sharing: ['sam']})))
		await look(kept.wrapper)
		expect(kept.wrapper.find('[data-find="private"]').text()).toContain('sam hasn\'t named you as someone who may see when they are free')
		const both = await open(finding(() => ({...times, not_sharing: ['robin', 'sam']})))
		await look(both.wrapper)
		expect(both.wrapper.find('[data-find="private"]').text()).toContain('robin and sam haven\'t named you as someone who may see when they are free')

		// The server says whether it looked until the task is due: an overdue task has the days ahead.
		const due = await open(finding(() => ({slots: [], until_due: true})))
		await look(due.wrapper)
		expect(due.wrapper.find('[data-find="none"]').text()).toBe('No time is free before this is due.')
	})

	it('says that it is looking, and so when it couldn\'t', async () => {
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {wrapper, sent} = await open(finding(() => times, {holdsChange: path => path === '/ai/schedule' ? waits : undefined}))
		await look(wrapper)
		expect(wrapper.find('[data-find] [role="status"]').text()).toBe('Looking for a time that is free…')
		// A second tap meanwhile asks nothing more.
		await look(wrapper)
		letGo()
		await flushPromises()
		expect(sent.filter(each => each.path === '/ai/schedule')).toHaveLength(1)
		expect(offered(wrapper)).toHaveLength(2)

		// The panel going on to another task gives the looking up: the next task can be asked for at once.
		const held = await open(finding(() => times, {
			tasks: [{id: 5, title: 'Water the plants', project_id: 2}, {id: 6, title: 'Feed the cat', project_id: 2}],
			holdsChange: (path, body) => path === '/ai/schedule' && (body as {task_id: number}).task_id === 5 ? new Promise<void>(() => {}) : undefined,
		}))
		await look(held.wrapper)
		expect(held.wrapper.find('[data-find] [role="status"]').exists()).toBe(true)
		const givenUp = vi.spyOn(AbortController.prototype, 'abort')
		await held.wrapper.setProps({id: 6})
		await flushPromises()
		expect(givenUp).toHaveBeenCalled()
		givenUp.mockRestore()
		expect(held.wrapper.find('[data-find] [role="status"]').exists()).toBe(false)
		await look(held.wrapper)
		expect(offered(held.wrapper)).toHaveLength(2)

		const down = await open(finding(() => times, {refuses: path => path === '/ai/schedule'}))
		await look(down.wrapper)
		expect(down.wrapper.find('[data-find] [role="alert"]').text()).toBe('The server has a problem. Try again in a moment.')
		expect(down.wrapper.find('[data-find="time"]').exists()).toBe(false)
	})
})
