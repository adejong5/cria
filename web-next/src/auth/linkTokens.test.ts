import {describe, expect, it, vi} from 'vitest'
import {createRouter, createWebHistory} from 'vue-router'
import {findLinkToken, searchOf, takeLinkToken} from '@/auth/linkTokens'

describe('findLinkToken', () => {
	it('reads a token after the #, or from the query of an older email', () => {
		expect(findLinkToken('userPasswordReset', '', '#userPasswordReset=tok')).toBe('tok')
		expect(findLinkToken('userPasswordReset', '?userPasswordReset=old', '')).toBe('old')
		expect(findLinkToken('userPasswordReset', '?userPasswordReset=old', '#userPasswordReset=new')).toBe('new')
		expect(findLinkToken('userEmailConfirm', '?a=1', '#b=2')).toBe('')
	})
})

describe('searchOf', () => {
	it('is the part from the ? to the #', () => {
		expect(searchOf('/password-reset?userPasswordReset=t&a=1#top')).toBe('?userPasswordReset=t&a=1')
		expect(searchOf('/today')).toBe('')
	})

	it('takes a ? after the # for part of what follows the #', () => {
		expect(searchOf('/a#x?userPasswordReset=t')).toBe('')
		expect(searchOf('/a?b=1#x?userPasswordReset=t')).toBe('?b=1')
	})
})

describe('takeLinkToken', () => {
	const page = {render: () => null}

	it('hands the token over once, takes it out of the address, and keeps it out of the history', async () => {
		const router = createRouter({
			history: createWebHistory(),
			routes: [{path: '/password-reset', component: page}, {path: '/login', component: page}],
		})
		await router.push('/password-reset?keep=1#userPasswordReset=tok')

		expect(takeLinkToken('userPasswordReset', router.currentRoute.value, router)).toBe('tok')
		await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/password-reset?keep=1'))
		expect(window.location.pathname + window.location.search + window.location.hash).toBe('/password-reset?keep=1')
		expect(takeLinkToken('userPasswordReset', router.currentRoute.value, router)).toBe('')

		// The router writes the address of the page it leaves into the
		// history: the token must not come back with it.
		await router.push('/login')
		expect(JSON.stringify(window.history.state)).toContain('/password-reset?keep=1')
		expect(JSON.stringify(window.history.state)).not.toContain('tok')
	})

	it('takes a token from the query of an older email too', async () => {
		const router = createRouter({history: createWebHistory(), routes: [{path: '/confirm-email', component: page}]})
		await router.push('/confirm-email?userEmailConfirm=old&keep=1#part')

		expect(takeLinkToken('userEmailConfirm', router.currentRoute.value, router)).toBe('old')
		await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/confirm-email?keep=1#part'))
	})
})
