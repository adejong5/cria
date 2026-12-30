import {beforeEach, describe, expect, it, vi} from 'vitest'
import {setupClient} from '@/client/http'
import {beginLinking, finishLinking} from '@/app/linking'
import {SERVER_KEY} from '@/app/server'

const SERVER = 'https://cria.example.com'
const GOOGLE = 'https://accounts.example.com/consent?state=st4te&client_id=x'

/** A server that starts linkings and finishes them, and remembers what it was sent. */
function server(outcome: string | (() => Response) = 'linked') {
	const asked: {path: string, query: string, body: unknown}[] = []
	vi.stubGlobal('fetch', vi.fn(async (input: Request) => {
		const at = new URL(input.url)
		const path = at.pathname.replace('/api/v2', '')
		const text = await input.clone().text()
		asked.push({path, query: at.search, body: text === '' ? null : JSON.parse(text)})
		const json = (body: unknown) => new Response(JSON.stringify(body), {status: 200, headers: {'Content-Type': 'application/json'}})
		if (path === '/google/auth-url') {
			return json({url: GOOGLE, key: 'k3y'})
		}
		return typeof outcome === 'string' ? json({outcome}) : outcome()
	}))
	return asked
}

beforeEach(() => {
	localStorage.clear()
	localStorage.setItem(SERVER_KEY, SERVER)
	setupClient()
})

describe('linking a Google account in the app', () => {
	it('asks for a linking of the app\'s kind, and finishes it with the key', async () => {
		const asked = server()
		expect(await beginLinking(SERVER)).toBe(GOOGLE)
		expect(asked).toEqual([{path: '/google/auth-url', query: '?app=true', body: null}])

		expect(await finishLinking({state: 'st4te', code: 'c0de'})).toBe('linked')
		expect(asked[1]).toEqual({path: '/google/link', query: '', body: {state: 'st4te', key: 'k3y', code: 'c0de'}})
	})

	it('passes on that the person said no', async () => {
		const asked = server('denied')
		await beginLinking(SERVER)
		expect(await finishLinking({state: 'st4te', error: 'access_denied'})).toBe('denied')
		expect(asked[1]?.body).toEqual({state: 'st4te', key: 'k3y', error: 'access_denied'})
	})

	it('sends nowhere an answer that is of no linking begun here', async () => {
		const asked = server()
		expect(await finishLinking({state: 'st4te', code: 'c0de'})).toBe('expired')

		await beginLinking(SERVER)
		expect(await finishLinking({state: 'another', code: 'c0de'})).toBe('expired')
		// One answer for one linking: the right one, come late, is of none either.
		expect(await finishLinking({state: 'st4te', code: 'c0de'})).toBe('expired')

		await beginLinking(SERVER)
		expect(await finishLinking({code: 'c0de'})).toBe('expired')
		expect(asked.filter(each => each.path === '/google/link')).toEqual([])
	})

	it('finishes nothing at another server than it began at', async () => {
		const asked = server()
		await beginLinking(SERVER)
		localStorage.setItem(SERVER_KEY, 'https://other.example.com')
		expect(await finishLinking({state: 'st4te', code: 'c0de'})).toBe('expired')
		expect(asked.filter(each => each.path === '/google/link')).toEqual([])
	})

	it('fails when the server can\'t be asked, and the linking is over', async () => {
		server(() => new Response(JSON.stringify({status: 502, detail: 'Bad gateway'}), {status: 502, headers: {'Content-Type': 'application/problem+json'}}))
		await beginLinking(SERVER)
		await expect(finishLinking({state: 'st4te', code: 'c0de'})).rejects.toThrow()
		expect(localStorage.getItem('cria.linking')).toBeNull()
	})
})
