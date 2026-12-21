import {afterEach, describe, expect, it, vi} from 'vitest'
import {fromNow, makeToken} from '@/auth/testToken'
import {REFRESH_LOCK} from '@/auth/token'
import {json, problem} from '@/client/testAnswers'
import {workerApi} from '@/worker/api'
import {type Api, ofApp, onClick, onPush, type Outcome, type Page, type Scope, SNOOZE_MINUTES} from '@/worker/handlers'
import {isNews, type Note, noteOf, pathOf, readMessage, type WorkerNews} from '@/worker/message'

afterEach(() => vi.unstubAllGlobals())

const reminder = {type: 'task.reminder', title: 'Reminder: Water the plants', task_id: 12, notification_id: 7, user_id: 1, actions: ['done', 'snooze'], url: 'https://elsewhere.example.com/tasks/12'}

describe('a push', () => {
	it('is read as the server wrote it, and the address it names is left out', () => {
		expect(readMessage(JSON.stringify(reminder))).toEqual({type: 'task.reminder', title: 'Reminder: Water the plants', body: undefined, task_id: 12, notification_id: 7, user_id: 1, actions: ['done', 'snooze']})
	})

	it.each([['not json', 'at all'], ['an empty one', ''], ['a list', '[1]'], ['a number', '5']])('that is %s still says something', (_, text) => {
		expect(readMessage(text)).toMatchObject({title: 'Cria', body: 'You have a new notification.', task_id: undefined})
	})

	it('with ids that are none has none', () => {
		expect(readMessage('{"title":"x","task_id":"12","notification_id":-1,"actions":"done"}')).toMatchObject({task_id: undefined, notification_id: undefined, actions: undefined})
	})

	it('about a task that is due shows with Done and Snooze', () => {
		const note = noteOf(readMessage(JSON.stringify(reminder)))
		expect(note.title).toBe('Reminder: Water the plants')
		expect(note.options.actions).toEqual([{action: 'done', title: 'Done'}, {action: 'snooze', title: 'Snooze'}])
		expect(note.options.tag).toBe('cria:7')
		expect(note.options.data.task_id).toBe(12)
	})

	it('has no buttons without a task, and none it doesn\'t know', () => {
		expect(noteOf(readMessage('{"title":"x","actions":["done"]}')).options.actions).toEqual([])
		expect(noteOf(readMessage('{"title":"x","task_id":3,"actions":["archive","done"]}')).options.actions).toEqual([{action: 'done', title: 'Done'}])
	})

	it('leads to its task, a test to the settings, anything else to the list', () => {
		expect(pathOf(readMessage(JSON.stringify(reminder)))).toBe('/tasks/12')
		expect(pathOf(readMessage('{"type":"cria.test","title":"Cria"}'))).toBe('/settings/notifications')
		expect(pathOf(readMessage('{"type":"team.member.added","title":"x"}'))).toBe('/notifications')
	})
})

describe('what a page takes from the worker', () => {
	it('is news of its three kinds', () => {
		expect(isNews({type: 'cria.push', message: {type: 'x', title: 'y'}})).toBe(true)
		expect(isNews({type: 'cria.changed'})).toBe(true)
		expect(isNews({type: 'cria.changed', task: 4})).toBe(true)
		expect(isNews({type: 'cria.open', path: '/tasks/4'})).toBe(true)
	})

	it.each([
		['nothing', null],
		['a word', 'cria.open'],
		['another type', {type: 'other'}],
		['an address somewhere else', {type: 'cria.open', path: 'https://elsewhere.example.com/'}],
		['an address without a scheme', {type: 'cria.open', path: '//elsewhere.example.com/'}],
		['a path that is none', {type: 'cria.open', path: 4}],
		['a task that is no number', {type: 'cria.changed', task: '4'}],
	])('is not %s', (_, data) => {
		expect(isNews(data)).toBe(false)
	})
})

