import type {Provider} from '@/client/generated/types.gen'

/**
 * Signing in at an OpenID Connect provider: this app sends the browser
 * there, and the provider sends it back to /auth/openid/<key> with a code.
 */
const STATE_KEY = 'cria.openid.state'
const NEXT_KEY = 'cria.openid.next'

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
