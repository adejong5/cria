/**
 * An app asks to be signed in: the Android app, or a program on the
 * person's own computer. It opens this site in a browser with what it asks
 * for in the address (OAuth 2.0, authorization code with PKCE); the person
 * signs in here, by whatever way this server offers, and agrees; the
 * browser then goes back to the app with a code that only that app can
 * turn into a sign-in.
 */

/** What an app asks for, read from the address it opened. */
export interface AppRequest {
	clientId: string
	/** Where the app waits for the answer. */
	redirectUri: string
	state: string
	codeChallenge: string
	/** Who asks, as far as the address it waits at tells. */
	asker: 'app' | 'program'
}

type Query = Record<string, unknown>

function one(query: Query, name: string): string {
	const value = query[name]
	return typeof value === 'string' ? value : ''
}

/**
 * Who waits at an address, or null when it is none the server sends a code
 * to: an app, at a link of its own that starts with `vikunja-`, or a
 * program on this computer, at a plain http address of the computer itself.
 * The server checks the same (ValidateRedirectURI); here it decides what
 * the person is told, and that nothing is sent anywhere else.
 */
export function askerAt(redirectUri: string): 'app' | 'program' | null {
	let address: URL
	try {
		address = new URL(redirectUri)
	} catch {
		return null
	}
	if (address.protocol.startsWith('vikunja-')) {
		return 'app'
	}
	if (address.protocol !== 'http:') {
		return null
	}
	const host = address.hostname.toLowerCase()
	return host === 'localhost' || host === '[::1]' || /^127(?:\.\d{1,3}){3}$/.test(host) ? 'program' : null
}

/**
 * Reads what the app asks for. What comes back is the request, or what is
 * wrong with it, in words for the person: an address like this is made by
 * an app, so there is nothing they could set right themselves.
 */
export function readAppRequest(query: Query): AppRequest | string {
	const missing = ['response_type', 'client_id', 'redirect_uri', 'code_challenge', 'code_challenge_method'].filter(name => one(query, name) === '')
	if (missing.length > 0) {
		return 'This link is not complete. Start again from the app.'
	}
	if (one(query, 'response_type') !== 'code' || one(query, 'code_challenge_method') !== 'S256') {
		return 'The app asks for a kind of sign-in that Cria doesn\'t have. It may need an update.'
	}
	const redirectUri = one(query, 'redirect_uri')
	const asker = askerAt(redirectUri)
	if (asker === null) {
		return 'This link leads back to somewhere that is neither an app nor this device. Nothing was signed in.'
	}
	return {
		clientId: one(query, 'client_id'),
		redirectUri,
		state: one(query, 'state'),
		codeChallenge: one(query, 'code_challenge'),
		asker,
	}
}

/** The address that takes an answer back to the app: its own, with the answer added. */
export function backToApp(request: AppRequest, answer: {code: string} | {error: 'access_denied'}): string {
	const address = new URL(request.redirectUri)
	for (const [name, value] of Object.entries(answer)) {
		address.searchParams.set(name, value)
	}
	if (request.state !== '') {
		address.searchParams.set('state', request.state)
	}
	return address.toString()
}
