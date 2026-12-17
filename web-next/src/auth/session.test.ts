import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {setupClient} from '@/client/http'
import {userShow} from '@/client/generated/sdk.gen'
import {ApiProblem, Unreachable} from '@/client/problem'
import {CODE_NEEDED, onPersonChanged, resetSession, signIn, signInWithOpenId, signOut, startSession, tokenForRequest, useSession} from '@/auth/session'
import {TOKEN_KEY} from '@/auth/token'
import {fromNow, makeToken} from '@/auth/testToken'

type Answer = {status?: number, body?: unknown} | Error

/** A server that answers by path, and remembers what it was asked. */
function server(answers: Record<string, Answer | (() => Answer | Promise<Answer>)>) {
	const asked: {path: string, authorization: string | null, body: unknown}[] = []
	vi.stubGlobal('fetch', vi.fn(async (input: Request) => {
		const path = new URL(input.url).pathname.replace('/api/v2', '')
		const text = await input.clone().text()
		asked.push({path, authorization: input.headers.get('Authorization'), body: text ? JSON.parse(text) : undefined})
		const found = answers[path]
		const answer = typeof found === 'function' ? await found() : found
		if (answer instanceof Error) {
			throw answer
		}
		if (!answer) {
			return new Response(JSON.stringify({status: 404, detail: 'Not found'}), {status: 404, headers: {'Content-Type': 'application/problem+json'}})
		}
		return new Response(JSON.stringify(answer.body ?? {}), {status: answer.status ?? 200, headers: {'Content-Type': 'application/json'}})
	}))
	return asked
}

const someone = {id: 1, username: 'robin', name: 'Robin'}
const wrongPassword = {status: 412, body: {status: 412, detail: 'Wrong username or password.', code: 1011}}

/** Someone signed in, with their name on the page. Gives what the server is asked from then on. */
async function signedIn(token: string, answers: Parameters<typeof server>[0]) {
	localStorage.setItem(TOKEN_KEY, token)
	const asked = server({'/user': {body: someone}, ...answers})
	await startSession()
	await vi.waitFor(() => expect(useSession().name.value).toBe('Robin'))
	asked.length = 0
	return asked
}

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
})

afterEach(() => vi.unstubAllGlobals())

