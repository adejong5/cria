import {describe, expect, it} from 'vitest'
import {askerAt, backToApp, readAppRequest, type AppRequest} from '@/auth/appSignIn'

const asked = {
	response_type: 'code',
	client_id: 'cria-android',
	redirect_uri: 'vikunja-cria://callback',
	state: 'abc',
	code_challenge: 'challenge',
	code_challenge_method: 'S256',
}

describe('who waits at an address', () => {
	it('is an app at a link of its own', () => {
		expect(askerAt('vikunja-cria://callback')).toBe('app')
		expect(askerAt('vikunja-flutter://callback?x=1')).toBe('app')
	})

	it('is a program at an http address of this computer', () => {
		for (const address of ['http://localhost:8080/cb', 'http://LOCALHOST/cb', 'http://127.0.0.1:5173/', 'http://127.1.2.3/', 'http://[::1]:9000/cb']) {
			expect(askerAt(address), address).toBe('program')
		}
	})

	it('is nobody anywhere else', () => {
		for (const address of ['https://example.com/cb', 'http://example.com/cb', 'https://localhost/cb', 'http://localhost.example.com/', 'http://1270.0.0.1/', 'javascript:alert(1)', 'data:text/html,x', 'cria://callback', 'not an address', '']) {
			expect(askerAt(address), address).toBeNull()
		}
	})
})

describe('what an app asks for', () => {
	it('is read from the address', () => {
		expect(readAppRequest(asked)).toEqual({
			clientId: 'cria-android',
			redirectUri: 'vikunja-cria://callback',
			state: 'abc',
			codeChallenge: 'challenge',
			asker: 'app',
		})
		expect(readAppRequest({...asked, state: undefined, redirect_uri: 'http://localhost:1/cb'})).toMatchObject({state: '', asker: 'program'})
	})

	it('is refused in words when a part is missing', () => {
		for (const name of ['response_type', 'client_id', 'redirect_uri', 'code_challenge', 'code_challenge_method']) {
			expect(readAppRequest({...asked, [name]: undefined}), name).toMatch(/not complete/)
		}
		// Given twice, a part is a list: not one to go by.
		expect(readAppRequest({...asked, redirect_uri: ['vikunja-cria://a', 'https://example.com']})).toMatch(/not complete/)
	})

	it('is refused when it is another kind of sign-in', () => {
		expect(readAppRequest({...asked, response_type: 'token'})).toMatch(/doesn't have/)
		expect(readAppRequest({...asked, code_challenge_method: 'plain'})).toMatch(/doesn't have/)
	})

	it('is refused when the answer would go somewhere else', () => {
		expect(readAppRequest({...asked, redirect_uri: 'https://example.com/cb'})).toMatch(/Nothing was signed in/)
	})
})

describe('the way back to the app', () => {
	const request = readAppRequest(asked) as AppRequest

	it('carries the code and what the app sent along', () => {
		expect(backToApp(request, {code: 'c0de'})).toBe('vikunja-cria://callback?code=c0de&state=abc')
		expect(backToApp({...request, redirectUri: 'http://localhost:8080/cb?from=here', state: ''}, {code: 'a b'})).toBe('http://localhost:8080/cb?from=here&code=a+b')
	})

	it('says so when the person said no', () => {
		expect(backToApp(request, {error: 'access_denied'})).toBe('vikunja-cria://callback?error=access_denied&state=abc')
	})
})
