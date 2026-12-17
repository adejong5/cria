import type {RouteLocationNormalizedLoaded, Router} from 'vue-router'

/**
 * One-time tokens that links in emails carry: after the # (so that they
 * reach no server log), or in the query in older emails.
 */
export type LinkToken = 'userPasswordReset' | 'userEmailConfirm'

/** Reads a token from an address, without changing it. Empty when there is none. */
export function findLinkToken(name: LinkToken, search: string, hash: string): string {
	return new URLSearchParams(hash.replace(/^#/, '')).get(name)
		|| new URLSearchParams(search).get(name)
		|| ''
}

/** The part of an address from the ? to the #, the ? with it. */
export function searchOf(fullPath: string): string {
	// A ? after the # is part of what follows the #, not the start of a query.
	const beforeHash = fullPath.split('#')[0] ?? ''
	const at = beforeHash.indexOf('?')
	return at < 0 ? '' : beforeHash.slice(at)
}

/**
 * Hands over the token in the address of the page that is open, and takes
 * it out of the address bar and the history, where it would stay readable.
 * Through the router: it keeps its own record of the address with the
 * history entry, and would write the token back from it with the next
 * navigation. The page keeps the token for as long as it needs it; asked
 * again, there is none.
 */
export function takeLinkToken(name: LinkToken, route: RouteLocationNormalizedLoaded, router: Router): string {
	const found = findLinkToken(name, searchOf(route.fullPath), route.hash)
	if (found !== '') {
		const query = {...route.query}
		delete query[name]
		// The hash is rewritten only when the token is in it: any other
		// hash stays as it was written.
		let hash = route.hash
		const inHash = new URLSearchParams(hash.replace(/^#/, ''))
		if (inHash.has(name)) {
			inHash.delete(name)
			const rest = inHash.toString()
			hash = rest === '' ? '' : '#' + rest
		}
		void router.replace({path: route.path, query, hash})
	}
	return found
}
