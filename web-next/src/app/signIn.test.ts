import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {setupClient} from '@/client/http'
import {ApiProblem} from '@/client/problem'
import {resetSession, startSession, tokenForRequest, signOut, useSession} from '@/auth/session'
import {TOKEN_KEY} from '@/auth/token'
import {fromNow, makeToken} from '@/auth/testToken'
import {SERVER_KEY} from '@/app/server'
import {APP_LINK, beginSignIn, CLIENT_ID, comesBackTo, finishSignIn, forgetSignIn, setupAppSignIn} from '@/app/signIn'

const SERVER = 'https://cria.example.com'
const someone = {id: 1, username: 'robin', name: 'Robin'}

type Answer = {status?: number, body?: unknown}

/** A server that answers by path, and remembers the forms it was sent. */
function server(answers: Record<string, Answer | (() => Answer)>) {
	const asked: {path: string, form: Record<string, string>}[] = []
	vi.stubGlobal('fetch', vi.fn(async (input: Request) => {
		const path = new URL(input.url).pathname.replace('/api/v2', '')
		asked.push({path, form: Object.fromEntries(new URLSearchParams(await input.clone().text()))})
		const found = answers[path]
		const answer = typeof found === 'function' ? found() : found
		if (!answer) {
			return new Response(JSON.stringify({status: 404, detail: 'Not found'}), {status: 404, headers: {'Content-Type': 'application/problem+json'}})
		}
		const refused = (answer.status ?? 200) >= 400
		return new Response(JSON.stringify(answer.body ?? {}), {status: answer.status ?? 200, headers: {'Content-Type': refused ? 'application/problem+json' : 'application/json'}})
	}))
	return asked
}

/** What the device keeps to continue a sign-in. */
function keptRefresh(): unknown {
	return JSON.parse(localStorage.getItem('cria.refresh') ?? 'null')
}

function keepRefresh(token: string, at = SERVER): void {
	localStorage.setItem('cria.refresh', JSON.stringify({server: at, token}))
}

/** A sign-in begun, and the state and challenge the server's page was opened with. */
async function begun(next = '/') {
	const address = new URL(await beginSignIn(next, SERVER, APP_LINK))
	return {address, state: address.searchParams.get('state')!, challenge: address.searchParams.get('code_challenge')!}
}

beforeEach(() => {
	localStorage.clear()
	localStorage.setItem(SERVER_KEY, SERVER)
	resetSession()
	setupClient()
	setupAppSignIn()
})

afterEach(() => vi.unstubAllGlobals())

describe('where the browser comes back to', () => {
	it('is the app\'s own link in the app', () => {
		expect(comesBackTo(new URL('https://localhost/login'))).toBe(APP_LINK)
		expect(comesBackTo(new URL('capacitor://localhost/login'))).toBe(APP_LINK)
		expect(comesBackTo(new URL('http://example.com/login'))).toBe(APP_LINK)
	})

	it('is a page of this build where it runs in a browser on its own computer', () => {
		expect(comesBackTo(new URL('http://127.0.0.1:3479/login?x=1'))).toBe('http://127.0.0.1:3479/signed-in')
		expect(comesBackTo(new URL('http://localhost:5173/'))).toBe('http://localhost:5173/signed-in')
	})
})

describe('beginning a sign-in', () => {
	it('opens the server\'s page with a challenge, and keeps the secret to itself', async () => {
		const {address, state, challenge} = await begun()
		expect(address.origin + address.pathname).toBe(`${SERVER}/oauth/authorize`)
		expect(Object.fromEntries(address.searchParams)).toEqual({
			response_type: 'code',
			client_id: CLIENT_ID,
			redirect_uri: APP_LINK,
			state,
			code_challenge: challenge,
			code_challenge_method: 'S256',
		})
		const kept = JSON.parse(localStorage.getItem('cria.signing-in')!) as {verifier: string}
		expect(address.href).not.toContain(kept.verifier)
		// The challenge is the hash of the secret, as the server will check it.
		const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(kept.verifier)))
		expect(challenge).toBe(btoa(String.fromCharCode(...hash)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''))
	})

	it('is different every time', async () => {
		const [one, two] = [await begun(), await begun()]
		expect(one.state).not.toBe(two.state)
		expect(one.challenge).not.toBe(two.challenge)
	})
})

