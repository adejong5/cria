import {describe, expect, it} from 'vitest'
import {classicAddress} from '@/router/classic'

describe('classicAddress', () => {
	it('hands over what this app has no screen for yet', () => {
		expect(classicAddress('/projects/12', '/projects/12')).toBe('/classic/projects/12')
		expect(classicAddress('/user/settings', '/user/settings?tab=general')).toBe('/classic/user/settings?tab=general')
		expect(classicAddress('/share/abc/auth', '/share/abc/auth#x')).toBe('/classic/share/abc/auth#x')
	})

	it('hands over the task addresses that only the classic app has', () => {
		expect(classicAddress('/tasks/PROJ-12', '/tasks/PROJ-12')).toBe('/classic/tasks/PROJ-12')
		expect(classicAddress('/tasks/by/upcoming', '/tasks/by/upcoming')).toBe('/classic/tasks/by/upcoming')
		expect(classicAddress('/tasks', '/tasks')).toBe('/classic/tasks')
		expect(classicAddress('/tasks/12/edit', '/tasks/12/edit')).toBe('/classic/tasks/12/edit')
		expect(classicAddress('/labels/new', '/labels/new')).toBe('/classic/labels/new')
		expect(classicAddress('/labels/7/edit', '/labels/7/edit')).toBe('/classic/labels/7/edit')
		expect(classicAddress('/filters/new', '/filters/new')).toBe('/classic/filters/new')
		expect(classicAddress('/filters/3/edit', '/filters/3/edit')).toBe('/classic/filters/3/edit')
	})

	it('hands over the email link that is still the classic app\'s, with its token', () => {
		expect(classicAddress('/', '/#accountDeletionConfirm=tok')).toBe('/classic/#accountDeletionConfirm=tok')
		expect(classicAddress('/today', '/today?a=1&accountDeletionConfirm=tok')).toBe('/classic/today?a=1&accountDeletionConfirm=tok')
	})

	it('keeps signing in, and the email links for it, here', () => {
		expect(classicAddress('/login', '/login')).toBeNull()
		expect(classicAddress('/auth/openid/example', '/auth/openid/example?code=abc&state=def')).toBeNull()
		// Where an app is signed in.
		expect(classicAddress('/oauth/authorize', '/oauth/authorize?client_id=x')).toBeNull()
		expect(classicAddress('/', '/?userPasswordReset=tok')).toBeNull()
		expect(classicAddress('/', '/#userEmailConfirm=tok')).toBeNull()
	})

	it('keeps this app\'s own addresses', () => {
		expect(classicAddress('/', '/')).toBeNull()
		expect(classicAddress('/today', '/today')).toBeNull()
		expect(classicAddress('/lists', '/lists?sort=due')).toBeNull()
		expect(classicAddress('/about', '/about')).toBeNull()
		expect(classicAddress('/tasks/12', '/tasks/12')).toBeNull()
		expect(classicAddress('/labels', '/labels')).toBeNull()
		expect(classicAddress('/labels/7', '/labels/7?x=1')).toBeNull()
		expect(classicAddress('/filters/3', '/filters/3')).toBeNull()
		expect(classicAddress('/tasks/12/', '/tasks/12/?from=mail')).toBeNull()
	})

	it('goes by whole parts of the path', () => {
		expect(classicAddress('/username', '/username')).toBeNull()
		expect(classicAddress('/projectsoon', '/projectsoon')).toBeNull()
		expect(classicAddress('/today', '/today?note=accountDeletionConfirm')).toBeNull()
	})

	it('never leaves this site', () => {
		for (const [path, fullPath] of [
			['//example.com/projects', '//example.com/projects'],
			['/projects//example.com', '/projects//example.com'],
			['/projects/1', '/projects/1?next=https://example.com'],
		] as const) {
			const address = classicAddress(path, fullPath)
			if (address !== null) {
				expect(new URL(address, 'https://cria.example.com').origin).toBe('https://cria.example.com')
				expect(address.startsWith('/classic/')).toBe(true)
			}
		}
		expect(classicAddress('projects/1', 'projects/1')).toBeNull()
		expect(classicAddress('/projects/1', 'https://example.com/projects/1')).toBeNull()
	})
})