function surroundings(pages: Partial<Page>[] = []) {
	const shown: Note[] = []
	const told: WorkerNews[] = []
	const opened: string[] = []
	const focused: number[] = []
	const scope: Scope = {
		show: async note => {
			shown.push(note)
		},
		pages: async () => pages.map((page, at) => ({
			url: 'https://cria.example.com/today',
			focus: async () => {
				focused.push(at)
			},
			postMessage: news => told.push(news),
			...page,
		})),
		open: async path => {
			opened.push(path)
		},
	}
	return {scope, shown, told, opened, focused}
}

function standInApi(outcomes: Partial<Record<keyof Api, Outcome>> = {}) {
	const asked: unknown[][] = []
	const api: Api = {
		done: async (task, as) => {
			asked.push(['done', task, as])
			return outcomes.done ?? 'ok'
		},
		snooze: async (task, minutes, as) => {
			asked.push(['snooze', task, minutes, as])
			return outcomes.snooze ?? 'ok'
		},
		read: async (notification, as) => {
			asked.push(['read', notification, as])
			return outcomes.read ?? 'ok'
		},
		forget: () => {
			asked.push(['forget'])
		},
	}
	return {api, asked}
}

describe('the worker', () => {
	it('shows a push and tells the open pages', async () => {
		const {scope, shown, told} = surroundings([{}, {}])
		await onPush(scope, JSON.stringify(reminder))
		expect(shown.map(note => note.title)).toEqual(['Reminder: Water the plants'])
		expect(told).toHaveLength(2)
		expect(told[0]).toMatchObject({type: 'cria.push', message: {task_id: 12}})
	})

	it('tells the pages also when the browser can\'t show it', async () => {
		const {scope, told} = surroundings([{}])
		scope.show = () => Promise.reject(new Error('no notifications here'))
		await expect(onPush(scope, JSON.stringify(reminder))).rejects.toThrow('no notifications here')
		expect(told).toHaveLength(1)
	})

	it('shows a push it can\'t read too', async () => {
		const {scope, shown} = surroundings()
		await onPush(scope, '')
		expect(shown).toHaveLength(1)
	})

	it('checks the task off on Done, without opening anything', async () => {
		const {scope, shown, told, opened, focused} = surroundings([{}])
		const {api, asked} = standInApi()
		await onClick(scope, api, 'done', reminder)
		expect(asked).toEqual([['done', 12, 1], ['read', 7, 1], ['forget']])
		expect(opened).toEqual([])
		expect(focused).toEqual([])
		expect(shown).toEqual([])
		expect(told).toEqual([{type: 'cria.changed', task: 12}])
	})

	it('reminds again in an hour on Snooze', async () => {
		const {scope, opened} = surroundings()
		const {api, asked} = standInApi()
		await onClick(scope, api, 'snooze', reminder)
		expect(asked).toEqual([['snooze', 12, SNOOZE_MINUTES, 1], ['read', 7, 1], ['forget']])
		expect(SNOOZE_MINUTES).toBe(60)
		expect(opened).toEqual([])
	})

	it.each([
		['signed-out', 'You are signed out of Cria in this browser, or someone else is signed in. Tap to open Cria.', undefined],
		['refused', 'The task is gone, or you may not change it. Tap to open Cria.', undefined],
		['failed', 'Cria couldn\'t be reached. Tap to open the task.', 12],
	] as const)('says so when Done ends %s', async (outcome, body, task) => {
		const {scope, shown, told} = surroundings([{}])
		const {api, asked} = standInApi({done: outcome})
		await onClick(scope, api, 'done', reminder)
		expect(asked).toEqual([['done', 12, 1], ['forget']])
		expect(told).toEqual([])
		expect(shown).toHaveLength(1)
		expect(shown[0]?.title).toBe('Not checked off: Reminder: Water the plants')
		expect(shown[0]?.options.body).toBe(body)
		expect(shown[0]?.options.actions).toEqual([])
		expect(shown[0]?.options.data.task_id).toBe(task)
	})

	it('opens the task in a new window when no page is open, and marks it read', async () => {
		const {scope, opened} = surroundings()
		const {api, asked} = standInApi()
		await onClick(scope, api, '', reminder)
		expect(opened).toEqual(['/tasks/12'])
		expect(asked).toEqual([['read', 7, 1], ['forget']])
	})

	it('shows the task in the page that is looked at', async () => {
		const {scope, opened, focused, told} = surroundings([{visibilityState: 'hidden'}, {visibilityState: 'visible'}])
		await onClick(scope, standInApi().api, '', reminder)
		expect(opened).toEqual([])
		expect(focused).toEqual([1])
		expect(told).toContainEqual({type: 'cria.open', path: '/tasks/12'})
		// And every page hears that the notification is read.
		expect(told.filter(news => news.type === 'cria.changed')).toHaveLength(2)
	})

	it('shows the path even when the browser refuses the focus', async () => {
		const {scope, told} = surroundings([{focus: () => Promise.reject(new Error('not allowed'))}])
		await onClick(scope, standInApi({read: 'failed'}).api, '', reminder)
		expect(told).toEqual([{type: 'cria.open', path: '/tasks/12'}])
	})

	it('knows its own pages from the classic app\'s', () => {
		expect(ofApp('https://cria.example.com/today')).toBe(true)
		expect(ofApp('https://cria.example.com/classics')).toBe(true)
		expect(ofApp('https://cria.example.com/classic')).toBe(false)
		expect(ofApp('https://cria.example.com/classic/tasks/4')).toBe(false)
		expect(ofApp('not an address')).toBe(false)
	})

	it('takes a button on a note without a task as a tap on the note', async () => {
		const {scope, opened} = surroundings()
		const {api, asked} = standInApi()
		await onClick(scope, api, 'done', {type: 'cria.test', title: 'Cria'})
		expect(opened).toEqual(['/settings/notifications'])
		expect(asked).toEqual([['forget']])
	})

	it('opens the list for a note it kept nothing of', async () => {
		const {scope, opened} = surroundings()
		await onClick(scope, standInApi().api, '', undefined)
		expect(opened).toEqual(['/notifications'])
	})
})

