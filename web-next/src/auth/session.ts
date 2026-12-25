import {computed, readonly, ref} from 'vue'
import {authLogin, authLogout, authOpenidCallback, authRefreshToken, userShow} from '@/client/generated/sdk.gen'
import type {UserGeneralSettings, UserInfoBody} from '@/client/generated/types.gen'
import {ApiProblem} from '@/client/problem'
import {webAddress} from '@/auth/webAddress'
import {isFresh, readToken, REFRESH_LOCK, REFRESH_MARGIN, storedToken, storeToken, TOKEN_KEY} from '@/auth/token'

/** The server's code for "confirm your email address before you sign in". */
export const CODE_EMAIL_NOT_CONFIRMED = 1012

/**
 * The server's code for "this account needs a code from its authenticator
 * app". It answers the same to no code and to a wrong one.
 */
export const CODE_NEEDED = 1017

type Status = 'unknown' | 'in' | 'out'

const status = ref<Status>('unknown')
const user = ref<UserInfoBody | null>(null)
const userFailed = ref(false)
let token: string | null = null
let refreshing: Promise<string | null> | null = null
/** Goes up with every sign-out, so that a refresh under way doesn't sign back in. */
let epoch = 0

/**
 * How a session ended: by signing out here, by itself (it ran out, it was
 * ended elsewhere), or because the person did something here that ends
 * every sign-in of theirs (a new password, two-factor codes turned on).
 */
export type Ending = 'signed-out' | 'ended' | 'password-set' | 'codes-on'
const ending = ref<Ending | null>(null)
/**
 * Where the OpenID provider ends its own session, after a sign-out here of
 * someone who signed in there. Without that step, its button on the sign-in
 * page would sign the same person straight back in.
 */
const providerSignOut = ref('')

/**
 * Takes a token as this tab's own, wherever it is from: a sign-in or a
 * refresh here, which is stored for the other tabs, or one that another tab
 * or the classic app stored (`theirs`). The promise is the person's details
 * arriving, for those who wait for them.
 */
function adopt(next: string, theirs = false): Promise<void> {
	// Someone else than before, without a sign-out in between.
	const before = readToken(token)?.userId
	const changed = before !== undefined && before !== readToken(next)?.userId
	token = next
	if (!theirs) {
		storeToken(next)
	}
	status.value = 'in'
	if (changed) {
		user.value = null
		personChanged()
	}
	const loading = user.value === null ? loadUser() : Promise.resolve()
	// Not waited for by most: the name just shows up later, or not.
	loading.catch(() => undefined)
	return loading
}

const listeners = new Set<() => void>()

/**
 * Calls `listener` whenever whoever is signed in is no longer the same
 * person: the session ended, here or in another tab, or someone else signed
 * in. What was loaded for the person before must not be shown after.
 */
export function onPersonChanged(listener: () => void): () => void {
	listeners.add(listener)
	return () => listeners.delete(listener)
}

function personChanged(): void {
	for (const listener of listeners) {
		listener()
	}
}

/**
 * Ends the session here. The stored token goes too when it is this tab's
 * own, or a user's that has run out. It stays when it is a newer one that
 * another tab or the classic app has just stored (this tab follows it, see
 * followOtherTabs), unless this is a sign-out. And it always stays when it
 * is no user's token at all: the classic app keeps a link share's under the
 * same key, and that is not this app's to take away.
 */
function drop(signingOut = false, how?: Ending): void {
	const stored = storedToken()
	const aUsers = readToken(stored) !== null
	if (stored === token || (aUsers && (signingOut || !isFresh(stored)))) {
		storeToken(null)
	}
	// Whether anyone was signed in: with nobody (a start without a session,
	// a sign-out while signed out), nothing ended and nobody's data is held.
	const held = token !== null || status.value === 'in'
	epoch++
	token = null
	user.value = null
	userFailed.value = false
	status.value = 'out'
	if (held) {
		ending.value = how ?? (signingOut ? 'signed-out' : 'ended')
		personChanged()
	}
}

async function askForToken(startedAt: number): Promise<string | null> {
	if (epoch !== startedAt) {
		return null
	}
	// Another tab, or the classic app, has got a new one already: before
	// this began, or while it waited for its turn.
	const stored = storedToken()
	if (stored !== token && isFresh(stored, REFRESH_MARGIN)) {
		return stored
	}
	const next = await renew()
	return epoch === startedAt ? next : null
}

/**
 * Asks the server to continue the session, for a new token: in a browser,
 * with the refresh cookie. Throws an ApiProblem when the server refuses.
 */
