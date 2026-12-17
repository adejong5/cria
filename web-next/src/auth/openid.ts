import type {Provider} from '@/client/generated/types.gen'
import {ApiProblem, sayProblem} from '@/client/problem'
import {safeNext} from '@/auth/next'
import {webAddress} from '@/auth/webAddress'
import {CODE_NEEDED} from '@/auth/session'

/**
 * Signing in at an OpenID Connect provider: this app sends the browser
 * there, and the provider sends it back to /auth/openid/<key> with a code.
 */
const STATE_KEY = 'cria.openid.state'
const NEXT_KEY = 'cria.openid.next'
const TOTP_KEY = 'cria.openid.totp'

/** The address the provider sends the browser back to. It is registered there, so it never changes. */
export function redirectUrl(key: string, origin: string = window.location.origin): string {
	return `${origin}/auth/openid/${encodeURIComponent(key)}`
}

function randomState(): string {
	const bytes = crypto.getRandomValues(new Uint8Array(24))
	return Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
}

/**
 * The provider's sign-in address for a new attempt, which is remembered by
 * its `state`. Throws when the provider's address isn't a web address.
 * `totp` is the authenticator code to send along when the
 * browser comes back (see keepTotp). Every attempt starts clean: a code
 * kept for an earlier one, which was given up at the provider, is gone.
 */
export function beginOpenId(provider: Provider, next: string, totp = '', storage: Storage = sessionStorage): string {
	// Checked here, for every page that sends the browser there: only a web
	// address is one to go to, never a script or anything else.
	const address = webAddress(provider.auth_url)
	if (address === '') {
		throw new Error('The provider has no web address to sign in at.')
	}
	const state = randomState()
	storage.setItem(STATE_KEY, state)
	storage.setItem(NEXT_KEY, next)
	if (totp === '') {
		storage.removeItem(TOTP_KEY)
	} else {
		keepTotp(totp, storage)
	}
	const url = new URL(address)
	url.searchParams.set('client_id', provider.client_id ?? '')
	url.searchParams.set('redirect_uri', redirectUrl(provider.key ?? ''))
	url.searchParams.set('response_type', 'code')
	url.searchParams.set('scope', provider.scope || 'openid profile email')
	url.searchParams.set('state', state)
	return url.toString()
}

/**
 * Ends an attempt: whether the `state` that came back is the one this
 * browser sent out, and where to go afterwards. An attempt ends once: a
 * reload of the page it came back to doesn't pass again.
 */
export function endOpenId(state: unknown, storage: Storage = sessionStorage): {ours: boolean, next: string} {
	const sent = storage.getItem(STATE_KEY)
	const next = storage.getItem(NEXT_KEY) ?? '/'
	storage.removeItem(STATE_KEY)
	storage.removeItem(NEXT_KEY)
	return {ours: typeof state === 'string' && state !== '' && sent === state, next}
}

/**
 * The provider's code works once, and the server uses it up before it asks
 * for the authenticator code of an account with 2FA. So the authenticator
 * code is kept for this tab while the browser goes to the provider a second
 * time, and sent along with the code that comes back then.
 */
export function keepTotp(code: string, storage: Storage = sessionStorage): void {
	storage.setItem(TOTP_KEY, code)
}

/** The authenticator code kept for this round, once. */
export function takeTotp(storage: Storage = sessionStorage): string {
	const code = storage.getItem(TOTP_KEY) ?? ''
	storage.removeItem(TOTP_KEY)
	return code
}

/** What the provider sent the browser back with. */
export interface Return {
	provider: string
	/** The provider's code, empty when it sent none. */
	code: string
	/** The provider said no, or the person did there. */
	refused: boolean
	state: unknown
}

/** How a return from the provider ends. `next` is where the person was going. */
export type Outcome = {next: string} & (
	| {is: 'in'}
	/** The account has 2FA: ask for the authenticator code, then go to the provider again. */
	| {is: 'code', problem: string}
	| {is: 'failed', problem: string}
)

/**
 * Finishes the sign-in that the provider sent the browser back for. A
 * return this browser didn't ask for is refused, and each attempt ends
 * once. The authenticator code kept from the round before goes along.
 */
export async function finishOpenId(
	back: Return,
	signInWith: (provider: string, code: string, redirectUrl: string, totp?: string) => Promise<void>,
	storage: Storage = sessionStorage,
): Promise<Outcome> {
	const attempt = endOpenId(back.state, storage)
	const kept = takeTotp(storage)
	const next = safeNext(attempt.next)
	if (back.refused || back.code === '') {
		return {is: 'failed', next, problem: 'The sign-in was cancelled, or the provider refused it.'}
	}
	if (!attempt.ours) {
		// Not an answer to a question this browser asked: someone else's
		// link, or a page loaded twice.
		return {is: 'failed', next, problem: 'This sign-in wasn\'t started here, or it was already used. Start again.'}
	}
	try {
		await signInWith(back.provider, back.code, redirectUrl(back.provider), kept || undefined)
		return {is: 'in', next}
	} catch (error) {
		if (error instanceof ApiProblem && error.code === CODE_NEEDED) {
			// When a code was sent along and the server didn't take it
			// (mistyped, or run out while at the provider), say so.
			return {is: 'code', next, problem: kept ? sayProblem(error) : ''}
		}
		return {is: 'failed', next, problem: sayProblem(error, 'Signing in didn\'t work. Try again.')}
	}
}
