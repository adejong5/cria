import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {setupClient} from '@/client/http'
import {Unreachable} from '@/client/problem'
import {resetSession, startSession, tokenForRequest, useSession} from '@/auth/session'
import {fromNow, makeToken} from '@/auth/testToken'
import {SERVER_KEY} from '@/app/server'
import {forgetSignIn, setupAppSignIn} from '@/app/signIn'
import {nativeKeeper, type CriaNative} from '@/app/native'

const SERVER = 'https://cria.example.com'
const someone = {id: 1, username: 'robin', name: 'Robin'}

/** The app's native part, with a sign-in of its own to hand out. */
function aNative(token: () => Promise<string | null>) {
	const calls: unknown[][] = []
	const native: CriaNative = {
		begin: options => {
			calls.push(['begin', options])
			return Promise.resolve()
		},
		end: () => {
			calls.push(['end'])
			return Promise.resolve()
		},
		token: async options => {
			calls.push(['token', options])
			return {token: await token()}
		},
	}
	return {native, calls}
}

/** The server, for who is signed in: asked with the token the native part gave. */
function server(): string[] {
	const sent: string[] = []
	vi.stubGlobal('fetch', vi.fn((input: Request) => {
		sent.push(`${new URL(input.url).pathname} ${input.headers.get('Authorization') ?? ''}`)
		return Promise.resolve(new Response(JSON.stringify(someone), {status: 200, headers: {'Content-Type': 'application/json'}}))
	}))
	return sent
}

beforeEach(() => {
	localStorage.clear()
	localStorage.setItem(SERVER_KEY, SERVER)
	resetSession()
	setupClient()
})

afterEach(() => vi.unstubAllGlobals())

describe('a sign-in the app\'s native part keeps', () => {
	it('is continued with the token the native part hands out, for the server the app has', async () => {
		const token = makeToken({exp: fromNow(600)})
		const {native, calls} = aNative(() => Promise.resolve(token))
		const sent = server()
		setupAppSignIn(nativeKeeper(native))

		await startSession()
		expect(useSession().signedIn.value).toBe(true)
		expect(await tokenForRequest()).toBe(token)
		expect(calls).toEqual([['token', {server: SERVER}]])
		// The page itself asks the server for no token, and keeps nothing that continues the sign-in.
		expect(sent.some(request => request.includes('/oauth/token'))).toBe(false)
		expect(localStorage.getItem('cria.refresh')).toBeNull()
	})

	it('is nobody\'s when the native part has none, or the server ended it', async () => {
		const {native} = aNative(() => Promise.resolve(null))
		server()
		setupAppSignIn(nativeKeeper(native))
		await startSession()
		expect(useSession().status.value).toBe('out')
	})

	it('stays as it is when the server can\'t be asked', async () => {
		const keeper = nativeKeeper(aNative(() => Promise.reject(Object.assign(new Error('The server can\'t be reached.'), {code: 'unreachable'}))).native)
		await expect(keeper.next(SERVER)).rejects.toBeInstanceOf(Unreachable)
	})

	it('says what else went wrong as it is: a phone that didn\'t keep the sign-in is not a server out of reach', async () => {
		const notKept = Object.assign(new Error('The sign-in could not be kept on this phone.'), {code: 'not-kept'})
		const keeper = nativeKeeper(aNative(() => Promise.reject(notKept)).native)
		await expect(keeper.next(SERVER)).rejects.toBe(notKept)
	})

	it('is handed to the native part when it begins, and forgotten there when it ends', async () => {
		const {native, calls} = aNative(() => Promise.resolve(null))
		const keeper = nativeKeeper(native)
		await keeper.began(SERVER, 'first')
		expect(calls).toEqual([['begin', {server: SERVER, refresh: 'first'}]])

		setupAppSignIn(keeper)
		forgetSignIn()
		expect(calls.at(-1)).toEqual(['end'])
	})

	it('tries again when the native part can\'t forget it, then says so and goes on', async () => {
		const logged = vi.spyOn(console, 'error').mockImplementation(() => undefined)
		let tried = 0
		const native = {...aNative(() => Promise.resolve(null)).native, end: () => {
			tried++
			return Promise.reject(new Error('no'))
		}}
		nativeKeeper(native, () => Promise.resolve()).forget()
		await vi.waitFor(() => expect(logged).toHaveBeenCalled())
		expect(tried).toBe(3)
		logged.mockRestore()
	})

	it('forgets it at the second try, and says nothing', async () => {
		const logged = vi.spyOn(console, 'error').mockImplementation(() => undefined)
		let tried = 0
		const native = {...aNative(() => Promise.resolve(null)).native, end: () => ++tried === 1 ? Promise.reject(new Error('no')) : Promise.resolve()}
		nativeKeeper(native, () => Promise.resolve()).forget()
		await vi.waitFor(() => expect(tried).toBe(2))
		expect(logged).not.toHaveBeenCalled()
		logged.mockRestore()
	})

	it('hands what an earlier build kept in the page to the native part, and leaves none of it', async () => {
		localStorage.setItem('cria.refresh', JSON.stringify({server: SERVER, token: 'left-behind'}))
		const {native, calls} = aNative(() => Promise.resolve(null))
		setupAppSignIn(nativeKeeper(native))
		expect(calls).toEqual([['begin', {server: SERVER, refresh: 'left-behind'}]])
		await vi.waitFor(() => expect(localStorage.getItem('cria.refresh')).toBeNull())
	})

	it('leaves none of it either when the native part does not take it', async () => {
		const logged = vi.spyOn(console, 'error').mockImplementation(() => undefined)
		localStorage.setItem('cria.refresh', JSON.stringify({server: SERVER, token: 'left-behind'}))
		const native = {...aNative(() => Promise.resolve(null)).native, begin: () => Promise.reject(new Error('no'))}
		setupAppSignIn(nativeKeeper(native))
		await vi.waitFor(() => expect(localStorage.getItem('cria.refresh')).toBeNull())
		expect(logged).toHaveBeenCalled()
		logged.mockRestore()
	})

	it('removes what is there and is no sign-in', () => {
		localStorage.setItem('cria.refresh', 'not a sign-in')
		setupAppSignIn(nativeKeeper(aNative(() => Promise.resolve(null)).native))
		expect(localStorage.getItem('cria.refresh')).toBeNull()
	})

})
