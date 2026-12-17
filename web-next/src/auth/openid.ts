import type {Provider} from '@/client/generated/types.gen'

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

/** The provider's sign-in address for a new attempt, which is remembered by its `state`. */
export function beginOpenId(provider: Provider, next: string, storage: Storage = sessionStorage): string {
	const state = randomState()
	storage.setItem(STATE_KEY, state)
	storage.setItem(NEXT_KEY, next)
	const url = new URL(provider.auth_url ?? '')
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
