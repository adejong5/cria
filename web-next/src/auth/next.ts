import {createRouterMatcher, type RouterMatcher} from 'vue-router'
import {routes} from '@/router/routes'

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
	return isPublic(next.split(/[?#]/)[0] ?? '/') ? '/' : next
}

let screens: RouterMatcher | undefined

/**
 * Whether an address is one of the pages for signing in. The routes say
 * so, read the way the router reads an address: whatever its case, with
 * or without a slash at its end, written out or percent-encoded.
 */
function isPublic(path: string): boolean {
	screens ??= createRouterMatcher(routes, {})
	try {
		const at = screens.resolve({path: decodeURI(path)}, {path: '/', name: undefined, params: {}, matched: [], meta: {}})
		return at.matched.some(screen => screen.meta.public === true)
	} catch {
		// Not an address the router can read: not one to go to.
		return true
	}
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
