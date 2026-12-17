import {describe, expect, it} from 'vitest'
import {classicAddress, classicScreen} from '@/router/classic'

describe('classicAddress', () => {
	it('hands over what this app has no screen for yet', () => {
		expect(classicAddress('/tasks/12', '/tasks/12')).toBe('/classic/tasks/12')
		expect(classicAddress('/user/settings', '/user/settings?tab=general')).toBe('/classic/user/settings?tab=general')
		expect(classicAddress('/share/abc/auth', '/share/abc/auth#x')).toBe('/classic/share/abc/auth#x')
	})

	it('hands over the email link that is still the classic app\'s, with its token', () => {
		expect(classicAddress('/', '/#accountDeletionConfirm=tok')).toBe('/classic/#accountDeletionConfirm=tok')
		expect(classicAddress('/today', '/today?a=1&accountDeletionConfirm=tok')).toBe('/classic/today?a=1&accountDeletionConfirm=tok')
	})

	it('keeps signing in, and the email links for it, here', () => {
		expect(classicAddress('/login', '/login')).toBeNull()
		expect(classicAddress('/auth/openid/example', '/auth/openid/example?code=abc&state=def')).toBeNull()
		expect(classicAddress('/', '/?userPasswordReset=tok')).toBeNull()
		expect(classicAddress('/', '/#userEmailConfirm=tok')).toBeNull()
	})

	it('keeps this app\'s own addresses', () => {
		expect(classicAddress('/', '/')).toBeNull()
		expect(classicAddress('/today', '/today')).toBeNull()
		expect(classicAddress('/lists', '/lists?sort=due')).toBeNull()
		expect(classicAddress('/about', '/about')).toBeNull()
	})

	it('goes by whole parts of the path', () => {
		expect(classicAddress('/username', '/username')).toBeNull()
		expect(classicAddress('/tasksoon', '/tasksoon')).toBeNull()
		expect(classicAddress('/today', '/today?note=accountDeletionConfirm')).toBeNull()
	})

	it('never leaves this site', () => {
		for (const [path, fullPath] of [
			['//example.com/tasks', '//example.com/tasks'],
			['/tasks//example.com', '/tasks//example.com'],
			['/tasks/1', '/tasks/1?next=https://example.com'],
		] as const) {
			const address = classicAddress(path, fullPath)
			if (address !== null) {
				expect(new URL(address, 'https://cria.example.com').origin).toBe('https://cria.example.com')
				expect(address.startsWith('/classic/')).toBe(true)
			}
		}
		expect(classicAddress('tasks/1', 'tasks/1')).toBeNull()
		expect(classicAddress('/tasks/1', 'https://example.com/tasks/1')).toBeNull()
	})
})

describe('classicScreen', () => {
	it('knows the screens that have a counterpart', () => {
		expect(classicScreen('upcoming')).toBe('/classic/tasks/by/upcoming')
		expect(classicScreen('lists')).toBe('/classic/projects')
		expect(classicScreen('today')).toBe('/classic/')
		expect(classicScreen(undefined)).toBe('/classic/')
	})
})