describe('finishing a sign-in', () => {
	it('swaps the code and the secret for a sign-in, and keeps what continues it', async () => {
		const {state} = await begun()
		const kept = JSON.parse(localStorage.getItem('cria.signing-in')!) as {verifier: string}
		const token = makeToken({exp: fromNow(600)})
		const asked = server({'/oauth/token': {body: {access_token: token, refresh_token: 'first', token_type: 'bearer', expires_in: 600}}, '/user': {body: someone}})

		expect(await finishSignIn({code: 'c0de', state})).toEqual({next: '/'})
		expect(asked[0]).toEqual({path: '/oauth/token', form: {grant_type: 'authorization_code', code: 'c0de', client_id: CLIENT_ID, redirect_uri: APP_LINK, code_verifier: kept.verifier}})
		expect(useSession().signedIn.value).toBe(true)
		expect(useSession().name.value).toBe('Robin')
		expect(keptRefresh()).toEqual({server: SERVER, token: 'first'})
		expect(localStorage.getItem('cria.signing-in')).toBeNull()
	})

	it('says which page the person was on their way to', async () => {
		const {state} = await begun('/lists/7?done=1')
		server({'/oauth/token': {body: {access_token: makeToken({exp: fromNow(600)}), refresh_token: 'first', token_type: 'bearer', expires_in: 600}}, '/user': {body: someone}})
		expect(await finishSignIn({code: 'c0de', state})).toEqual({next: '/lists/7?done=1'})
	})

	it('takes nothing that doesn\'t belong to the sign-in begun here', async () => {
		const asked = server({})
		// None was begun.
		expect(await finishSignIn({code: 'c0de', state: 'made-up'})).toBe('not-ours')
		// Another state than the one sent.
		await begun()
		expect(await finishSignIn({code: 'c0de', state: 'made-up'})).toBe('not-ours')
		// The answer to one sign-in is not taken twice.
		const {state} = await begun()
		expect(await finishSignIn({state})).toBe('not-ours')
		expect(await finishSignIn({code: 'c0de', state})).toBe('not-ours')
		// Begun for another server than the app now has.
		const other = await begun()
		localStorage.setItem(SERVER_KEY, 'https://other.example.com')
		expect(await finishSignIn({code: 'c0de', state: other.state})).toBe('not-ours')
		expect(asked).toEqual([])
		expect(useSession().signedIn.value).toBe(false)
	})

	it('says so when the person said no', async () => {
		const {state} = await begun()
		expect(await finishSignIn({error: 'access_denied', state})).toBe('refused')
	})

	it('fails when the server doesn\'t take the code', async () => {
		const {state} = await begun()
		server({'/oauth/token': {status: 400, body: {status: 400, detail: 'Invalid code'}}})
		await expect(finishSignIn({code: 'old', state})).rejects.toBeInstanceOf(ApiProblem)
		expect(useSession().signedIn.value).toBe(false)
		expect(localStorage.getItem('cria.refresh')).toBeNull()
	})
})

describe('a sign-in in the app', () => {
	it('is continued with what the device keeps, which is swapped each time', async () => {
		keepRefresh('first')
		const next = makeToken({exp: fromNow(600)})
		const asked = server({'/oauth/token': {body: {access_token: next, refresh_token: 'second'}}, '/user': {body: someone}})

		await startSession()
		expect(useSession().signedIn.value).toBe(true)
		expect(asked[0]).toEqual({path: '/oauth/token', form: {grant_type: 'refresh_token', refresh_token: 'first'}})
		expect(keptRefresh()).toEqual({server: SERVER, token: 'second'})
		expect(await tokenForRequest()).toBe(next)
	})

	it('is nobody\'s when the device keeps nothing', async () => {
		const asked = server({})
		await startSession()
		expect(useSession().status.value).toBe('out')
		expect(asked).toEqual([])
	})

	it('ends when the server no longer continues it, and nothing is kept', async () => {
		keepRefresh('old')
		localStorage.setItem(TOKEN_KEY, makeToken({exp: fromNow(-60)}))
		server({'/oauth/token': {status: 401, body: {status: 401, detail: 'Expired'}}})
		await startSession()
		expect(useSession().status.value).toBe('out')
		expect(localStorage.getItem('cria.refresh')).toBeNull()
	})

	it('sends nothing kept for one server to another', async () => {
		keepRefresh('first', 'https://other.example.com')
		const asked = server({'/oauth/token': {body: {access_token: makeToken({exp: fromNow(600)}), refresh_token: 'second'}}, '/user': {body: someone}})
		await startSession()
		expect(useSession().status.value).toBe('out')
		expect(asked).toEqual([])
		expect(localStorage.getItem('cria.refresh')).toBeNull()
	})

	it('is forgotten when the app turns to another server', async () => {
		keepRefresh('first')
		const token = makeToken({exp: fromNow(600)})
		server({'/oauth/token': {body: {access_token: token, refresh_token: 'second'}}, '/user': {body: someone}})
		await startSession()
		await beginSignIn('/', SERVER, APP_LINK)
		expect(localStorage.getItem(TOKEN_KEY)).toBe(token)

		const asked = server({})
		forgetSignIn()
		expect(useSession().signedIn.value).toBe(false)
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
		expect(localStorage.getItem('cria.refresh')).toBeNull()
		expect(localStorage.getItem('cria.signing-in')).toBeNull()
		// The server before is told nothing: the app may be turning away because it is gone.
		expect(asked).toEqual([])
	})

	it('forgets a token on the device that no session here held', () => {
		// A start that couldn't reach the server: signed out here, with the token still kept.
		localStorage.setItem(TOKEN_KEY, makeToken({exp: fromNow(600)}))
		keepRefresh('first')
		forgetSignIn()
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
		expect(localStorage.getItem('cria.refresh')).toBeNull()
	})

	it('keeps nothing after a sign-out', async () => {
		keepRefresh('first')
		server({'/oauth/token': {body: {access_token: makeToken({exp: fromNow(600)}), refresh_token: 'second'}}, '/user': {body: someone}, '/user/logout': {body: {}}})
		await startSession()
		await signOut()
		expect(useSession().signedIn.value).toBe(false)
		expect(localStorage.getItem('cria.refresh')).toBeNull()
	})
})