describe('startSession', () => {
	it('is signed in with a stored token that still works, without asking for a new one', async () => {
		const token = makeToken({exp: fromNow(600)})
		localStorage.setItem(TOKEN_KEY, token)
		const asked = server({'/user': {body: someone}})

		await startSession()
		const {signedIn, name} = useSession()
		expect(signedIn.value).toBe(true)
		await vi.waitFor(() => expect(name.value).toBe('Robin'))
		expect(asked.map(request => request.path)).toEqual(['/user'])
		expect(asked[0]?.authorization).toBe('Bearer ' + token)
	})

	it('continues the session from the cookie when no token is stored', async () => {
		const token = makeToken({exp: fromNow(600)})
		const asked = server({'/user/token/refresh': {body: {token}}, '/user': {body: someone}})

		await startSession()
		expect(useSession().signedIn.value).toBe(true)
		expect(localStorage.getItem(TOKEN_KEY)).toBe(token)
		expect(asked[0]).toMatchObject({path: '/user/token/refresh', authorization: null})
	})

	it('is signed out when the server has no session to continue', async () => {
		localStorage.setItem(TOKEN_KEY, makeToken({exp: fromNow(-60)}))
		server({'/user/token/refresh': {status: 401, body: {status: 401, detail: 'No refresh token provided.'}}})

		await startSession()
		expect(useSession().status.value).toBe('out')
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
	})

	it('leaves a link share\'s token where the classic app keeps it', async () => {
		const share = makeToken({type: 2, exp: fromNow(600)})
		localStorage.setItem(TOKEN_KEY, share)
		server({'/user/token/refresh': {status: 401, body: {status: 401, detail: 'No refresh token provided.'}}})

		await startSession()
		expect(useSession().signedIn.value).toBe(false)
		expect(localStorage.getItem(TOKEN_KEY)).toBe(share)

		// Also when it replaces a user's token while that user is signed in here.
		resetSession()
		localStorage.clear()
		await signedIn(makeToken({exp: fromNow(600)}), {'/user': {body: someone}})
		localStorage.setItem(TOKEN_KEY, share)
		window.dispatchEvent(new StorageEvent('storage', {key: TOKEN_KEY, newValue: share}))
		expect(useSession().signedIn.value).toBe(false)
		expect(localStorage.getItem(TOKEN_KEY)).toBe(share)
	})

	it('takes away a user\'s token that has run out', async () => {
		localStorage.setItem(TOKEN_KEY, makeToken({exp: fromNow(-60)}))
		server({'/user/token/refresh': {status: 401, body: {status: 401, detail: 'No refresh token provided.'}}})

		await startSession()
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
	})

	it('signs out once when asked twice, and says how the session ended', async () => {
		const calls = await signedIn(makeToken({exp: fromNow(600)}), {'/user': {body: someone}, '/logout': {body: {}}})
		expect(useSession().ending.value).toBeNull()

		await Promise.all([signOut(), signOut()])
		expect(calls.filter(call => call.path === '/logout')).toHaveLength(1)
		expect(useSession().ending.value).toBe('signed-out')
	})

	it('hands on where the OpenID provider ends its own session', async () => {
		const address = 'https://id.example.com/end?id_token_hint=abc'
		await signedIn(makeToken({exp: fromNow(600)}), {'/logout': {body: {message: 'Successfully logged out.', oidc_logout_url: address}}})
		await signOut()
		expect(useSession().providerSignOut.value).toBe(address)
		expect(useSession().signedIn.value).toBe(false)
	})

	it('goes nowhere that isn\'t a web address, and nowhere after a plain sign-out', async () => {
		await signedIn(makeToken({exp: fromNow(600)}), {'/logout': {body: {oidc_logout_url: 'javascript:alert(1)'}}})
		await signOut()
		expect(useSession().providerSignOut.value).toBe('')

		resetSession()
		localStorage.clear()
		await signedIn(makeToken({exp: fromNow(600)}), {'/logout': {body: {message: 'Successfully logged out.'}}})
		await signOut()
		expect(useSession().providerSignOut.value).toBe('')
	})

	it('keeps a newer session when the server refuses a token from before it', async () => {
		const newer = makeToken({exp: fromNow(900)})
		// The answer to a request with the old token arrives only after the new sign-in.
		let answerLate: (() => void) | undefined
		const late = new Promise<void>(resolve => {
			answerLate = resolve
		})
		let holdNext = false
		const asked = await signedIn(makeToken({exp: fromNow(600)}), {
			'/login': {body: {token: newer}},
			'/user': async () => {
				if (!holdNext) {
					return {body: someone}
				}
				holdNext = false
				await late
				return {status: 401, body: {status: 401, detail: 'invalid or expired jwt'}}
			},
		})
		holdNext = true

		const stale = userShow()
		await vi.waitFor(() => expect(asked.some(call => call.path === '/user')).toBe(true))
		await signIn({username: 'robin', password: 'a password'})
		answerLate!()
		await expect(stale).rejects.toMatchObject({status: 401})

		expect(useSession().signedIn.value).toBe(true)
		expect(localStorage.getItem(TOKEN_KEY)).toBe(newer)
	})

	it('still signs out after it was asked to with nobody signed in', async () => {
		server({'/user/token/refresh': {status: 401, body: {status: 401, detail: 'No refresh token provided.'}}})
		await startSession()
		await signOut()
		await signOut()

		const asked = server({'/login': {body: {token: makeToken({exp: fromNow(600)})}}, '/user': {body: someone}, '/logout': {body: {}}})
		await signIn({username: 'robin', password: 'a password'})
		expect(useSession().signedIn.value).toBe(true)
		await signOut()
		expect(asked.filter(call => call.path === '/logout')).toHaveLength(1)
		expect(useSession().signedIn.value).toBe(false)
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
	})

	it('says so when a session ends without a sign-out', async () => {
		let taken = true
		await signedIn(makeToken({exp: fromNow(600)}), {
			'/user': () => taken ? {body: someone} : {status: 401, body: {status: 401, detail: 'invalid or expired jwt'}},
		})
		taken = false
		await expect(userShow()).rejects.toMatchObject({status: 401})
		expect(useSession().ending.value).toBe('ended')
	})

	it('leaves alone a token that another tab stored while the server was saying no', async () => {
		const theirs = makeToken({exp: fromNow(600)})
		server({'/user/token/refresh': () => {
			localStorage.setItem(TOKEN_KEY, theirs)
			return {status: 401, body: {status: 401, detail: 'No refresh token provided.'}}
		}})

		await startSession()
		expect(localStorage.getItem(TOKEN_KEY)).toBe(theirs)
	})

	it('doesn\'t take a link share\'s token for a sign-in', async () => {
		localStorage.setItem(TOKEN_KEY, makeToken({type: 2, exp: fromNow(600)}))
		server({'/user/token/refresh': {status: 401, body: {status: 401, detail: 'No refresh token provided.'}}})

		await startSession()
		expect(useSession().status.value).toBe('out')
	})

	it('is signed out, with the token kept, when the server is away and the token is over', async () => {
		const old = makeToken({exp: fromNow(-60)})
		localStorage.setItem(TOKEN_KEY, old)
		server({'/user/token/refresh': new TypeError('Failed to fetch')})

		await startSession()
		expect(useSession().status.value).toBe('out')
		expect(localStorage.getItem(TOKEN_KEY)).toBe(old)
	})
})

