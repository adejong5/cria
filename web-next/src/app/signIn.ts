import {oauthToken} from '@/client/generated/sdk.gen'
import {ApiProblem} from '@/client/problem'
import {enter, forgetSession, onPersonChanged, renewWith, useSession} from '@/auth/session'
import {onThisDevice, serverAddress} from '@/app/server'
import {keep, kept} from '@/app/storage'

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
	/** The page the person was on their way to. */
	next: string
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
	return onThisDevice(page) ? `${page.origin}/signed-in` : APP_LINK
}

/**
 * Begins a sign-in: the address of the server's page to open in a browser.
 * What the way back is checked against is kept until then, on the device,
 * with the page the person was on their way to (`next`): the app may be
 * closed while the browser is open.
 */
export async function beginSignIn(next = '/', server: string = serverAddress(), redirect: string = comesBackTo()): Promise<string> {
	const begun: Begun = {state: random(16), verifier: random(32), redirect, server, next}
	keep(BEGUN_KEY, JSON.stringify(begun))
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
		const was: unknown = JSON.parse(kept(BEGUN_KEY) ?? 'null')
		if (typeof was !== 'object' || was === null) {
			return null
		}
		const {state, verifier, redirect, server, next} = was as Record<string, unknown>
		return typeof state === 'string' && typeof verifier === 'string' && typeof redirect === 'string' && typeof server === 'string'
			? {state, verifier, redirect, server, next: typeof next === 'string' ? next : '/'}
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

/** A sign-in that worked, and the page the person was on their way to when it began. */
export interface SignedIn {
	next: string
}

/**
 * Finishes a sign-in with what the browser came back with. Throws an
 * ApiProblem when the server doesn't take the code.
 */
export async function finishSignIn(query: Record<string, unknown>): Promise<SignedIn | NotSignedIn> {
	const was = begun()
	const state = typeof query.state === 'string' ? query.state : ''
	const code = typeof query.code === 'string' ? query.code : ''
	// One answer for one sign-in: whatever this one is, the next has to begin anew.
	keep(BEGUN_KEY, null)
	if (was === null || state === '' || state !== was.state || was.server !== serverAddress()) {
		return 'not-ours'
	}
	if (code === '') {
		return query.error === 'access_denied' ? 'refused' : 'not-ours'
	}
	const {data} = await oauthToken({body: {
		grant_type: 'authorization_code',
		code,
		client_id: CLIENT_ID,
		redirect_uri: was.redirect,
		code_verifier: was.verifier,
	}})
	if (!data.access_token || !data.refresh_token) {
		throw new Error('The server sent no token.')
	}
	await keeper.began(was.server, data.refresh_token)
	await enter(data.access_token)
	return {next: was.next}
}

/**
 * Who keeps what continues the sign-in. In a browser the page does, on the
 * device (`onDevice`). In the Android app its native part does
 * (app/native.ts): a notification's buttons need it while no page is open,
 * and the server takes each such token once, so one place holds it.
 */
export interface Keeper {
	/** A sign-in began at the server, continued with this token. */
	began(server: string, refresh: string): Promise<void>
	/**
	 * A new token for the sign-in at the server. Null when nothing is kept
	 * for that server, or the server ended the sign-in. Throws when the
	 * server can't be asked: the sign-in stays as it is then.
	 */
	next(server: string): Promise<string | null>
	/** Nothing of a sign-in is kept any more. */
	forget(): void
}

/** What continues a sign-in, and the server it is a sign-in at: it is sent nowhere else. */
interface Kept {
	server: string
	token: string
}

function refreshKept(): Kept | null {
	try {
		const was: unknown = JSON.parse(kept(REFRESH_KEY) ?? 'null')
		if (typeof was !== 'object' || was === null) {
			return null
		}
		const {server, token} = was as Record<string, unknown>
		return typeof server === 'string' && typeof token === 'string' ? {server, token} : null
	} catch {
		return null
	}
}

/** Keeps it in the page's own storage, and swaps it for a new one each time it is used. */
const onDevice: Keeper = {
	began(server, refresh) {
		keep(REFRESH_KEY, JSON.stringify({server, token: refresh} satisfies Kept))
		return Promise.resolve()
	},
	async next(server) {
		const refresh = refreshKept()
		if (refresh === null || refresh.server !== server) {
			// Nothing, or a sign-in at another server: that one's is not this one's to see.
			keep(REFRESH_KEY, null)
			return null
		}
		let data: Awaited<ReturnType<typeof oauthToken>>['data']
		try {
			data = (await oauthToken({body: {grant_type: 'refresh_token', refresh_token: refresh.token}})).data
		} catch (error) {
			// Refused: it continues nothing any more, and is not kept.
			if (error instanceof ApiProblem && error.status >= 400 && error.status < 500 && error.status !== 429) {
				keep(REFRESH_KEY, null)
			}
			throw error
		}
		// The app turned to another server while this was on its way: what
		// came back is not kept for the new one.
		if (data.refresh_token && serverAddress() === server) {
			await onDevice.began(server, data.refresh_token)
		}
		return data.access_token ?? null
	},
	forget() {
		keep(REFRESH_KEY, null)
	},
}

let keeper = onDevice
/** While forgetSignIn ends the session: it has asked the keeper to forget already. */
let forgetting = false
/** Done once a sign-in an earlier version kept in the page has been handed to the keeper. */
let moved: Promise<void> = Promise.resolve()

/**
 * Continues the sign-in: a new token from whoever keeps what continues it.
 * Null when nothing is kept for the server the app has now, and, from a
 * keeper that says so (`Keeper.next`), when the server ended the sign-in.
 * Throws when the server can't be asked, and, from the page's own keeper,
 * an ApiProblem when the server refuses: the sign-in is over then.
 */
async function continueSignIn(): Promise<string | null> {
	const server = serverAddress()
	await moved
	const next = await keeper.next(server)
	// The app turned to another server while this was on its way.
	return serverAddress() === server ? next : null
}

/**
 * Forgets the sign-in on this device, without a word to the server: for
 * when the app turns to another server. Nothing of a sign-in at the one
 * before is kept, so that none of it is sent to the new one.
 */
export function forgetSignIn(): void {
	// Asked here, once, whether or not anyone is signed in: the session
	// says that it ended only when someone was.
	keeper.forget()
	keep(BEGUN_KEY, null)
	forgetting = true
	try {
		forgetSession()
	} finally {
		forgetting = false
	}
}

/**
 * Has the session work the app's way. Called once, before the app starts.
 * `keptBy` is who keeps what continues the sign-in, when the page itself
 * doesn't: the Android app's native part.
 */
export function setupAppSignIn(keptBy: Keeper = onDevice): void {
	keeper = keptBy
	moved = Promise.resolve()
	if (keptBy !== onDevice) {
		// Someone else keeps it: what an earlier build left in the page's
		// own storage would still continue a sign-in. It is handed over, so
		// that the person stays signed in, and is not left here either way.
		const left = refreshKept()
		if (left === null) {
			keep(REFRESH_KEY, null)
		} else {
			moved = keptBy.began(left.server, left.token)
				.catch((error: unknown) => console.error('The sign-in of an earlier version could not be moved', error))
				.finally(() => keep(REFRESH_KEY, null))
		}
	}
	renewWith(continueSignIn)
	const {signedIn} = useSession()
	// The session ended, here or on the server: what continued it is of no
	// use, and is not left on the device.
	onPersonChanged(() => {
		if (!signedIn.value && !forgetting) {
			keeper.forget()
		}
	})
}
