import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import AskPage from '@/pages/AskPage.vue'
import MorePage from '@/pages/MorePage.vue'
import {setNow} from '@/tasks/now'
import {microphone} from '@/tasks/testMicrophone'
import {server, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const Nothing = {render: () => null}
const routes = [
	{path: '/ask', name: 'ask', component: AskPage},
	{path: '/more', name: 'more', component: MorePage},
	{path: '/tasks/:id', name: 'task', component: Nothing},
	...['notifications', 'labels', 'settings', 'about'].map(name => ({path: `/${name}`, name, component: Nothing})),
]

const home = (ai?: World['ai']): World => ({
	zone: 'America/Chicago',
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(3, 'House')],
	tasks: [],
	...(ai ? {ai} : {}),
})

// What the model says to "what is overdue in house?".
const overdue = {
	answer: 'Two tasks are overdue in House.\nThe gutters are the older one.',
	tasks: [
		{id: 12, title: 'Clean the gutters', list_id: 3, list: 'House', done: false, due_date: '2026-12-17', due_time: '', done_on: ''},
		{id: 7, title: 'Call the plumber', list_id: 3, list: 'House', done: false, due_date: '2026-12-18', due_time: '09:30', done_on: ''},
		{id: 5, title: 'Buy a ladder', list_id: 3, list: 'House', done: true, due_date: '', due_time: '', done_on: '2026-12-10'},
		{id: 9, title: 'Sweep', list_id: 1, list: '', done: false, due_date: '', due_time: '', done_on: ''},
	],
}

async function open(path: string, world: World) {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes})
	await router.push(path)
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const wrapper = mount(router.currentRoute.value.matched[0]!.components!.default as typeof AskPage, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient}]] as [typeof router, [typeof VueQueryPlugin, {queryClient: QueryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent, router}
}

async function ask(wrapper: VueWrapper, question: string): Promise<void> {
	await wrapper.find('form input').setValue(question)
	await wrapper.find('form').trigger('submit')
	await flushPromises()
}

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
	// A Friday, a little after noon.
	vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 11, 18, 12, 10)})
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 86_400}))
	setNow(new Date('2026-12-18T18:10:00Z'))
})

afterEach(() => {
	vi.useRealTimers()
	vi.unstubAllGlobals()
})