const renewByCookie = async (): Promise<string | null> => (await authRefreshToken()).data.token ?? null
let renew = renewByCookie

/**
 * Has the session be continued another way: the Android app has no cookie,
 * and keeps what continues its sign-in itself (app/signIn.ts). Set before
 * the session starts.
 */
export function renewWith(ask: () => Promise<string | null>): void {
	renew = ask
}

/** Swaps the refresh cookie for a new token. Null when there is no session to continue. */
function refresh(): Promise<string | null> {
	refreshing ??= (async () => {
		const startedAt = epoch
		try {
			const ask = () => askForToken(startedAt)
			const next = navigator.locks ? await navigator.locks.request(REFRESH_LOCK, ask) : await ask()
			if (next !== null && isFresh(next)) {
				void adopt(next)
				return next
			}
			if (epoch === startedAt) {
				drop()
			}
			return null
		} catch (error) {
			// Refused: the session is over. Anything else (the server is
			// away) leaves it as it is, to try again later.
			if (error instanceof ApiProblem && error.status >= 400 && error.status < 500 && error.status !== 429) {
				if (epoch === startedAt) {
					drop()
				}
				return null
			}
			throw error
		} finally {
			refreshing = null
		}
	})()
	return refreshing
}

/** The token for a request, renewed first when it is about to stop working. */
export async function tokenForRequest(): Promise<string | undefined> {
	if (status.value !== 'in') {
		return undefined
	}
	if (isFresh(token, REFRESH_MARGIN)) {
		return token ?? undefined
	}
	return await refresh() ?? undefined
}

/**
 * The server refused the token a request went out with: the session that
 * token belongs to is over. An answer that comes late, for a token from
 * before a newer sign-in here or in another tab, ends nothing.
 */
export function sessionRefused(sent: string | null): void {
	if (status.value === 'in' && sent === token) {
		drop()
	}
}

async function loadUser(): Promise<void> {
	const startedAt = epoch
	const who = readToken(token)?.userId
	// Still the same session, of the same person, as when it was asked.
	const still = () => epoch === startedAt && readToken(token)?.userId === who
	userFailed.value = false
	try {
		const {data} = await userShow()
		if (still()) {
			user.value = data
		}
	} catch (error) {
		if (still()) {
			userFailed.value = true
		}
		throw error
	}
}

/**
 * The person's settings as the server now has them, after they were saved
 * here: everything that reads them (the time zone, the first day of the
 * week, the name) follows at once. `who` is whose they are: the person
 * signed in when the save began.
 */
export function settingsSaved(who: number | undefined, change: (settings: UserGeneralSettings | undefined) => UserGeneralSettings): void {
	// Still the person who saved them: not whoever signed in while the save was under way.
	if (user.value !== null && who !== undefined && user.value.id === who) {
		const settings = change(user.value.settings)
		user.value = {...user.value, settings, name: settings.name ?? user.value.name}
	}
}

/** Who is signed in, once their details are known. */
export function currentUserId(): number | undefined {
	return user.value?.id
}

/** Asks who is signed in again, after something of theirs changed that the settings don't hold (the email address). */
export function reloadUser(): Promise<void> {
	return status.value === 'in' ? loadUser() : Promise.resolve()
}

/** The sign-in of this browser, as the list of signed-in devices names it. */
export function currentSessionId(): string | undefined {
	return readToken(token)?.sessionId
}

/**
 * The server ended every sign-in of the person, this one too (a new
 * password, two-factor codes turned on): this tab doesn't wait to be
 * refused to find out, and the sign-in page says why they are there.
 */
export function sessionEnded(how: 'password-set' | 'codes-on'): void {
	drop(false, how)
}

/**
 * Ends the session here without telling the server, and takes the stored
 * token away whoever's it is. For the Android app when it turns to another
 * server: a token of the one before is not sent to the new one.
 */
export function forgetSession(): void {
	drop(true)
	storeToken(null)
}

/**
 * Asks who is signed in once more, after that couldn't be loaded. The
 * screens that need the person's settings offer it (PersonGate.vue).
 */
export function retryUser(): Promise<void> {
	return status.value === 'in' && user.value === null ? loadUser().catch(() => undefined) : Promise.resolve()
}

let starting: Promise<void> | null = null
let listening = false

