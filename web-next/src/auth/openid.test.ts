import {beforeEach, describe, expect, it, vi} from 'vitest'
import {ApiProblem, Unreachable} from '@/client/problem'
import {CODE_NEEDED} from '@/auth/session'
import {beginOpenId, endOpenId, finishOpenId, keepTotp, redirectUrl, takeTotp} from '@/auth/openid'

const provider = {key: 'example', name: 'Example', auth_url: 'https://id.example.com/authorize?tenant=a', client_id: 'cria', scope: 'openid email'}

beforeEach(() => sessionStorage.clear())

describe('redirectUrl', () => {
	it('is this site\'s fixed address for the provider', () => {
		expect(redirectUrl('example', 'https://cria.example.com')).toBe('https://cria.example.com/auth/openid/example')
		expect(redirectUrl('a/b', 'https://cria.example.com')).toBe('https://cria.example.com/auth/openid/a%2Fb')
	})
})

describe('an attempt', () => {
	it('sends the browser to the provider with everything it needs, escaped', () => {
		const url = new URL(beginOpenId(provider, '/calendar'))
		expect(url.origin + url.pathname).toBe('https://id.example.com/authorize')
		expect(url.searchParams.get('tenant')).toBe('a')
		expect(url.searchParams.get('client_id')).toBe('cria')
		expect(url.searchParams.get('response_type')).toBe('code')
		expect(url.searchParams.get('scope')).toBe('openid email')
		expect(url.searchParams.get('redirect_uri')).toBe(window.location.origin + '/auth/openid/example')
		expect(url.searchParams.get('state')).toMatch(/^[0-9a-f]{48}$/)
	})

	it('goes only to a web address, and keeps nothing for an attempt it refuses', () => {
		for (const auth_url of ['javascript:alert(1)', 'data:text/html,x', '', 'not an address', undefined]) {
			expect(() => beginOpenId({...provider, auth_url}, '/calendar', '123456'), String(auth_url)).toThrow('no web address')
		}
		expect(sessionStorage.length).toBe(0)
	})

	it('has a state of its own each time', () => {
		const first = new URL(beginOpenId(provider, '/')).searchParams.get('state')
		const second = new URL(beginOpenId(provider, '/')).searchParams.get('state')
		expect(first).not.toBe(second)
	})

	it('ends with the state it began with, and where to go', () => {
		const state = new URL(beginOpenId(provider, '/calendar')).searchParams.get('state')
		expect(endOpenId(state)).toEqual({ours: true, next: '/calendar'})
	})

	it('ends once', () => {
		const state = new URL(beginOpenId(provider, '/calendar')).searchParams.get('state')
		endOpenId(state)
		expect(endOpenId(state)).toEqual({ours: false, next: '/'})
	})

	it('is not ours with another state, or none, or when none was begun', () => {
		expect(endOpenId('anything')).toEqual({ours: false, next: '/'})
		beginOpenId(provider, '/calendar')
		expect(endOpenId('something else').ours).toBe(false)
		beginOpenId(provider, '/calendar')
		expect(endOpenId(undefined).ours).toBe(false)
		beginOpenId(provider, '/calendar')
		expect(endOpenId('').ours).toBe(false)
	})
})

describe('the authenticator code', () => {
	it('is kept for the next round, and handed over once', () => {
		expect(takeTotp()).toBe('')
		keepTotp('123456')
		expect(takeTotp()).toBe('123456')
		expect(takeTotp()).toBe('')
	})
})

