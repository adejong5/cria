import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import AskPanel from '@/components/ask/AskPanel.vue'
import {setNow} from '@/tasks/now'
import {microphone} from '@/tasks/testMicrophone'
import {server, taskList, type World} from '@/tasks/testServer'

enableAutoUnmount(afterEach)

const Nothing = {render: () => null}
const routes = [
	{path: '/today', name: 'today', component: Nothing},
	{path: '/tasks/:id', name: 'task', component: Nothing},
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

async function open(world: World) {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes})
	await router.push('/today')
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const wrapper = mount(AskPanel, {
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
	it('says nothing is missing before the server has said so', async () => {
		let letGo: () => void = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const {wrapper} = await open({...home({ready: true}), holds: path => path === '/ai' ? waits : undefined})
		expect(wrapper.find('[data-ask="off"]').exists()).toBe(false)
		expect(wrapper.find('form').exists()).toBe(false)
		letGo()
		await flushPromises()
		expect(wrapper.find('form').exists()).toBe(true)
	})

	it('says so where there is no model, and takes no question', async () => {
		const {wrapper} = await open(home())
		expect(wrapper.find('[data-ask="off"]').text()).toContain('this server has none that answers right now')
		expect(wrapper.find('form').exists()).toBe(false)
	})

	it('shows the answer as text, and its tasks as rows that open', async () => {
		const {wrapper, sent} = await open(home({ready: true, answers: () => overdue}))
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

	it('keeps a time the answer suggests as a task in the inbox, named by the person', async () => {
		const suggested = {
			answer: 'Saturday at nine, or Sunday at two.',
			times: [
				{start: '2026-12-19T15:00:00Z', end: '2026-12-19T16:30:00Z'},
				{start: '2026-12-20T20:00:00Z', end: '2026-12-20T21:30:00Z'},
				{start: 'no time', end: '2026-12-20T21:30:00Z'},
			],
			times_for: 'Change the tyres',
		}
		const {wrapper, sent} = await open(home({ready: true, answers: () => suggested}))
		await ask(wrapper, 'when can I change the tyres?')
		const rows = () => wrapper.findAll('[data-ask-time]')
		expect(rows().map(row => row.find('span').text())).toEqual(['Tomorrow, 9:00 AM to 10:30 AM', 'Sunday, 2:00 PM to 3:30 PM'])
		expect(wrapper.findAll('[data-ask-keep]')).toHaveLength(2)

		// The model's words for it are a start: the person says what the task is called.
		await rows()[1]!.find('[data-ask-keep]').trigger('click')
		const title = rows()[1]!.find('form input')
		expect((title.element as HTMLInputElement).value).toBe('Change the tyres')
		await title.setValue('  Swap the tyres ')
		await rows()[1]!.find('form').trigger('submit')
		await flushPromises()
		expect(sent.slice(1)).toEqual([
			{method: 'POST', path: '/projects/1/tasks', body: {title: 'Swap the tyres', due_date: '2026-12-20T20:00:00.000Z', end_date: '2026-12-20T21:30:00.000Z'}},
			{method: 'PUT', path: '/tasks/1/schedule', body: {has_time: true, timezone: 'America/Chicago', rrule: '', repeat_from: 'due'}},
		])
		expect(rows()[1]!.text()).toContain('Added to your inbox.')
		expect(rows()[1]!.find('a').attributes('href')).toBe('/tasks/1')
		expect(rows()[1]!.find('form').exists()).toBe(false)
		// The other time can be kept too, and this one not twice.
		expect(wrapper.findAll('[data-ask-keep]')).toHaveLength(1)

		// Naming one can be given up, and nothing is made.
		await rows()[0]!.find('[data-ask-keep]').trigger('click')
		await rows()[0]!.findAll('form button')[1]!.trigger('click')
		expect(rows()[0]!.find('form').exists()).toBe(false)
		expect(sent).toHaveLength(3)

		// The next answer has its own times.
		suggested.times = []
		await ask(wrapper, 'and next week?')
		expect(rows()).toHaveLength(0)
	})

	it('says beside a new answer that a task was added for the answer before, and not of one of its times', async () => {
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		const suggested = {answer: 'Saturday at nine.', times: [{start: '2026-12-19T15:00:00Z', end: '2026-12-19T16:30:00Z'}], times_for: 'Change the tyres'}
		const {wrapper, sent} = await open({
			...home({ready: true, answers: () => suggested}),
			holdsChange: path => path === '/projects/1/tasks' ? waits : undefined,
		})
		await ask(wrapper, 'when can I change the tyres?')
		await wrapper.find('[data-ask-keep]').trigger('click')
		await wrapper.find('[data-ask-time] form').trigger('submit')
		await flushPromises()

		// The task is still being made when another question is answered.
		suggested.answer = 'Sunday at two.'
		suggested.times = [{start: '2026-12-20T20:00:00Z', end: '2026-12-20T21:30:00Z'}]
		await ask(wrapper, 'and on Sunday?')
		expect(wrapper.find('[data-ask="answer"]').text()).toBe('Sunday at two.')
		letGo()
		await flushPromises()
		expect(sent.some(each => each.path === '/projects/1/tasks')).toBe(true)
		expect(wrapper.find('[data-ask-time]').text()).not.toContain('Added to your inbox.')
		expect(wrapper.findAll('[data-ask-keep]')).toHaveLength(1)
		// That it was made is said all the same, beside the new answer.
		expect(wrapper.find('[data-ask-late]').text()).toContain('Added “Change the tyres” to your inbox, from the answer before.')
		expect(wrapper.find('[data-ask-late] a').attributes('href')).toBe('/tasks/1')

		// Until the next question.
		await ask(wrapper, 'and on Monday?')
		expect(wrapper.find('[data-ask-late]').exists()).toBe(false)
	})

	it('says so too when the task was made while the next question was still being answered, or couldn\'t be', async () => {
		let made = () => {}
		let answer = () => {}
		let holdsTask: Promise<void> | undefined = new Promise<void>(resolve => {
			made = resolve
		})
		let holdsAnswer: Promise<void> | undefined = undefined
		const suggested = {answer: 'Saturday at nine.', times: [{start: '2026-12-19T15:00:00Z', end: '2026-12-19T16:30:00Z'}], times_for: 'Change the tyres'}
		const world: World = {
			...home({ready: true, answers: () => suggested}),
			holdsChange: path => path === '/projects/1/tasks' ? holdsTask : path === '/ai/ask' ? holdsAnswer : undefined,
		}
		const {wrapper} = await open(world)
		const keep = async () => {
			await wrapper.find('[data-ask-keep]').trigger('click')
			await wrapper.find('[data-ask-time] form').trigger('submit')
			await flushPromises()
		}
		await ask(wrapper, 'when can I change the tyres?')
		await keep()

		// The task is made after the next question was asked, and before it is answered.
		holdsAnswer = new Promise<void>(resolve => {
			answer = resolve
		})
		await ask(wrapper, 'and on Sunday?')
		expect(wrapper.find('[role="status"]').text()).toBe('Looking it up…')
		made()
		await flushPromises()
		answer()
		await flushPromises()
		expect(wrapper.find('[data-ask-time]').text()).not.toContain('Added to your inbox.')
		expect(wrapper.find('[data-ask-late]').text()).toContain('Added “Change the tyres” to your inbox, from the answer before.')

		// And one that couldn't be made is said as well.
		holdsAnswer = undefined
		holdsTask = new Promise<void>((_, reject) => {
			made = () => reject(new Error('no'))
		})
		await keep()
		holdsAnswer = new Promise<void>(resolve => {
			answer = resolve
		})
		await ask(wrapper, 'and on Monday?')
		made()
		await flushPromises()
		answer()
		await flushPromises()
		expect(wrapper.find('[data-ask-late]').exists()).toBe(false)
		expect(wrapper.find('[data-ask-late-problem]').text()).toBe('“Change the tyres”, from the answer before, couldn\'t be added.')

		// And when the next question isn't answered at all, what became of the task is said still.
		holdsAnswer = undefined
		holdsTask = new Promise<void>(resolve => {
			made = resolve
		})
		await keep()
		holdsAnswer = new Promise<void>((_, reject) => {
			answer = () => reject(new Error('no'))
		})
		await ask(wrapper, 'and on Tuesday?')
		made()
		await flushPromises()
		answer()
		await flushPromises()
		expect(wrapper.find('[data-ask="reply"]').exists()).toBe(false)
		expect(wrapper.find('[role="alert"]').exists()).toBe(true)
		expect(wrapper.find('[data-ask-late]').text()).toContain('Added “Change the tyres” to your inbox, from the answer before.')
	})

	it('shows what the model wrote as text, never as markup', async () => {
		const {wrapper} = await open(home({ready: true, answers: () => ({answer: '<img src=x onerror=alert(1)> <b>Nothing</b> is overdue.'})}))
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
		const {wrapper, sent} = await open({...home({ready: true, answers: () => ({answer: says.shift() ?? ''})}), holdsChange: () => waits})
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
		const cannot = await open(home({ready: true, hears: 'x'}))
		expect(cannot.wrapper.find('[data-ai="mic"]').exists()).toBe(false)
		cannot.wrapper.unmount()
		microphone()
		// A server that writes nothing down.
		resetSession()
		const noSpeech = await open(home({ready: true}))
		expect(noSpeech.wrapper.find('[data-ai="mic"]').exists()).toBe(false)
		noSpeech.wrapper.unmount()
		resetSession()
		const both = await open(home({ready: true, hears: 'x'}))
		expect(both.wrapper.find('[data-ai="mic"]').exists()).toBe(true)
	})

	it('asks what was said as soon as it is written down', async () => {
		microphone()
		const {wrapper, sent} = await open(home({ready: true, hears: 'What is overdue in house?', answers: () => overdue}))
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
		const blocked = await open(home({ready: true, hears: 'x'}))
		await blocked.wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
		expect(blocked.wrapper.find('[role="alert"]').text()).toContain('The microphone is blocked for this site.')
		blocked.wrapper.unmount()

		microphone()
		resetSession()
		const nothing = await open(home({ready: true, hears: ''}))
		await nothing.wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
		await nothing.wrapper.find('[data-ai="mic"]').trigger('click')
		await flushPromises()
		expect(nothing.wrapper.find('[role="alert"]').text()).toContain('Nothing was heard.')
		expect(nothing.sent.map(each => each.path)).toEqual(['/ai/transcribe'])
		nothing.wrapper.unmount()

		resetSession()
		const refused = await open({...home({ready: true, hears: 'x'}), refuses: path => path === '/ai/transcribe'})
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
		const {wrapper} = await open({...home({ready: true, answers: () => ({answer: 'Too late.'})}), holdsChange: () => waits})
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
		const {wrapper} = await open({...home({ready: true}), refuses: path => path === '/ai/ask'})
		await ask(wrapper, 'what is overdue?')
		expect(wrapper.find('[role="alert"]').text()).toBe('The server has a problem. Try again in a moment.')
		expect((wrapper.find('form input').element as HTMLInputElement).value).toBe('what is overdue?')
		expect(wrapper.find('[data-ask="reply"]').exists()).toBe(false)
	})

	it('says to ask another way when the model made nothing of the question', async () => {
		const {wrapper} = await open(home({ready: true, baffled: true}))
		await ask(wrapper, 'when can I do yoga today?')
		expect(wrapper.find('[role="alert"]').text()).toBe('I couldn\'t work that out. Try asking another way.')
		expect((wrapper.find('form input').element as HTMLInputElement).value).toBe('when can I do yoga today?')
	})
})
