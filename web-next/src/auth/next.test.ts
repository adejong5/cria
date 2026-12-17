import {describe, expect, it} from 'vitest'
import {safeNext, webAddress} from '@/auth/next'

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
