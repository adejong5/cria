// The panel's own tests run in another test DOM, which its notes need and
// which can't carry a file's bytes in a request. These run in the usual one.
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {oneKey} from '@/client/queries/keys'
import {type One} from '@/client/queries/tasks'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import TaskPanel from '@/components/tasks/TaskPanel.vue'
import {resetUploads} from '@/attachments/uploads'
import {useToasts} from '@/components/ui/toasts'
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

async function open(world: World, id = 5, queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})) {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes: [
		{path: '/today', name: 'today', component: {template: '<i />'}},
		{path: '/tasks/:id', name: 'task', component: {template: '<i />'}},
	]})
	await router.push(`/tasks/${id}`)
	const wrapper = mount(TaskPanel, {
		props: {id},
		global: {plugins: [router, [VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent, router, queryClient}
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

describe('attachments in the panel', () => {
	/** Water the plants (5) with a photo and a text file. */
	const filed = (): World => ({
		...home(),
		attachments: {5: [
			{id: 1, task_id: 5, file: {id: 1, name: 'fern.png', mime: 'image/png', size: 348_160}, created_by: {id: 2, username: 'sam', name: 'Sam Doe'}},
			{id: 2, task_id: 5, file: {id: 2, name: 'notes.txt', mime: 'text/plain; charset=utf-8', size: 5}, created_by: {id: 1, username: 'robin'}},
		]},
	})
	const listed = (wrapper: VueWrapper) => wrapper.findAll('[data-attachment]').map(each => each.text().replace(/\s+/g, ' '))
	const sending = (wrapper: VueWrapper) => wrapper.findAll('[data-upload]').map(each => `${each.attributes('data-upload')}: ${each.find('[data-upload-progress]').text()}`)
	const file = (name: string, bytes: number, type = 'text/plain') => new File(['x'.repeat(bytes)], name, {type})
	/** Chooses files the way a person does: in the file chooser the button opens. */
	async function choose(wrapper: VueWrapper, ...files: File[]): Promise<void> {
		const field = wrapper.find('[data-attachment-files]')
		Object.defineProperty(field.element, 'files', {value: files, configurable: true})
		await field.trigger('change')
		await flushPromises()
	}
	/** An upload that is held back until it is let go. */
	function held() {
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		return {holdsUpload: () => waits, letGo}
	}

	beforeEach(() => {
		resetUploads()
		// The test DOM has no addresses for bytes held in the page.
		let made = 0
		vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: vi.fn(() => `blob:made-${++made}`), revokeObjectURL: vi.fn()}))
	})

	it('lists them with their size and who added them; a picture shows small', async () => {
		const {wrapper, sent} = await open(filed())
		expect(listed(wrapper)).toEqual(['fern.png340 KB · added by Sam Doe Download', 'notes.txt5 B · added by robin Download'])
		expect(wrapper.find('[data-attachments] h3').text().replace(/\s+/g, ' ')).toBe('Attachments 2')
		expect(wrapper.find('[data-attachment="1"] [data-thumb]').attributes('src')).toBe('blob:made-1')
		expect(wrapper.find('[data-attachment="2"] [data-attachment-open]').exists()).toBe(false)
		// The picture's small copy is asked of the server, not the picture itself.
		expect(sent.asked.filter(path => path.includes('/attachments/'))).toEqual(['/tasks/5/attachments/1/preview?size=md'])
		expect(wrapper.find('[data-attachments]').text()).toContain('Up to 20 MB each.')
	})

	it('says how far an upload is, and lists the file once the server has it', async () => {
		const upload = held()
		const {wrapper, sent} = await open({...filed(), holdsUpload: upload.holdsUpload})
		await choose(wrapper, file('list.txt', 2048))
		expect(sending(wrapper)).toEqual(['list.txt: 1 KB of 2 KB'])
		expect(wrapper.find('[data-upload] progress').attributes('value')).toBe('1024')
		expect(wrapper.find('[data-upload] progress').attributes('max')).toBe('2048')
		expect(sent).toEqual([])
		upload.letGo()
		await flushPromises()
		expect(sending(wrapper)).toEqual([])
		expect(changes(sent)).toEqual(['POST /tasks/5/attachments {"files":["list.txt"]}'])
		expect(listed(wrapper)[2]).toBe('list.txt2 KB · added by robin Download')
		// What the server answered is added to the list: the list isn't asked for again.
		expect(sent.asked.filter(path => path.startsWith('/tasks/5/attachments?'))).toHaveLength(1)
		expect(toasts()).toEqual([])
	})

	it('sends one file after the other: a server that keeps its data in one file takes one at a time', async () => {
		const upload = held()
		const {wrapper, sent} = await open({...filed(), holdsUpload: upload.holdsUpload})
		await choose(wrapper, file('one.txt', 2048), file('two.txt', 4096))
		expect(sending(wrapper)).toEqual(['one.txt: 1 KB of 2 KB', 'two.txt: Waiting'])
		// One that hasn't begun is simply not sent.
		await wrapper.findAll('[data-upload-cancel]')[1]!.trigger('click')
		expect(sending(wrapper)).toEqual(['one.txt: 1 KB of 2 KB'])
		await choose(wrapper, file('three.txt', 10))
		upload.letGo()
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /tasks/5/attachments {"files":["one.txt"]}', 'POST /tasks/5/attachments {"files":["three.txt"]}'])
		expect(sending(wrapper)).toEqual([])
	})

	it('cancels an upload on its way: the server never has it, and nothing is said', async () => {
		const upload = held()
		const {wrapper, sent} = await open({...filed(), holdsUpload: upload.holdsUpload})
		await choose(wrapper, file('list.txt', 2048))
		await wrapper.find('[data-upload-cancel]').trigger('click')
		await flushPromises()
		expect(sending(wrapper)).toEqual([])
		upload.letGo()
		await flushPromises()
		expect(sent).toEqual([])
		expect(listed(wrapper)).toHaveLength(2)
		expect(toasts()).toEqual([])
	})

	it('offers no Cancel once all of a file has gone: the server is saving it', async () => {
		const saved = held()
		const {wrapper} = await open({...filed(), holdsSaved: saved.holdsUpload})
		await choose(wrapper, file('list.txt', 2048))
		expect(sending(wrapper)).toEqual(['list.txt: Saving…'])
		expect(wrapper.find('[data-upload-cancel]').exists()).toBe(false)
		saved.letGo()
		await flushPromises()
		expect(sending(wrapper)).toEqual([])
		expect(listed(wrapper)).toHaveLength(3)
	})

	it('asks what the server has after a cancel: it may have had all of the file by then', async () => {
		const upload = held()
		const {wrapper, sent} = await open({...filed(), holdsUpload: upload.holdsUpload})
		await choose(wrapper, file('list.txt', 2048))
		const before = sent.asked.filter(path => path.startsWith('/tasks/5/attachments?')).length
		await wrapper.find('[data-upload-cancel]').trigger('click')
		await flushPromises()
		expect(sent.asked.filter(path => path.startsWith('/tasks/5/attachments?'))).toHaveLength(before + 1)
	})

	it('removes one without asking for the whole list again', async () => {
		const {wrapper, sent} = await open(filed())
		await wrapper.find('[data-attachment="2"] [data-attachment-remove]').trigger('click')
		await wrapper.find('[data-attachment="2"] [data-attachment-remove-yes]').trigger('click')
		await flushPromises()
		expect(sent.asked.filter(path => path.startsWith('/tasks/5/attachments?'))).toHaveLength(1)
		expect(listed(wrapper)).toHaveLength(1)
	})

	it('keeps the task\'s own count of them in step, which a list\'s row shows', async () => {
		// As the server gives a task: with its attachments on it.
		const world = filed()
		world.tasks[0]!.attachments = world.attachments![5]
		const {wrapper, queryClient} = await open(world)
		const onTask = () => queryClient.getQueryData<One>(oneKey(5))?.task.attachments?.map(each => each.file?.name)
		await choose(wrapper, file('list.txt', 10))
		expect(onTask()).toEqual(['fern.png', 'notes.txt', 'list.txt'])
		await wrapper.find('[data-attachment="2"] [data-attachment-remove]').trigger('click')
		await wrapper.find('[data-attachment="2"] [data-attachment-remove-yes]').trigger('click')
		await flushPromises()
		expect(onTask()).toEqual(['fern.png', 'list.txt'])
	})

	it('lets an empty file be cancelled while it waits', async () => {
		const upload = held()
		const {wrapper, sent} = await open({...filed(), holdsUpload: upload.holdsUpload})
		await choose(wrapper, file('one.txt', 2048), file('empty.txt', 0))
		expect(sending(wrapper)).toEqual(['one.txt: 1 KB of 2 KB', 'empty.txt: Waiting'])
		await wrapper.find('[data-upload="empty.txt"] [data-upload-cancel]').trigger('click')
		upload.letGo()
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /tasks/5/attachments {"files":["one.txt"]}'])
	})

	it('turns down a file over the server\'s limit before any of it is sent, and names the limit', async () => {
		const {wrapper, sent} = await open({...filed(), maxFileSize: '1MB'})
		expect(wrapper.find('[data-attachments]').text()).toContain('Up to 1 MB each.')
		await choose(wrapper, file('film.mov', 3 * 1024 * 1024), file('small.txt', 10))
		expect(toasts()).toEqual(['film.mov is too large: 3 MB. A file can be up to 1 MB.'])
		// One that is barely over doesn't read the same as the limit.
		await choose(wrapper, file('barely.mov', 1024 * 1024 + 1))
		expect(toasts()[1]).toBe('barely.mov is too large: a little over 1 MB. A file can be up to 1 MB.')
		// The other one goes.
		expect(changes(sent)).toEqual(['POST /tasks/5/attachments {"files":["small.txt"]}'])
		expect(listed(wrapper).map(each => each.split(/\d/)[0])).toEqual(['fern.png', 'notes.txt', 'small.txt'])
	})

	it('says so when the server turns a file down that it wasn\'t known to', async () => {
		// What the server allows couldn't be asked.
		const {wrapper, sent} = await open({...filed(), maxFileSize: '1MB', fails: path => path === '/info'})
		expect(wrapper.find('[data-attachments]').text()).not.toContain('Up to')
		await choose(wrapper, file('film.mov', 3 * 1024 * 1024))
		expect(changes(sent)).toEqual(['POST /tasks/5/attachments {"files":["film.mov"]}'])
		expect(toasts()).toEqual(['film.mov is 3 MB, which is more than this server takes.'])
		expect(listed(wrapper)).toHaveLength(2)
	})

	it('takes files dropped anywhere on the task, and a file that is pasted', async () => {
		const {wrapper, sent} = await open(filed())
		const dragged = {types: ['Files'], files: [file('dropped.txt', 3)]}
		const over = new Event('dragover', {bubbles: true, cancelable: true})
		Object.assign(over, {dataTransfer: dragged})
		wrapper.find('[aria-label="Title"]').element.dispatchEvent(over)
		// Taken: the browser doesn't open the file in place of the app.
		expect(over.defaultPrevented).toBe(true)
		await flushPromises()
		expect(wrapper.find('[data-attachments]').classes()).toContain('outline-2')
		await wrapper.find('[aria-label="Title"]').trigger('drop', {dataTransfer: dragged})
		await flushPromises()
		expect(wrapper.find('[data-attachments]').classes()).not.toContain('outline-2')

		await wrapper.find('[aria-label="Title"]').trigger('paste', {clipboardData: {files: [file('pasted.png', 4, 'image/png')], getData: () => ''}})
		await flushPromises()
		// Text that brings a picture of itself along is pasted as text.
		await wrapper.find('[aria-label="Title"]').trigger('paste', {clipboardData: {files: [file('picture-of-text.png', 4, 'image/png')], getData: () => 'Some text'}})
		await flushPromises()
		expect(changes(sent)).toEqual(['POST /tasks/5/attachments {"files":["dropped.txt"]}', 'POST /tasks/5/attachments {"files":["pasted.png"]}'])
	})

	it('removes one once the person has said so twice', async () => {
		const {wrapper, sent} = await open(filed())
		await wrapper.find('[data-attachment="2"] [data-attachment-remove]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([])
		expect(document.activeElement).toBe(wrapper.find('[data-attachment="2"] [data-attachment-remove-yes]').element)
		await wrapper.find('[data-attachment="2"] [data-attachment-remove-yes]').trigger('click')
		await flushPromises()
		expect(changes(sent)).toEqual(['DELETE /tasks/5/attachments/2 undefined'])
		expect(listed(wrapper)).toEqual(['fern.png340 KB · added by Sam Doe Download'])
		expect(document.activeElement).toBe(wrapper.find('[data-attachments] h3').element)
	})

	it('downloads a file with the person\'s sign-in, under its own name', async () => {
		const {wrapper, sent} = await open(filed())
		const clicked: string[] = []
		const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
			clicked.push(`${this.download} from ${this.href}`)
		})
		await wrapper.find('[data-attachment="2"] [data-attachment-download]').trigger('click')
		await flushPromises()
		click.mockRestore()
		expect(sent.asked).toContain('/tasks/5/attachments/2')
		expect(clicked).toEqual(['notes.txt from blob:made-2'])
	})

	it('asks again for a small copy the server was too busy to make', async () => {
		const {wrapper, sent} = await open({...filed(), busyPreviews: 1})
		expect(wrapper.find('[data-attachment="1"] [data-thumb]').exists()).toBe(false)
		await vi.waitFor(() => expect(wrapper.find('[data-attachment="1"] [data-thumb]').attributes('src')).toBe('blob:made-1'), {timeout: 3000})
		expect(sent.asked.filter(path => path.includes('/preview'))).toHaveLength(2)
	})

	it('doesn\'t ask again for a small copy the server says it can\'t make', async () => {
		// Said to be a picture, and not one the server can read.
		const {wrapper, sent} = await open({...filed(), unreadable: [1]})
		expect(wrapper.find('[data-attachment="1"]').text()).toContain('No preview')
		expect(sent.asked.filter(path => path.includes('/attachments/1/preview'))).toHaveLength(1)
	})

	it('opens a picture large', async () => {
		const {wrapper, sent} = await open(filed())
		expect(wrapper.find('[data-attachment-large]').exists()).toBe(false)
		await wrapper.find('[data-attachment="1"] [data-attachment-open]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-attachment-large] [data-thumb]').attributes('alt')).toBe('fern.png')
		expect(sent.asked).toContain('/tasks/5/attachments/1/preview?size=xl')
	})

	it('shows them to someone who can only read the task, with nothing to add or remove them with', async () => {
		const world = filed()
		world.tasks[0]!.project_id = 3
		const {wrapper} = await open(world)
		expect(listed(wrapper)).toEqual(['fern.png340 KB · added by Sam Doe Download', 'notes.txt5 B · added by robin Download'])
		expect(wrapper.find('[data-attachment-add]').exists()).toBe(false)
		expect(wrapper.find('[data-attachment-remove]').exists()).toBe(false)
		// Files dropped on it are left to the browser.
		const over = new Event('dragover', {bubbles: true, cancelable: true})
		Object.assign(over, {dataTransfer: {types: ['Files'], files: []}})
		wrapper.find('h2').element.dispatchEvent(over)
		expect(over.defaultPrevented).toBe(false)
	})

	it('isn\'t there on a server that has attachments turned off, and files given to the task are left to the browser', async () => {
		const {wrapper, sent} = await open({...filed(), noAttachments: true})
		expect(wrapper.find('[data-attachments]').exists()).toBe(false)
		expect(sent.asked.filter(path => path.includes('attachments'))).toEqual([])
		const over = new Event('dragover', {bubbles: true, cancelable: true})
		Object.assign(over, {dataTransfer: {types: ['Files'], files: [file('dropped.txt', 3)]}})
		wrapper.find('[aria-label="Title"]').element.dispatchEvent(over)
		expect(over.defaultPrevented).toBe(false)
		const paste = new Event('paste', {bubbles: true, cancelable: true})
		Object.assign(paste, {clipboardData: {files: [file('pasted.txt', 3)], getData: () => ''}})
		wrapper.find('[aria-label="Title"]').element.dispatchEvent(paste)
		expect(paste.defaultPrevented).toBe(false)
		expect(sent).toEqual([])
	})

	it('goes on sending when the task is closed, and shows what is on its way when it is opened again', async () => {
		const upload = held()
		const world = {...filed(), holdsUpload: upload.holdsUpload}
		const first = await open(world)
		await choose(first.wrapper, file('one.txt', 2048), file('two.txt', 4096))
		first.wrapper.unmount()
		// The app has one place where what the server has is held.
		const again = await open(world, 5, first.queryClient)
		// Each still with its Cancel.
		expect(sending(again.wrapper)).toEqual(['one.txt: 1 KB of 2 KB', 'two.txt: Waiting'])
		await again.wrapper.findAll('[data-upload-cancel]')[1]!.trigger('click')
		upload.letGo()
		await flushPromises()
		expect(world.attachments![5]!.map(each => each.file.name)).toEqual(['fern.png', 'notes.txt', 'one.txt'])
		expect(sending(again.wrapper)).toEqual([])
		expect(listed(again.wrapper)).toHaveLength(3)
	})

	it('hands a download to the browser as plain bytes, whatever kind the file says it is', async () => {
		const world = filed()
		world.attachments![5]!.push({id: 3, task_id: 5, file: {id: 3, name: 'page.html', mime: 'text/html', size: 20}})
		const {wrapper} = await open(world)
		const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
		await wrapper.find('[data-attachment="3"] [data-attachment-download]').trigger('click')
		await flushPromises()
		click.mockRestore()
		// Not as a page that the address would open in this app's own place.
		const handed = vi.mocked(URL.createObjectURL).mock.calls.map(([bytes]) => (bytes as Blob).type)
		expect(handed.at(-1)).toBe('application/octet-stream')
	})
})