describe('the worker\'s way to the server', () => {
	/** A server that continues the sign-in `refreshes` times, and takes what it is asked. */
	function standInServer(more: {refresh?: () => Response, answer?: (request: Request) => Response} = {}) {
		const asked: {method: string, path: string, body: unknown, token: string | null, cookies: RequestCredentials}[] = []
		let tokens = 0
		vi.stubGlobal('fetch', vi.fn(async (request: Request) => {
			const path = new URL(request.url).pathname
			const text = await request.clone().text()
			asked.push({method: request.method, path, body: text ? JSON.parse(text) : undefined, token: request.headers.get('Authorization'), cookies: request.credentials})
			if (path === '/api/v2/user/token/refresh') {
				tokens++
				return more.refresh?.() ?? json({token: makeToken({exp: fromNow(600), id: tokens})})
			}
			return more.answer?.(request) ?? json({})
		}))
		return asked
	}
	const locks = () => {
		const taken: string[] = []
		return {taken, request: <T>(name: string, run: () => Promise<T>) => {
			taken.push(name)
			return run()
		}}
	}

	it('continues the sign-in under the lock the pages take, then checks the task off', async () => {
		const asked = standInServer()
		const lock = locks()
		const api = workerApi('https://cria.example.com/api/v2', lock)
		expect(await api.done(12, undefined)).toBe('ok')
		expect(lock.taken).toEqual([REFRESH_LOCK])
		expect(asked.map(each => `${each.method} ${each.path}`)).toEqual(['POST /api/v2/user/token/refresh', 'PATCH /api/v2/tasks/12'])
		expect(asked[0]?.cookies).toBe('include')
		expect(asked[1]?.body).toEqual([{op: 'replace', path: '/done', value: true}])
		expect(asked[1]?.token).toBe(`Bearer ${makeToken({exp: fromNow(600), id: 1})}`)
	})

	it('keeps the token for what comes next', async () => {
		const asked = standInServer()
		const api = workerApi('https://cria.example.com/api/v2', undefined)
		expect(await api.snooze(12, 60, undefined)).toBe('ok')
		expect(await api.read(7, undefined)).toBe('ok')
		expect(asked.map(each => `${each.method} ${each.path}`)).toEqual([
			'POST /api/v2/user/token/refresh',
			'POST /api/v2/tasks/12/snooze',
			'PUT /api/v2/notifications/7',
		])
		expect(asked[1]?.body).toEqual({minutes: 60})
		expect(asked[2]?.body).toEqual({read: true})
	})

	it('continues the sign-in once for two buttons pressed at the same moment', async () => {
		const asked = standInServer()
		const api = workerApi('https://cria.example.com/api/v2', undefined)
		expect(await Promise.all([api.done(12, undefined), api.snooze(13, 60, undefined)])).toEqual(['ok', 'ok'])
		expect(asked.filter(each => each.path.endsWith('/refresh'))).toHaveLength(1)
	})

	it('continues the sign-in anew once its token is let go: whoever is signed in by then', async () => {
		const asked = standInServer()
		const api = workerApi('https://cria.example.com/api/v2', undefined)
		await api.done(12, undefined)
		api.forget()
		await api.done(13, undefined)
		expect(asked.filter(each => each.path.endsWith('/refresh'))).toHaveLength(2)
		expect(asked[3]?.token).toBe(`Bearer ${makeToken({exp: fromNow(600), id: 2})}`)
	})

	it('asks nothing for a notification that was for someone else than is signed in now', async () => {
		const asked = standInServer()
		const api = workerApi('https://cria.example.com/api/v2', undefined)
		// The stand-in's first token is of the person with id 1.
		expect(await api.done(12, 2)).toBe('signed-out')
		expect(asked.map(each => each.path)).toEqual(['/api/v2/user/token/refresh'])
		expect(await api.done(12, 1)).toBe('ok')
	})

	it('says signed out when the sign-in can\'t be continued', async () => {
		const asked = standInServer({refresh: () => problem(401, 'No refresh token provided.')})
		expect(await workerApi('https://cria.example.com/api/v2', undefined).done(12, undefined)).toBe('signed-out')
		expect(asked).toHaveLength(1)
	})

	it('says signed out when the token is refused, and asks for a new one the next time', async () => {
		const asked = standInServer({answer: () => problem(401, 'invalid or expired jwt')})
		const api = workerApi('https://cria.example.com/api/v2', undefined)
		expect(await api.done(12, undefined)).toBe('signed-out')
		expect(await api.done(12, undefined)).toBe('signed-out')
		expect(asked.filter(each => each.path.endsWith('/refresh'))).toHaveLength(2)
	})

	it.each([[403, 'refused'], [404, 'refused'], [429, 'failed'], [500, 'failed']] as const)('takes %i as %s', async (status, outcome) => {
		standInServer({answer: () => problem(status, 'No.')})
		expect(await workerApi('https://cria.example.com/api/v2', undefined).done(12, undefined)).toBe(outcome)
	})

	it('takes a task that was done already as done', async () => {
		standInServer({answer: () => new Response(null, {status: 304})})
		expect(await workerApi('https://cria.example.com/api/v2', undefined).done(12, undefined)).toBe('ok')
	})

	it('says failed when the server can\'t be reached, also for the sign-in', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => {
			throw new TypeError('Failed to fetch')
		}))
		expect(await workerApi('https://cria.example.com/api/v2', undefined).done(12, undefined)).toBe('failed')
	})
})
