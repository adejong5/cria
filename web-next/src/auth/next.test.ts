import {describe, expect, it} from 'vitest'
import {safeNext} from '@/auth/next'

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