describe('signIn', () => {
	it('signs in and loads who it is', async () => {
		const token = makeToken({exp: fromNow(600)})
		const asked = server({'/login': {body: {token}}, '/user': {body: someone}})

		await signIn({username: 'robin', password: 'a password', long: true})
		expect(useSession().signedIn.value).toBe(true)
		expect(useSession().name.value).toBe('Robin')
		expect(asked[0]).toMatchObject({path: '/login', authorization: null, body: {username: 'robin', password: 'a password', long_token: true}})
		expect(asked[0]?.body).not.toHaveProperty('totp_passcode')
	})

	it('says why it didn\'t, with the server\'s code', async () => {
		server({'/login': wrongPassword})

		const error = await signIn({username: 'robin', password: 'wrong'}).catch((thrown: unknown) => thrown)
		expect(error).toBeInstanceOf(ApiProblem)
		expect(error).toMatchObject({status: 412, code: 1011, message: 'Wrong username or password.'})
		expect(useSession().signedIn.value).toBe(false)
	})

	it('says when a code from the authenticator app is still to come, and sends it the next time', async () => {
		const token = makeToken({exp: fromNow(600)})
		let tries = 0
		const asked = server({
			'/login': () => ++tries === 1 ? {status: 412, body: {status: 412, detail: 'Invalid totp passcode.', code: CODE_NEEDED}} : {body: {token}},
			'/user': {body: someone},
		})

		await expect(signIn({username: 'robin', password: 'a password'})).rejects.toMatchObject({code: CODE_NEEDED})
		await signIn({username: 'robin', password: 'a password', code: '123456'})
		expect(asked[1]?.body).toMatchObject({totp_passcode: '123456'})
		expect(useSession().signedIn.value).toBe(true)
	})

	it('says when the server can\'t be reached', async () => {
		server({'/login': new TypeError('Failed to fetch')})
		await expect(signIn({username: 'robin', password: 'a password'})).rejects.toBeInstanceOf(Unreachable)
	})
})

describe('a sign-in whose details don\'t come', () => {
	it('stands when the server can\'t say who it is just now', async () => {
		const token = makeToken({exp: fromNow(600)})
		server({'/login': {body: {token}}, '/user': {status: 500, body: {status: 500, detail: 'Internal Server Error'}}})

		await signIn({username: 'robin', password: 'a password'})

		expect(useSession().signedIn.value).toBe(true)
		expect(useSession().name.value).toBe('')
		expect(localStorage.getItem(TOKEN_KEY)).toBe(token)
	})

	it('stands after an OpenID provider too', async () => {
		server({'/auth/openid/example/callback': {body: {token: makeToken({exp: fromNow(600)})}}, '/user': new TypeError('Failed to fetch')})

		await signInWithOpenId('example', 'code-from-the-provider', 'https://cria.example.com/auth/openid/example')

		expect(useSession().signedIn.value).toBe(true)
	})

	it('fails when the server refuses the new token straight away', async () => {
		server({'/login': {body: {token: makeToken({exp: fromNow(600)})}}, '/user': {status: 401, body: {status: 401, detail: 'invalid or expired jwt'}}})

		await expect(signIn({username: 'robin', password: 'a password'})).rejects.toThrow()
		expect(useSession().signedIn.value).toBe(false)
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
	})
})

