import type {LocationQuery, RouteLocationRaw, RouteMeta} from 'vue-router'
import {nextQuery, safeNext} from '@/auth/next'
import type {Ending} from '@/auth/session'
import {findLinkToken, searchOf} from '@/auth/linkTokens'
import {classicAddress} from '@/router/classic'

/** What the guard looks at of the address someone is going to. */
export interface Going {
	name?: unknown
	path: string
	fullPath: string
	hash: string
	query: LocationQuery
	meta: RouteMeta
}

export type Verdict =
	| {go: 'on'}
	/** A page of this app instead. */
	| {go: 'to', to: RouteLocationRaw}
	/** A page of the classic app, or of another site: a real page load. */
	| {go: 'away', address: string}

/**
 * Where a link from an email leads: such links carry a one-time token and
 * point at the server's address, whatever page that is. The token goes
 * along after the #, where the page takes it out of the address bar.
 */
function forLinkToken(going: Going): RouteLocationRaw | null {
	for (const [token, name] of [['userPasswordReset', 'reset-password'], ['userEmailConfirm', 'confirm-email']] as const) {
		const found = findLinkToken(token, searchOf(going.fullPath), going.hash)
		if (found !== '' && going.name !== name) {
			return {name, hash: '#' + new URLSearchParams({[token]: found}).toString()}
		}
	}
	return null
}

/**
 * In the Android app: before anything else, the app has to know its server.
 * `server` is the one it has, empty for none.
 */
export function withServer(going: Going, server: string): Verdict {
	return server === '' && going.name !== 'server' ? {go: 'to', to: {name: 'server'}} : {go: 'on'}
}

/** Decides where a navigation ends, before anyone's sign-in is looked at. */
export function beforeSession(going: Going): Verdict {
	const link = forLinkToken(going)
	if (link !== null) {
		return {go: 'to', to: link}
	}
	const classic = classicAddress(going.path, going.fullPath)
	return classic === null ? {go: 'on'} : {go: 'away', address: classic}
}

/** Decides where a navigation ends, knowing whether someone is signed in. */
export function withSession(going: Going, signedIn: boolean): Verdict {
	const open = going.meta.public === true
	if (!signedIn && !open) {
		return {go: 'to', to: {name: 'login', query: nextQuery(going.fullPath)}}
	}
	// Signed in already: no need to do it again.
	if (signedIn && (going.name === 'login' || going.name === 'register')) {
		return {go: 'to', to: safeNext(going.query.next)}
	}
	return {go: 'on'}
}

/**
 * Decides where the end of a session leads, for the screen that is open.
 * After a sign-out here: to the OpenID provider when it has a session of its
 * own to end (it sends the browser back), or else to the sign-in page, which
 * says so. After any other end, in another tab or because the server no
 * longer takes the session: to the sign-in page, and from there back.
 */
export function afterSession(at: Going, how: Ending | null, providerSignOut: string): Verdict {
	if (at.meta.public === true) {
		return {go: 'on'}
	}
	if (how === 'signed-out') {
		return providerSignOut !== ''
			? {go: 'away', address: providerSignOut}
			: {go: 'to', to: {name: 'login', query: {notice: 'signed-out'}}}
	}
	if (how === 'password-set' || how === 'codes-on') {
		// Their own doing: the sign-in page says what to do next, and leads back.
		return {go: 'to', to: {name: 'login', query: {...nextQuery(at.fullPath), notice: how}}}
	}
	return withSession(at, false)
}
