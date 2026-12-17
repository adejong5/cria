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

const taken = new Map<LinkToken, string>()

/**
 * Takes a token out of the address bar and the history, where it would
 * stay readable, and hands it over. Asking again gives the same token, for
 * as long as the page lives.
 */
export function takeLinkToken(name: LinkToken): string {
	const found = findLinkToken(name, window.location.search, window.location.hash)
	if (found !== '') {
		taken.set(name, found)
		const url = new URL(window.location.href)
		url.searchParams.delete(name)
		const hash = new URLSearchParams(url.hash.replace(/^#/, ''))
		hash.delete(name)
		url.hash = hash.toString()
		window.history.replaceState(window.history.state, '', url)
	}
	return taken.get(name) ?? ''
}
