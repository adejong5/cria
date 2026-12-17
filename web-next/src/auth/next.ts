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
