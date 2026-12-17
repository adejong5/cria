import {describe, expect, it} from 'vitest'
import {findLinkToken, takeLinkToken} from '@/auth/linkTokens'

describe('findLinkToken', () => {
	it('reads a token after the #, or from the query of an older email', () => {
		expect(findLinkToken('userPasswordReset', '', '#userPasswordReset=tok')).toBe('tok')
		expect(findLinkToken('userPasswordReset', '?userPasswordReset=old', '')).toBe('old')
		expect(findLinkToken('userPasswordReset', '?userPasswordReset=old', '#userPasswordReset=new')).toBe('new')
		expect(findLinkToken('userEmailConfirm', '?a=1', '#b=2')).toBe('')
	})
})

describe('takeLinkToken', () => {
	it('takes the token out of the address bar, keeps the rest, and still knows it', () => {
		window.history.replaceState(null, '', '/password-reset?keep=1#userPasswordReset=tok')
		expect(takeLinkToken('userPasswordReset')).toBe('tok')
		expect(window.location.pathname + window.location.search + window.location.hash).toBe('/password-reset?keep=1')
		expect(takeLinkToken('userPasswordReset')).toBe('tok')
	})
})
