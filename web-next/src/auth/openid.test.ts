import {beforeEach, describe, expect, it} from 'vitest'
import {beginOpenId, endOpenId, keepTotp, redirectUrl, takeTotp} from '@/auth/openid'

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
		const url = new URL(beginOpenId(provider, '/upcoming'))
		expect(url.origin + url.pathname).toBe('https://id.example.com/authorize')
		expect(url.searchParams.get('tenant')).toBe('a')
		expect(url.searchParams.get('client_id')).toBe('cria')
		expect(url.searchParams.get('response_type')).toBe('code')
		expect(url.searchParams.get('scope')).toBe('openid email')
		expect(url.searchParams.get('redirect_uri')).toBe(window.location.origin + '/auth/openid/example')
		expect(url.searchParams.get('state')).toMatch(/^[0-9a-f]{48}$/)
	})

	it('has a state of its own each time', () => {
		const first = new URL(beginOpenId(provider, '/')).searchParams.get('state')
		const second = new URL(beginOpenId(provider, '/')).searchParams.get('state')
		expect(first).not.toBe(second)
	})

	it('ends with the state it began with, and where to go', () => {
		const state = new URL(beginOpenId(provider, '/upcoming')).searchParams.get('state')
		expect(endOpenId(state)).toEqual({ours: true, next: '/upcoming'})
	})

	it('ends once', () => {
		const state = new URL(beginOpenId(provider, '/upcoming')).searchParams.get('state')
		endOpenId(state)
		expect(endOpenId(state)).toEqual({ours: false, next: '/'})
	})

	it('is not ours with another state, or none, or when none was begun', () => {
		expect(endOpenId('anything')).toEqual({ours: false, next: '/'})
		beginOpenId(provider, '/upcoming')
		expect(endOpenId('something else').ours).toBe(false)
		beginOpenId(provider, '/upcoming')
		expect(endOpenId(undefined).ours).toBe(false)
		beginOpenId(provider, '/upcoming')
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
