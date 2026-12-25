import {oauthToken} from '@/client/generated/sdk.gen'
import {ApiProblem} from '@/client/problem'
import {enter, onPersonChanged, renewWith, useSession} from '@/auth/session'
import {serverAddress} from '@/app/server'

/**
 * Signing in, in the Android app. The app is not a page of the server, so
 * the server's refresh cookie never reaches it. It signs in the way apps
 * do (OAuth 2.0, authorization code with PKCE):
 *
 *  1. It makes up a secret, and opens the server's own site in a browser
 *     with a hash of it (beginSignIn).
 *  2. The person signs in there, by whatever way the server offers, and
 *     agrees (the server's page: pages/auth/AppSignInPage.vue).
 *  3. The browser comes back to the app with a code. The app swaps the code
 *     and the secret for a token, and for a second one that gets it the
 *     next token (finishSignIn). That second one is kept on the device, and
 *     swapped for a new one each time it is used (continueSignIn).
 */

/** What the app calls itself to the server. */
export const CLIENT_ID = 'cria-app'

/** The app's own link: the browser opens the app with it. The scheme has to start with `vikunja-` for the server to send a code there. */
export const APP_LINK = 'vikunja-cria://signed-in'

const BEGUN_KEY = 'cria.signing-in'
const REFRESH_KEY = 'cria.refresh'

interface Begun {
	state: string
	verifier: string
	redirect: string
	server: string
}

function read(key: string): string | null {
	try {
		return localStorage.getItem(key)
	} catch {
		return null
	}
}

function write(key: string, value: string | null): void {
	try {
		if (value === null) {
			localStorage.removeItem(key)
		} else {
			localStorage.setItem(key, value)
		}
	} catch {
		// Without storage a sign-in lasts until the app is closed.
	}
}

function random(bytes: number): string {
	return base64Url(crypto.getRandomValues(new Uint8Array(bytes)))
}

function base64Url(bytes: Uint8Array): string {
	return btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

/**
 * Where the browser comes back to. In the app, the app's own link. Run in
 * a browser on the computer it is served from (for development and the
 * end-to-end tests), a page of this build: the server sends a code to a
 * plain http address of the computer itself, and to no other web address.
 */
export function comesBackTo(page: URL = new URL(window.location.href)): string {
	const local = page.protocol === 'http:' && (page.hostname === 'localhost' || page.hostname === '127.0.0.1')
	return local ? `${page.origin}/signed-in` : APP_LINK
}

/**
 * Begins a sign-in: the address of the server's page to open in a browser.
 * What the way back is checked against is kept until then, on the device:
 * the app may be closed while the browser is open.
 */
export async function beginSignIn(server: string = serverAddress(), redirect: string = comesBackTo()): Promise<string> {
	const begun: Begun = {state: random(16), verifier: random(32), redirect, server}
	write(BEGUN_KEY, JSON.stringify(begun))
	const challenge = base64Url(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(begun.verifier))))
	return `${server}/oauth/authorize?` + new URLSearchParams({
		response_type: 'code',
		client_id: CLIENT_ID,
		redirect_uri: redirect,
		state: begun.state,
		code_challenge: challenge,
		code_challenge_method: 'S256',
	}).toString()
}

function begun(): Begun | null {
	try {
		const kept: unknown = JSON.parse(read(BEGUN_KEY) ?? 'null')
		if (typeof kept !== 'object' || kept === null) {
			return null
		}
		const {state, verifier, redirect, server} = kept as Record<string, unknown>
		return typeof state === 'string' && typeof verifier === 'string' && typeof redirect === 'string' && typeof server === 'string'
			? {state, verifier, redirect, server}
			: null
	} catch {
		return null
	}
}

/** How a sign-in ended that didn't sign anyone in. */
export type NotSignedIn =
	/** The person said no on the server's page. */
	| 'refused'
	/** What came back belongs to no sign-in begun here, or to one for another server. */
	| 'not-ours'

/**
 * Finishes a sign-in with what the browser came back with. Throws an
 * ApiProblem when the server doesn't take the code.
 */
export async function finishSignIn(query: Record<string, unknown>): Promise<'in' | NotSignedIn> {
	const kept = begun()
	const state = typeof query.state === 'string' ? query.state : ''
	const code = typeof query.code === 'string' ? query.code : ''
	// One answer for one sign-in: whatever this one is, the next has to begin anew.
	write(BEGUN_KEY, null)
	if (kept === null || state === '' || state !== kept.state || kept.server !== serverAddress()) {
		return 'not-ours'
	}
	if (code === '') {
		return query.error === 'access_denied' ? 'refused' : 'not-ours'
	}
	const {data} = await oauthToken({body: {
		grant_type: 'authorization_code',
		code,
		client_id: CLIENT_ID,
		redirect_uri: kept.redirect,
		code_verifier: kept.verifier,
	}})
	if (!data.access_token || !data.refresh_token) {
		throw new Error('The server sent no token.')
	}
	write(REFRESH_KEY, data.refresh_token)
	await enter(data.access_token)
	return 'in'
}

/**
 * Continues the sign-in: swaps what the device keeps for a new token, and
 * for what continues it the next time. Null when the device keeps nothing.
 * Throws an ApiProblem when the server refuses: the sign-in is over then.
 */
async function continueSignIn(): Promise<string | null> {
	const kept = read(REFRESH_KEY)
	if (kept === null) {
		return null
	}
	let data: Awaited<ReturnType<typeof oauthToken>>['data']
	try {
		data = (await oauthToken({body: {grant_type: 'refresh_token', refresh_token: kept}})).data
	} catch (error) {
		// Refused: it continues nothing any more, and is not kept.
		if (error instanceof ApiProblem && error.status >= 400 && error.status < 500 && error.status !== 429) {
			write(REFRESH_KEY, null)
		}
		throw error
	}
	if (data.refresh_token) {
		write(REFRESH_KEY, data.refresh_token)
	}
	return data.access_token ?? null
}

/**
 * Has the session work the app's way. Called once, before the app starts.
 */
export function setupAppSignIn(): void {
	renewWith(continueSignIn)
	const {signedIn} = useSession()
	// The session ended, here or on the server: what continued it is of no
	// use, and is not left on the device.
	onPersonChanged(() => {
		if (!signedIn.value) {
			write(REFRESH_KEY, null)
		}
	})
}
