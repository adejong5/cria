/**
 * Where the API is: the public URL the server put into index.html, or this
 * page's own origin when it left that empty. Always without a slash at the end.
 */
export function apiOrigin(injected: string | undefined, pageOrigin: string): string {
	const url = (injected ?? '').trim().replace(/\/+$/, '')
	return url === '' ? pageOrigin : url
}

/** The base URL of the /api/v2 routes. */
export function apiBaseUrl(injected: string | undefined = window.API_URL, pageOrigin: string = window.location.origin): string {
	return apiOrigin(injected, pageOrigin) + '/api/v2'
}
