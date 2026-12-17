import {describe, expect, it} from 'vitest'
import {safeNext} from '@/auth/next'
import {routes} from '@/router'

describe('the pages that need no sign-in', () => {
	it('are never where signing in leads back to', () => {
		const open = routes.filter(route => route.meta?.public === true)
		expect(open.length).toBeGreaterThan(0)
		for (const route of open) {
			const path = route.path.replace(':provider', 'example')
			expect(safeNext(path), path).toBe('/')
		}
	})
})