describe('asking about one\'s tasks', () => {
	it('is linked to only where the server has a language model that answers', async () => {
		const links = (wrapper: VueWrapper) => wrapper.findAll('nav a').map(link => link.text())
		const without = await open('/more', home())
		expect(links(without.wrapper)).toEqual(['Notifications', 'Labels', 'Settings', 'About', 'Classic app'])
		without.wrapper.unmount()

		resetSession()
		const notReady = await open('/more', home({ready: false}))
		expect(links(notReady.wrapper)).not.toContain('Ask')
		notReady.wrapper.unmount()

		resetSession()
		const {wrapper} = await open('/more', home({ready: true}))
		expect(links(wrapper)).toEqual(['Ask', 'Notifications', 'Labels', 'Settings', 'About', 'Classic app'])
		expect(wrapper.find('nav a').attributes('href')).toBe('/ask')
	})

	it('says nothing is missing before the server has said so', async () => {
		let letGo: () => void = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {wrapper} = await open('/ask', {...home({ready: true}), holds: path => path === '/ai' ? waits : undefined})
		expect(wrapper.find('[data-ask="off"]').exists()).toBe(false)
		expect(wrapper.find('form').exists()).toBe(false)
		letGo()
		await flushPromises()
		expect(wrapper.find('form').exists()).toBe(true)
	})

	it('says so where there is no model, and takes no question', async () => {
		const {wrapper} = await open('/ask', home())
		expect(wrapper.find('[data-ask="off"]').text()).toContain('this server has none that answers right now')
		expect(wrapper.find('form').exists()).toBe(false)
	})

	it('shows the answer as text, and its tasks as rows that open', async () => {
		const {wrapper, sent} = await open('/ask', home({ready: true, answers: () => overdue}))
		expect(wrapper.find('form button').attributes('disabled')).toBeDefined()
		await ask(wrapper, '  what is overdue in house?  ')
		// Asked with where the person is.
		expect(sent).toEqual([{method: 'POST', path: '/ai/ask', body: {question: 'what is overdue in house?', timezone: 'America/Chicago'}}])
		const reply = wrapper.find('[data-ask="reply"]')
		expect(reply.find('p').text()).toBe('what is overdue in house?')
		expect(reply.find('[data-ask="answer"]').text()).toBe('Two tasks are overdue in House.\nThe gutters are the older one.')
		expect(reply.findAll('li').map(row => row.findAll('span').map(each => each.text()))).toEqual([
			['Clean the gutters', 'House · Yesterday'],
			['Call the plumber', 'House · Today 9:30 AM'],
			['Buy a ladder', 'House · Done'],
			['Sweep', ''],
		])
		expect(reply.findAll('li a').map(link => link.attributes('href'))).toEqual(['/tasks/12', '/tasks/7', '/tasks/5', '/tasks/9'])
		expect(reply.find('li:nth-child(3) span').classes()).toContain('line-through')
		expect(reply.text()).toContain('Written by AI from your tasks.')
		// The field is free for the next question.
		expect((wrapper.find('form input').element as HTMLInputElement).value).toBe('')
	})

	it('shows what the model wrote as text, never as markup', async () => {
		const {wrapper} = await open('/ask', home({ready: true, answers: () => ({answer: '<img src=x onerror=alert(1)> <b>Nothing</b> is overdue.'})}))
		await ask(wrapper, 'what is overdue?')
		const answer = wrapper.find('[data-ask="answer"]')
		expect(answer.text()).toBe('<img src=x onerror=alert(1)> <b>Nothing</b> is overdue.')
		expect(answer.element.children).toHaveLength(0)
		expect(wrapper.find('[data-ask="reply"] ul').exists()).toBe(false)
	})

	it('says that it is looking, takes no second question meanwhile, and replaces the answer before', async () => {
		let letGo = () => {}
		let waits: Promise<void> | undefined = undefined
		const says = ['The first answer.', 'The second answer.']
		const {wrapper, sent} = await open('/ask', {...home({ready: true, answers: () => ({answer: says.shift() ?? ''})}), holdsChange: () => waits})
		await ask(wrapper, 'one?')
		expect(wrapper.find('[data-ask="answer"]').text()).toBe('The first answer.')

		waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		await ask(wrapper, 'two?')
		expect(wrapper.find('[role="status"]').text()).toBe('Looking it up…')
		expect(wrapper.find('[data-ask="reply"]').exists()).toBe(false)
		expect(wrapper.find('form input').attributes('readonly')).toBeDefined()
		await wrapper.find('form').trigger('submit')
		letGo()
		await flushPromises()
		expect(sent).toHaveLength(2)
		expect(wrapper.find('[data-ask="reply"] p').text()).toBe('two?')
		expect(wrapper.find('[data-ask="answer"]').text()).toBe('The second answer.')
	})

	it('has a microphone only where the server writes down what is said and the browser can record', async () => {
		// A browser that can't record.
		const cannot = await open('/ask', home({ready: true, hears: 'x'}))
		expect(cannot.wrapper.find('[data-ai="mic"]').exists()).toBe(false)
		cannot.wrapper.unmount()
		microphone()
		// A server that writes nothing down.
		resetSession()
		const noSpeech = await open('/ask', home({ready: true}))
		expect(noSpeech.wrapper.find('[data-ai="mic"]').exists()).toBe(false)
		noSpeech.wrapper.unmount()
		resetSession()
		const both = await open('/ask', home({ready: true, hears: 'x'}))
		expect(both.wrapper.find('[data-ai="mic"]').exists()).toBe(true)
	})

	it('asks what was said as soon as it is written down', async () => {
		microphone()
		const {wrapper, sent} = await open('/ask', home({ready: true, hears: 'What is overdue in house?', answers: () => overdue}))
		const mic = () => wrapper.find('[data-ai="mic"]')
		await mic().trigger('click')
		await flushPromises()
		expect(mic().attributes('aria-pressed')).toBe('true')
		expect(wrapper.find('[data-ai="listening"]').text()).toContain('Listening.')
		// Nothing is asked while it listens.
		expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined()

		// What is typed meanwhile is kept: what was said goes after it.
		await wrapper.find('form input').setValue('In short: ')
		await mic().trigger('click')
		await flushPromises()
		expect(sent.map(each => each.path)).toEqual(['/ai/transcribe', '/ai/ask'])
		expect(sent[1]!.body).toEqual({question: 'In short: What is overdue in house?', timezone: 'America/Chicago'})
		expect(wrapper.find('[data-ask="answer"]').text()).toContain('Two tasks are overdue in House.')
		expect(wrapper.find('[data-ai="listening"]').exists()).toBe(false)
	})

	it('says so when the microphone is blocked, nothing was heard, or it couldn\'t be written down', async () => {
		microphone(true)
		const blocked = await open('/ask', home({ready: true, hears: 'x'}))
		await blocked.wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
		expect(blocked.wrapper.find('[role="alert"]').text()).toContain('The microphone is blocked for this site.')
		blocked.wrapper.unmount()

		microphone()
		resetSession()
		const nothing = await open('/ask', home({ready: true, hears: ''}))
		await nothing.wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
		await nothing.wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
		expect(nothing.wrapper.find('[role="alert"]').text()).toContain('Nothing was heard.')
		expect(nothing.sent.map(each => each.path)).toEqual(['/ai/transcribe'])
		nothing.wrapper.unmount()

		resetSession()
		const refused = await open('/ask', {...home({ready: true, hears: 'x'}), refuses: path => path === '/ai/transcribe'})
		await refused.wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
		await refused.wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
		expect(refused.wrapper.find('[role="alert"]').text()).toContain('You can type it instead.')
		expect(refused.sent.map(each => each.path)).toEqual(['/ai/transcribe'])
	})

	it('gives a question up when the page is left before it is answered', async () => {
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {wrapper} = await open('/ask', {...home({ready: true, answers: () => ({answer: 'Too late.'})}), holdsChange: () => waits})
		// What the page asks the server with, as the browser would see it.
		const asked = vi.spyOn(globalThis, 'fetch')
		await ask(wrapper, 'one?')
		const signals = asked.mock.calls.map(([input]) => input as Request).filter(input => new URL(input.url).pathname.endsWith('/ai/ask')).map(input => input.signal)
		expect(signals).toHaveLength(1)
		expect(signals[0]?.aborted).toBe(false)
		wrapper.unmount()
		expect(signals[0]?.aborted).toBe(true)
		letGo()
		await flushPromises()
	})

	it('says so when the model gives no answer, and keeps the question to ask again', async () => {
		const {wrapper} = await open('/ask', {...home({ready: true}), refuses: path => path === '/ai/ask'})
		await ask(wrapper, 'what is overdue?')
		expect(wrapper.find('[role="alert"]').text()).toBe('The server has a problem. Try again in a moment.')
		expect((wrapper.find('form input').element as HTMLInputElement).value).toBe('what is overdue?')
		expect(wrapper.find('[data-ask="reply"]').exists()).toBe(false)
	})
})
