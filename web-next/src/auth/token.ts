/**
 * The session token: a short-lived JWT, kept where the classic app keeps
 * its own, so that the two apps on this site share one sign-in.
 */
export const TOKEN_KEY = 'token'

/**
 * The classic app takes this lock around its refresh too. The server swaps
 * the refresh cookie on every use, so only one tab of either app, or the
 * service worker, may ask at a time; the tabs take the token that one stored.
 */
export const REFRESH_LOCK = 'vikunja-token-refresh'

/** A token is replaced this long before it stops working, in seconds. */
export const REFRESH_MARGIN = 30

/** What the server puts in a token for a signed-in user (not a link share). */
const USER_TOKEN = 1

export interface TokenFacts {
	userId: number
	/** When it stops working, in seconds since 1970. */
	expires: number
	/** The sign-in it belongs to, as the list of signed-in devices names it. */
	sessionId?: string
}

/** Reads a token without checking it: the server does that. Null if it isn't a user's token. */
export function readToken(token: string | null): TokenFacts | null {
	const part = token?.split('.')[1]
	if (!part) {
		return null
	}
	try {
		const bytes = Uint8Array.from(atob(part.replace(/-/g, '+').replace(/_/g, '/')), char => char.charCodeAt(0))
		const claims: unknown = JSON.parse(new TextDecoder().decode(bytes))
		if (typeof claims !== 'object' || claims === null) {
			return null
		}
		const {type, id, exp, sid} = claims as Record<string, unknown>
		if (type !== USER_TOKEN || typeof id !== 'number' || typeof exp !== 'number') {
			return null
		}
		return {userId: id, expires: exp, ...(typeof sid === 'string' && sid !== '' ? {sessionId: sid} : {})}
	} catch {
		return null
	}
}

/** Whether a token still works `margin` seconds from now. */
export function isFresh(token: string | null, margin = 0, now = Date.now()): boolean {
	const facts = readToken(token)
	return facts !== null && facts.expires - margin > now / 1000
}

export function storedToken(): string | null {
	try {
		return localStorage.getItem(TOKEN_KEY)
	} catch {
		return null
	}
}

export function storeToken(token: string | null): void {
	try {
		if (token === null) {
			localStorage.removeItem(TOKEN_KEY)
		} else {
			localStorage.setItem(TOKEN_KEY, token)
		}
	} catch {
		// Storage is off: the session lasts as long as the page.
	}
}
