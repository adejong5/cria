import {knownOrigin} from '@/app/server'

/**
 * Where the API is: the public URL the server put into index.html (in the
 * Android app: the server the person gave), or this page's own origin when
 * that is empty. Always without a slash at the end.
 */
export function apiOrigin(injected: string | undefined, pageOrigin: string): string {
	const url = (injected ?? '').trim().replace(/\/+$/, '')
	return url === '' ? pageOrigin : url
}

/** The base URL of the /api/v2 routes. */
export function apiBaseUrl(injected: string | undefined = knownOrigin(), pageOrigin: string = window.location.origin): string {
	return apiOrigin(injected, pageOrigin) + '/api/v2'
}
