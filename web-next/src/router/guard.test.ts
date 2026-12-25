import {describe, expect, it} from 'vitest'
import {afterSession, beforeSession, type Going, withServer, withSession} from '@/router/guard'

function going(fullPath: string, extra: Partial<Going> = {}): Going {
	const url = new URL(fullPath, 'https://cria.example.com')
	return {
		path: url.pathname,
		fullPath,
		hash: url.hash,
		query: Object.fromEntries(url.searchParams),
		meta: {},
		...extra,
	}
}

describe('beforeSession', () => {
	it('lets this app\'s addresses through', () => {
		expect(beforeSession(going('/today'))).toEqual({go: 'on'})
		expect(beforeSession(going('/login?next=/today', {name: 'login'}))).toEqual({go: 'on'})
	})

	it('hands the classic app what is still its own', () => {
		expect(beforeSession(going('/projects/12'))).toEqual({go: 'away', address: '/classic/projects/12'})
		expect(beforeSession(going('/#accountDeletionConfirm=tok'))).toEqual({go: 'away', address: '/classic/#accountDeletionConfirm=tok'})
	})

	it('takes a password-reset link to its page, token after the #', () => {
		expect(beforeSession(going('/#userPasswordReset=tok'))).toEqual({go: 'to', to: {name: 'reset-password', hash: '#userPasswordReset=tok'}})
		expect(beforeSession(going('/?userPasswordReset=a%2Bb'))).toEqual({go: 'to', to: {name: 'reset-password', hash: '#userPasswordReset=a%2Bb'}})
		expect(beforeSession(going('/projects/12#userPasswordReset=tok'))).toEqual({go: 'to', to: {name: 'reset-password', hash: '#userPasswordReset=tok'}})
	})

	it('takes an email-confirmation link to its page', () => {
		expect(beforeSession(going('/#userEmailConfirm=tok'))).toEqual({go: 'to', to: {name: 'confirm-email', hash: '#userEmailConfirm=tok'}})
	})

	it('leaves a link alone once it is on its page', () => {
		expect(beforeSession(going('/password-reset#userPasswordReset=tok', {name: 'reset-password'}))).toEqual({go: 'on'})
		expect(beforeSession(going('/confirm-email#userEmailConfirm=tok', {name: 'confirm-email'}))).toEqual({go: 'on'})
	})
})

describe('withSession', () => {
	it('asks someone signed out to sign in, and remembers where they were going', () => {
		expect(withSession(going('/calendar?week=2'), false)).toEqual({go: 'to', to: {name: 'login', query: {next: '/calendar?week=2'}}})
		expect(withSession(going('/'), false)).toEqual({go: 'to', to: {name: 'login', query: {}}})
	})

	it('lets anyone onto the open pages', () => {
		expect(withSession(going('/login', {name: 'login', meta: {public: true}}), false)).toEqual({go: 'on'})
		expect(withSession(going('/password-reset', {name: 'reset-password', meta: {public: true}}), true)).toEqual({go: 'on'})
	})

	it('lets someone signed in through', () => {
		expect(withSession(going('/calendar'), true)).toEqual({go: 'on'})
	})

	it('sends someone signed in on from the sign-in pages, but never off this site', () => {
		expect(withSession(going('/login?next=/calendar', {name: 'login', meta: {public: true}}), true)).toEqual({go: 'to', to: '/calendar'})
		expect(withSession(going('/login?next=//example.com', {name: 'login', meta: {public: true}}), true)).toEqual({go: 'to', to: '/'})
		expect(withSession(going('/register', {name: 'register', meta: {public: true}}), true)).toEqual({go: 'to', to: '/'})
	})
})

describe('afterSession', () => {
	it('shows the sign-in page, which says so, after a sign-out here', () => {
		expect(afterSession(going('/today'), 'signed-out', '')).toEqual({go: 'to', to: {name: 'login', query: {notice: 'signed-out'}}})
	})

	it('says why on the sign-in page after a new password or two-factor codes, and leads back', () => {
		expect(afterSession(going('/settings'), 'password-set', '')).toEqual({go: 'to', to: {name: 'login', query: {next: '/settings', notice: 'password-set'}}})
		expect(afterSession(going('/settings'), 'codes-on', '')).toEqual({go: 'to', to: {name: 'login', query: {next: '/settings', notice: 'codes-on'}}})
	})

	it('goes to the OpenID provider first when it has a session to end', () => {
		expect(afterSession(going('/today'), 'signed-out', 'https://id.example.com/end?id_token_hint=abc'))
			.toEqual({go: 'away', address: 'https://id.example.com/end?id_token_hint=abc'})
	})

	it('leads back to the open page when the session ended in another way', () => {
		expect(afterSession(going('/lists/4?done=1'), 'ended', '')).toEqual({go: 'to', to: {name: 'login', query: {next: '/lists/4?done=1'}}})
		// The provider's address is only for a sign-out here.
		expect(afterSession(going('/today'), 'ended', 'https://id.example.com/end')).toEqual({go: 'to', to: {name: 'login', query: {next: '/today'}}})
	})

	it('leaves the open pages alone', () => {
		expect(afterSession(going('/login', {name: 'login', meta: {public: true}}), 'ended', '')).toEqual({go: 'on'})
	})
})

describe('withServer', () => {
	it('asks which server first, in an app that has none', () => {
		expect(withServer(going('/today'), '')).toEqual({go: 'to', to: {name: 'server'}})
		expect(withServer(going('/login', {name: 'login', meta: {public: true}}), '')).toEqual({go: 'to', to: {name: 'server'}})
		expect(withServer(going('/server', {name: 'server', meta: {public: true}}), '')).toEqual({go: 'on'})
	})

	it('lets everything through once the app has one', () => {
		expect(withServer(going('/today'), 'https://cria.example.com')).toEqual({go: 'on'})
		expect(withServer(going('/server', {name: 'server', meta: {public: true}}), 'https://cria.example.com')).toEqual({go: 'on'})
	})
})
