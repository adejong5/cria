import {beforeEach, describe, expect, it} from 'vitest'
import {backToApp, cameFromApp, LINKED_LINK, linkingPage, rememberFromApp} from '@/app/linking'
import {pageOf} from '@/app/shell'

beforeEach(() => sessionStorage.clear())

describe('linking a Google account from the app', () => {
	it('happens on the server\'s page, told where the person comes from', () => {
		expect(linkingPage('https://cria.example.com')).toBe('https://cria.example.com/settings/calendar?from=app')
	})

	it('is remembered by the server\'s page for the browser tab', () => {
		expect(cameFromApp()).toBe(false)
		rememberFromApp('elsewhere')
		rememberFromApp(undefined)
		expect(cameFromApp()).toBe(false)
		rememberFromApp('app')
		expect(cameFromApp()).toBe(true)
		// Google's consent screen lies in between: the address no longer says it.
		rememberFromApp(undefined)
		expect(cameFromApp()).toBe(true)
	})

	it('leads back by a link of the app\'s own, another each time', () => {
		expect(backToApp(1)).not.toBe(backToApp(2))
		expect(backToApp(1).startsWith(`${LINKED_LINK}?`)).toBe(true)
		expect(pageOf(backToApp(1))).toBe('/google-linked?at=1')
	})
})
