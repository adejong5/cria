import {computed, readonly, ref} from 'vue'
import {authLogin, authLogout, authOpenidCallback, authRefreshToken, userShow} from '@/client/generated/sdk.gen'
import type {UserInfoBody} from '@/client/generated/types.gen'
import {ApiProblem} from '@/client/problem'
import {isFresh, readToken, storedToken, storeToken, TOKEN_KEY} from '@/auth/token'

/** The server's code for "confirm your email address before you sign in". */
export const CODE_EMAIL_NOT_CONFIRMED = 1012

/** The server's code for "this account needs a code from its authenticator app". */
export const CODE_NEEDED = 1017

/** A token is replaced this long before it stops working, in seconds. */
const REFRESH_MARGIN = 30

/**
 * The classic app takes this lock around its refresh too. The server swaps
 * the refresh cookie on every use, so only one tab of either app may ask at
 * a time; the others take the token that one stored.
 */
const REFRESH_LOCK = 'vikunja-token-refresh'

type Status = 'unknown' | 'in' | 'out'

const status = ref<Status>('unknown')
const user = ref<UserInfoBody | null>(null)
let token: string | null = null
let refreshing: Promise<string | null> | null = null
/** Goes up with every sign-out, so that a refresh under way doesn't sign back in. */
let epoch = 0

function adopt(next: string): void {
	// Someone else than before, without a sign-out in between.
	const before = readToken(token)?.userId
	if (before !== undefined && before !== readToken(next)?.userId) {
		user.value = null
		personChanged()
	}
	token = next
	storeToken(next)
	status.value = 'in'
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
 * Ends the session here. The stored token goes too, unless it is a newer
 * one that another tab, or the classic app, has just stored: that one is
 * theirs, and this tab follows it (see startSession). A sign-out takes it
 * in any case.
 */
function drop(signingOut = false): void {
	const stored = storedToken()
	if (signingOut || stored === token || !isFresh(stored)) {
		storeToken(null)
	}
	epoch++
	token = null
	user.value = null
	status.value = 'out'
	personChanged()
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
	const {data} = await authRefreshToken()
	return epoch === startedAt ? data.token ?? null : null
}

/** Swaps the refresh cookie for a new token. Null when there is no session to continue. */
function refresh(): Promise<string | null> {
	refreshing ??= (async () => {
		const startedAt = epoch
		try {
			const ask = () => askForToken(startedAt)
			const next = navigator.locks ? await navigator.locks.request(REFRESH_LOCK, ask) : await ask()
			if (next !== null && isFresh(next)) {
				adopt(next)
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

/** The server refused the token: the session is over. */
export function sessionRefused(): void {
	if (status.value === 'in') {
		drop()
	}
}

async function loadUser(): Promise<void> {
	const startedAt = epoch
	const {data} = await userShow()
	if (epoch === startedAt) {
		user.value = data
	}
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
			const changedUser = readToken(event.newValue)?.userId !== readToken(token)?.userId
			token = event.newValue
			status.value = 'in'
			if (changedUser) {
				user.value = null
				personChanged()
				void loadUser().catch(() => undefined)
			}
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
		if (isFresh(stored, REFRESH_MARGIN)) {
			token = stored
			status.value = 'in'
		} else {
			try {
				await refresh()
			} catch {
				// The server is away. With a token that still works for a
				// moment, stay in; otherwise there is nothing to show.
				if (isFresh(stored)) {
					token = stored
					status.value = 'in'
				}
			}
			if (status.value === 'unknown') {
				status.value = 'out'
			}
		}
		if (status.value === 'in') {
			void loadUser().catch(() => undefined)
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
	adopt(data.token)
	await loadUser()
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
	adopt(data.token)
	await loadUser()
}

/** Ends the session on the server and here. Here even when the server can't be told. */
export async function signOut(): Promise<void> {
	try {
		if (status.value === 'in') {
			await authLogout()
		}
	} catch {
		// The token runs out by itself.
	} finally {
		drop(true)
	}
}

export function useSession() {
	return {
		status: readonly(status),
		user: readonly(user),
		signedIn: computed(() => status.value === 'in'),
		/** The name to show: the one they gave, or else the username. */
		name: computed(() => user.value?.name || user.value?.username || ''),
	}
}

/** For tests: as before anyone was here. */
export function resetSession(): void {
	epoch++
	token = null
	user.value = null
	status.value = 'unknown'
	starting = null
	refreshing = null
}
