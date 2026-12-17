/**
 * Where to go after signing in: the page that was asked for, when it is a
 * page of this site. Anything else (another site, a sign-in page) is the
 * start page.
 */
export function safeNext(next: unknown): string {
	if (typeof next !== 'string' || !next.startsWith('/') || next.startsWith('//') || next.includes('\\')) {
		return '/'
	}
	// Control characters, which a browser may drop while reading an address.
	// eslint-disable-next-line no-control-regex
	if (/[\u0000-\u001f]/.test(next)) {
		return '/'
	}
	const path = next.split(/[?#]/)[0] ?? '/'
	if (['/login', '/register', '/password-reset', '/get-password-reset', '/confirm-email'].includes(path) || path.startsWith('/auth/')) {
		return '/'
	}
	return next
}

/** The same, as the `next` of a link between the sign-in pages: nothing when it is the start page. */
export function nextQuery(next: unknown): {next?: string} {
	const safe = safeNext(next)
	return safe === '/' ? {} : {next: safe}
}

/**
 * An address the server names for the browser to go to, at another site:
 * taken only when it is a web address, never a script or anything else.
 */
export function webAddress(value: unknown): string {
	if (typeof value !== 'string' || value === '') {
		return ''
	}
	try {
		return ['https:', 'http:'].includes(new URL(value).protocol) ? value : ''
	} catch {
		return ''
	}
}