describe('signInWithOpenId', () => {
	const callback = '/auth/openid/example/callback'
	const address = 'https://cria.example.com/auth/openid/example'

	it('sends the provider\'s code and where it came back to, and takes the token', async () => {
		const token = makeToken({exp: fromNow(600)})
		const asked = server({[callback]: {body: {token}}, '/user': {body: someone}})

		await signInWithOpenId('example', 'code-from-the-provider', address)

		expect(asked[0]).toMatchObject({path: callback, body: {code: 'code-from-the-provider', redirect_url: address}})
		expect(asked[0]!.body).not.toHaveProperty('totp_passcode')
		expect(useSession().signedIn.value).toBe(true)
		expect(useSession().name.value).toBe('Robin')
		expect(localStorage.getItem(TOKEN_KEY)).toBe(token)
	})

	it('sends the authenticator code along when there is one', async () => {
		const asked = server({[callback]: {body: {token: makeToken({exp: fromNow(600)})}}, '/user': {body: someone}})

		await signInWithOpenId('example', 'code-from-the-provider', address, '123456')

		expect(asked[0]!.body).toMatchObject({totp_passcode: '123456'})
	})

	it('says when a code from the authenticator app is still to come, and signs nobody in', async () => {
		server({[callback]: {status: 412, body: {status: 412, detail: 'Invalid totp passcode.', code: CODE_NEEDED}}})

		await expect(signInWithOpenId('example', 'code-from-the-provider', address)).rejects.toMatchObject({code: CODE_NEEDED})
		expect(useSession().signedIn.value).toBe(false)
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
	})

	it('fails when the server sends no token', async () => {
		server({[callback]: {body: {}}})
		await expect(signInWithOpenId('example', 'code-from-the-provider', address)).rejects.toThrow('The server sent no token.')
		expect(useSession().signedIn.value).toBe(false)
	})
})

