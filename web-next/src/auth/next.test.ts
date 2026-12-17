import {describe, expect, it} from 'vitest'
import {nextQuery, safeNext, webAddress} from '@/auth/next'
import {routes} from '@/router/routes'

describe('safeNext', () => {
	it('is the page that was asked for', () => {
		expect(safeNext('/upcoming')).toBe('/upcoming')
		expect(safeNext('/lists/3?sort=due#top')).toBe('/lists/3?sort=due#top')
	})

	it('is the start page for anything that isn\'t a page of this site', () => {
		for (const next of [undefined, null, 3, '', 'upcoming', '//example.com', '/\\example.com', 'https://example.com/', 'javascript:alert(1)', '/\t/example.com', ['/a']]) {
			expect(safeNext(next), String(next)).toBe('/')
		}
	})

	it('doesn\'t lead back to signing in', () => {
		expect(safeNext('/login?next=/today')).toBe('/')
		expect(safeNext('/register')).toBe('/')
		expect(safeNext('/confirm-email')).toBe('/')
		expect(safeNext('/auth/openid/example?code=x')).toBe('/')
	})

	it('reads an address as the router does: whatever its case, its last slash, its encoding', () => {
		for (const next of ['/Login', '/login/', '/Auth/OpenID/example', '/password-reset/?x=1', '/GET-PASSWORD-RESET', '/%6Cogin', '/confirm-email/#a']) {
			expect(safeNext(next), next).toBe('/')
		}
		expect(safeNext('/%')).toBe('/')
		// Not a sign-in page, however alike.
		expect(safeNext('/login-help')).toBe('/login-help')
		expect(safeNext('/authors')).toBe('/authors')
	})

	it('knows every page that needs no sign-in, from the routes', () => {
		for (const route of routes.filter(each => each.meta?.public)) {
			expect(safeNext(route.path.replace(':provider', 'example')), route.path).toBe('/')
		}
		for (const route of routes.filter(each => !each.meta?.public && !each.path.includes(':'))) {
			expect(safeNext(route.path), route.path).toBe(route.path)
		}
	})
})

describe('webAddress', () => {
	it('takes a web address as it is', () => {
		expect(webAddress('https://id.example.com/logout?id_token_hint=abc&post_logout_redirect_uri=https%3A%2F%2Ftodo.example.com%2F'))
			.toBe('https://id.example.com/logout?id_token_hint=abc&post_logout_redirect_uri=https%3A%2F%2Ftodo.example.com%2F')
		expect(webAddress('http://127.0.0.1:8097/end')).toBe('http://127.0.0.1:8097/end')
	})

	it('takes nothing else', () => {
		for (const value of ['javascript:alert(1)', 'data:text/html,hello', '/logout', 'id.example.com', '', undefined, null, 7]) {
			expect(webAddress(value), String(value)).toBe('')
		}
	})
})

describe('nextQuery', () => {
	it('carries a page of this site along', () => {
		expect(nextQuery('/lists/4?done=1')).toEqual({next: '/lists/4?done=1'})
	})

	it('carries nothing for the start page, or for what is no page of this site', () => {
		for (const value of ['/', undefined, 'https://example.com/', '/login', ['/today']]) {
			expect(nextQuery(value)).toEqual({})
		}
	})
})
