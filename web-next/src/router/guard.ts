import type {RouteLocationRaw} from 'vue-router'
import {safeNext} from '@/auth/next'
import {findLinkToken} from '@/auth/linkTokens'
import {classicAddress} from '@/router/classic'

/** What the guard looks at of the address someone is going to. */
export interface Going {
	name?: unknown
	path: string
	fullPath: string
	hash: string
	query: object
	meta: object
}

export type Verdict =
	| {go: 'on'}
	/** A page of this app instead. */
	| {go: 'to', to: RouteLocationRaw}
	/** A page of the classic app: a real page load. */
	| {go: 'classic', address: string}

function search(going: Going): string {
	const at = going.fullPath.indexOf('?')
	return at < 0 ? '' : going.fullPath.slice(at).split('#')[0] ?? ''
}

/**
 * Where a link from an email leads: such links carry a one-time token and
 * point at the server's address, whatever page that is. The token goes
 * along after the #, where the page takes it out of the address bar.
 */
function forLinkToken(going: Going): RouteLocationRaw | null {
	for (const [token, name] of [['userPasswordReset', 'reset-password'], ['userEmailConfirm', 'confirm-email']] as const) {
		const found = findLinkToken(token, search(going), going.hash)
		if (found !== '' && going.name !== name) {
			return {name, hash: '#' + new URLSearchParams({[token]: found}).toString()}
		}
	}
	return null
}

/** Decides where a navigation ends, before anyone's sign-in is looked at. */
export function beforeSession(going: Going): Verdict {
	const link = forLinkToken(going)
	if (link !== null) {
		return {go: 'to', to: link}
	}
	const classic = classicAddress(going.path, going.fullPath)
	return classic === null ? {go: 'on'} : {go: 'classic', address: classic}
}

/** Decides where a navigation ends, knowing whether someone is signed in. */
export function withSession(going: Going, signedIn: boolean): Verdict {
	const open = (going.meta as {public?: unknown}).public === true
	if (!signedIn && !open) {
		const next = safeNext(going.fullPath)
		return {go: 'to', to: {name: 'login', query: next === '/' ? {} : {next}}}
	}
	// Signed in already: no need to do it again.
	if (signedIn && (going.name === 'login' || going.name === 'register')) {
		return {go: 'to', to: safeNext((going.query as {next?: unknown}).next)}
	}
	return {go: 'on'}
}