describe('a session under way', () => {
	it('gets a new token before a request when the old one is about to end, once for requests side by side', async () => {
		const old = makeToken({exp: fromNow(600)})
		const next = makeToken({id: 1, exp: fromNow(1200)})
		const asked = await signedIn(old, {'/user/token/refresh': {body: {token: next}}})

		vi.useFakeTimers({now: Date.now() + 590_000, toFake: ['Date']})
		try {
			await Promise.all([userShow(), userShow()])
		} finally {
			vi.useRealTimers()
		}
		expect(asked.filter(request => request.path === '/user/token/refresh')).toHaveLength(1)
		expect(asked.filter(request => request.path === '/user').map(request => request.authorization)).toEqual(['Bearer ' + next, 'Bearer ' + next])
		expect(localStorage.getItem(TOKEN_KEY)).toBe(next)
	})

	it('takes the token another tab stored instead of asking again', async () => {
		const asked = await signedIn(makeToken({exp: fromNow(600)}), {})
		const theirs = makeToken({exp: fromNow(1800)})

		vi.useFakeTimers({now: Date.now() + 590_000, toFake: ['Date']})
		try {
			localStorage.setItem(TOKEN_KEY, theirs)
			expect(await tokenForRequest()).toBe(theirs)
		} finally {
			vi.useRealTimers()
		}
		expect(asked).toEqual([])
	})

	it('ends when the server no longer takes the token', async () => {
		let taken = true
		await signedIn(makeToken({exp: fromNow(600)}), {
			'/user': () => taken ? {body: someone} : {status: 401, body: {status: 401, detail: 'invalid or expired jwt'}},
		})
		taken = false
		await expect(userShow()).rejects.toMatchObject({status: 401})
		expect(useSession().status.value).toBe('out')
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()
	})

	it('doesn\'t end on a 401 from a route that needs no sign-in', async () => {
		await signedIn(makeToken({exp: fromNow(600)}), {'/login': {status: 401, body: {status: 401, detail: 'no'}}})
		await expect(signIn({username: 'x', password: 'y'})).rejects.toMatchObject({status: 401})
		expect(useSession().status.value).toBe('in')
	})

	it('stays when a new token can\'t be fetched because the server is away', async () => {
		const asked = await signedIn(makeToken({exp: fromNow(600)}), {'/user/token/refresh': new TypeError('Failed to fetch')})
		vi.useFakeTimers({now: Date.now() + 590_000, toFake: ['Date']})
		try {
			await expect(userShow()).rejects.toBeInstanceOf(Unreachable)
		} finally {
			vi.useRealTimers()
		}
		expect(useSession().status.value).toBe('in')
		expect(asked.map(request => request.path)).toEqual(['/user/token/refresh'])
	})

	it('signs out on the server and here, and here even when the server is away', async () => {
		const asked = await signedIn(makeToken({exp: fromNow(600)}), {'/logout': {body: {message: 'ok'}}})
		await signOut()
		expect(asked.map(request => request.path)).toEqual(['/logout'])
		expect(useSession().status.value).toBe('out')
		expect(localStorage.getItem(TOKEN_KEY)).toBeNull()

		resetSession()
		await signedIn(makeToken({exp: fromNow(600)}), {'/logout': new TypeError('Failed to fetch')})
		await signOut()
		expect(useSession().status.value).toBe('out')
	})

	it('says nothing ended, and of no changed person, when nobody was signed in', async () => {
		const changed = vi.fn()
		const stop = onPersonChanged(changed)
		try {
			// A start without a session, then a sign-out while signed out.
			server({'/user/token/refresh': {status: 401, body: {status: 401, detail: 'no refresh token'}}, '/logout': {body: {}}})
			await startSession()
			expect(useSession().status.value).toBe('out')
			await signOut()
			expect(changed).not.toHaveBeenCalled()
			expect(useSession().ending.value).toBeNull()
		} finally {
			stop()
		}
	})

	it('says when the person is no longer the same: a sign-out, a refused token, another tab', async () => {
		const changed = vi.fn()
		const stop = onPersonChanged(changed)
		try {
			let taken = true
			await signedIn(makeToken({exp: fromNow(600)}), {
				'/user': () => taken ? {body: someone} : {status: 401, body: {status: 401, detail: 'invalid or expired jwt'}},
				'/logout': {body: {}},
				'/login': {body: {token: makeToken({id: 2, exp: fromNow(600)})}},
			})
			expect(changed).not.toHaveBeenCalled()

			// Someone else signs in over the session.
			await signIn({username: 'sam', password: 'a password'})
			expect(changed).toHaveBeenCalledTimes(1)

			// Another tab signs in as a third person.
			const third = makeToken({id: 3, exp: fromNow(600)})
			localStorage.setItem(TOKEN_KEY, third)
			window.dispatchEvent(new StorageEvent('storage', {key: TOKEN_KEY, newValue: third}))
			expect(changed).toHaveBeenCalledTimes(2)

			// The same person's new token changes nothing.
			const renewed = makeToken({id: 3, exp: fromNow(900)})
			localStorage.setItem(TOKEN_KEY, renewed)
			window.dispatchEvent(new StorageEvent('storage', {key: TOKEN_KEY, newValue: renewed}))
			expect(changed).toHaveBeenCalledTimes(2)

			// The server refuses the token.
			taken = false
			await expect(userShow()).rejects.toMatchObject({status: 401})
			expect(changed).toHaveBeenCalledTimes(3)
		} finally {
			stop()
		}
	})

	it('follows a sign-out in another tab', async () => {
		await signedIn(makeToken({exp: fromNow(600)}), {})
		localStorage.removeItem(TOKEN_KEY)
		window.dispatchEvent(new StorageEvent('storage', {key: TOKEN_KEY, newValue: null}))
		expect(useSession().status.value).toBe('out')
	})
})