describe('finishOpenId', () => {
	const provider = {key: 'example', name: 'Example', auth_url: 'https://id.example.com/authorize', client_id: 'cria', scope: 'openid'}

	/** The state this browser sent out with an attempt that began on `next`. */
	function begun(next: string, totp = ''): string {
		return new URL(beginOpenId(provider, next, totp)).searchParams.get('state')!
	}

	it('signs in with the provider\'s code and says where the person was going', async () => {
		const state = begun('/lists/4')
		const signInWith = vi.fn(async () => undefined)

		expect(await finishOpenId({provider: 'example', code: 'abc', refused: false, state}, signInWith)).toEqual({is: 'in', next: '/lists/4'})
		expect(signInWith).toHaveBeenCalledWith('example', 'abc', redirectUrl('example'), undefined)
	})

	it('refuses a return this browser didn\'t ask for, and one used before', async () => {
		const signInWith = vi.fn(async () => undefined)
		begun('/today')
		expect(await finishOpenId({provider: 'example', code: 'abc', refused: false, state: 'someone-elses'}, signInWith))
			.toMatchObject({is: 'failed', problem: expect.stringContaining('wasn\'t started here')})

		const state = begun('/today')
		await finishOpenId({provider: 'example', code: 'abc', refused: false, state}, signInWith)
		expect(await finishOpenId({provider: 'example', code: 'abc', refused: false, state}, signInWith)).toMatchObject({is: 'failed'})
		expect(signInWith).toHaveBeenCalledTimes(1)
	})

	it('says so when the provider refused, or sent no code', async () => {
		const signInWith = vi.fn(async () => undefined)
		expect(await finishOpenId({provider: 'example', code: 'abc', refused: true, state: begun('/today')}, signInWith))
			.toMatchObject({is: 'failed', problem: 'The sign-in was cancelled, or the provider refused it.'})
		expect(await finishOpenId({provider: 'example', code: '', refused: false, state: begun('/today')}, signInWith)).toMatchObject({is: 'failed'})
		expect(signInWith).not.toHaveBeenCalled()
	})

	it('asks for the authenticator code, and keeps where the person was going', async () => {
		const needed = async () => {
			throw new ApiProblem(412, 'Invalid totp passcode.', CODE_NEEDED)
		}
		expect(await finishOpenId({provider: 'example', code: 'abc', refused: false, state: begun('/calendar')}, needed))
			.toEqual({is: 'code', next: '/calendar', problem: ''})
	})

	it('sends the kept authenticator code along with the next round, once', async () => {
		const signInWith = vi.fn(async () => undefined)
		await finishOpenId({provider: 'example', code: 'def', refused: false, state: begun('/calendar', '123456')}, signInWith)
		expect(signInWith).toHaveBeenCalledWith('example', 'def', redirectUrl('example'), '123456')
		expect(takeTotp()).toBe('')
	})

	it('asks again, and says why, when the kept code wasn\'t taken', async () => {
		const wrong = async () => {
			throw new ApiProblem(412, 'Invalid totp passcode.', CODE_NEEDED)
		}
		expect(await finishOpenId({provider: 'example', code: 'def', refused: false, state: begun('/calendar', '000000')}, wrong))
			.toEqual({is: 'code', next: '/calendar', problem: 'Invalid totp passcode.'})
	})

	it('sends no code kept for an attempt that was given up at the provider', async () => {
		// A code was entered, the browser went to the provider, and came back to the login page without one.
		begun('/calendar', '123456')
		const signInWith = vi.fn(async () => undefined)
		await finishOpenId({provider: 'example', code: 'def', refused: false, state: begun('/calendar')}, signInWith)
		expect(signInWith).toHaveBeenCalledWith('example', 'def', redirectUrl('example'), undefined)
	})

	it('says what went wrong otherwise', async () => {
		const away = async () => {
			throw new Unreachable(null)
		}
		expect(await finishOpenId({provider: 'example', code: 'abc', refused: false, state: begun('/today')}, away))
			.toMatchObject({is: 'failed', problem: 'The server can\'t be reached. Check your connection and try again.'})
	})

	it('never leads off this site afterwards', async () => {
		const state = begun('https://example.com/')
		expect(await finishOpenId({provider: 'example', code: 'abc', refused: false, state}, async () => undefined)).toEqual({is: 'in', next: '/'})
	})
})