/** Follows a sign-in or sign-out in another tab, or in the classic app. Added once. */
function followOtherTabs(): void {
	if (listening) {
		return
	}
	listening = true
	window.addEventListener('storage', event => {
		if (event.key !== TOKEN_KEY) {
			return
		}
		if (readToken(event.newValue) === null) {
			if (status.value === 'in') {
				drop()
			}
		} else if (event.newValue !== null && isFresh(event.newValue)) {
			void adopt(event.newValue, true)
		}
	})
}

/**
 * Finds out whether someone is signed in: from the stored token, or else by
 * asking the server to continue the session (the refresh cookie can't be
 * read from here). Once; later calls wait for the same answer.
 */
export function startSession(): Promise<void> {
	starting ??= (async () => {
		followOtherTabs()

		const stored = storedToken()
		if (stored !== null && isFresh(stored, REFRESH_MARGIN)) {
			void adopt(stored, true)
		} else {
			try {
				await refresh()
			} catch {
				// The server is away. With a token that still works for a
				// moment, stay in; otherwise there is nothing to show.
				if (stored !== null && isFresh(stored)) {
					void adopt(stored, true)
				}
			}
			if (status.value === 'unknown') {
				status.value = 'out'
			}
		}
	})()
	return starting
}

export interface Credentials {
	username: string
	password: string
	/** The code from the authenticator app, when the account has one. */
	code?: string
	/** Stay signed in on this device for longer. */
	long?: boolean
}

/** Signs in with a password. Throws an ApiProblem with CODE_NEEDED when a code is still to come. */
export async function signIn(credentials: Credentials): Promise<void> {
	const {data} = await authLogin({
		body: {
			username: credentials.username,
			password: credentials.password,
			totp_passcode: credentials.code || undefined,
			long_token: credentials.long ?? false,
		},
	})
	if (!data.token) {
		throw new Error('The server sent no token.')
	}
	await enter(data.token)
}

/**
 * Takes the token of a sign-in here, and waits for the person's details so
 * that their name is there with the first screen. When those don't come,
 * the sign-in still stands: the server gave a token. Unless the server
 * refused that token straight away, which ends the session again.
 *
 * Its own ways to sign in call it from here; the Android app, which signs
 * in through a browser, from app/signIn.ts.
 */
export async function enter(next: string): Promise<void> {
	await adopt(next).catch(() => undefined)
	if (status.value !== 'in') {
		throw new Error('The session ended as it began.')
	}
}

/** Finishes a sign-in at an OpenID provider with the code it sent back. */
export async function signInWithOpenId(provider: string, code: string, redirectUrl: string, totp?: string): Promise<void> {
	const {data} = await authOpenidCallback({
		path: {provider},
		body: {code, redirect_url: redirectUrl, totp_passcode: totp || undefined},
	})
	if (!data.token) {
		throw new Error('The server sent no token.')
	}
	await enter(data.token)
}

let leaving: Promise<void> | null = null

/**
 * Ends the session on the server and here. Here even when the server can't
 * be told. Asked twice, it happens once. Where the person goes next is the
 * router's business: it sees the session end, and how (`ending`), and where
 * the provider wants to be told (`providerSignOut`).
 */
export function signOut(): Promise<void> {
	// Cleared only once it is stored: a sign-out with nobody signed in is
	// over before this line has its value.
	leaving ??= leave().finally(() => {
		leaving = null
	})
	return leaving
}

async function leave(): Promise<void> {
	let provider = ''
	try {
		if (status.value === 'in') {
			const {data} = await authLogout()
			provider = webAddress(data.oidc_logout_url)
		}
	} catch {
		// The token runs out by itself.
	} finally {
		providerSignOut.value = provider
		drop(true)
	}
}

const signedIn = computed(() => status.value === 'in')
/** The name to show: the one they gave, or else the username. */
const name = computed(() => user.value?.name || user.value?.username || '')

export function useSession() {
	return {
		status: readonly(status),
		user: readonly(user),
		/** Signed in, but who it is couldn't be loaded: their name and settings are missing. */
		userFailed: readonly(userFailed),
		signedIn,
		/** How the last session here ended, once one has. */
		ending: readonly(ending),
		/** Where the OpenID provider ends its session after the last sign-out here, if it has to. */
		providerSignOut: readonly(providerSignOut),
		name,
	}
}

/** For tests: as before anyone was here. */
export function resetSession(): void {
	renew = renewByCookie
	epoch++
	token = null
	user.value = null
	userFailed.value = false
	status.value = 'unknown'
	ending.value = null
	providerSignOut.value = ''
	starting = null
	refreshing = null
	leaving = null
}
