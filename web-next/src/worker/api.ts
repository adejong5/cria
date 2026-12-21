import {createClient, createConfig} from '@/client/generated/client'
import {authRefreshToken, criaTaskSnooze, notificationsMarkRead, patchTasksRead} from '@/client/generated/sdk.gen'
import {ApiProblem, toProblem} from '@/client/problem'
import {isFresh, readToken, REFRESH_LOCK, REFRESH_MARGIN} from '@/auth/token'
import type {Api, Outcome} from '@/worker/handlers'

// The service worker's own way to the server, through the generated
// client like the app's. The worker can't read the token the pages keep,
// and a push comes when no page is open: it continues the sign-in itself,
// with the refresh cookie, as a page does when its token has run out.

/** Something that hands out a lock by name, as navigator.locks does. */
export interface Locks {
	request<T>(name: string, run: () => Promise<T>): Promise<T>
}

/** The sign-in can't be continued: the server refused the refresh cookie. */
class SignedOut extends Error {}

/**
 * The API for a notification's buttons, at the base URL of the server's routes.
 * `locks` keeps the worker and the pages from swapping the refresh
 * cookie at the same time: the server takes each cookie once.
 */
export function workerApi(baseUrl: string, locks: Locks | undefined): Api {
	let held: string | null = null
	let refreshing: Promise<string> | null = null

	async function ask(): Promise<string> {
		try {
			const token = (await authRefreshToken({client})).data.token
			if (!token) {
				throw new SignedOut()
			}
			return token
		} catch (error) {
			if (error instanceof ApiProblem && error.status >= 400 && error.status < 500 && error.status !== 429) {
				throw new SignedOut()
			}
			throw error
		}
	}

	/**
	 * The token for a request. Two requests at once (two buttons pressed)
	 * wait for one refresh: the server takes each cookie once.
	 */
	function token(): Promise<string> {
		if (held !== null && isFresh(held, REFRESH_MARGIN)) {
			return Promise.resolve(held)
		}
		refreshing ??= (async () => {
			try {
				held = locks ? await locks.request(REFRESH_LOCK, ask) : await ask()
				return held
			} finally {
				refreshing = null
			}
		})()
		return refreshing
	}

	// A client of the worker's own: the app's is not touched, where the two are loaded together.
	const client = createClient(createConfig({
		baseUrl,
		throwOnError: true,
		// The refresh cookie, also when the API is on another origin.
		credentials: 'include',
		auth: () => token(),
	}))
	client.interceptors.error.use((error, response, request) => toProblem(error, response, request))

	async function outcomeOf(as: number | undefined, request: () => Promise<unknown>): Promise<Outcome> {
		try {
			// Whoever is signed in here now: the one the notification was for, or nothing is asked.
			if (as !== undefined && readToken(await token())?.userId !== as) {
				return 'signed-out'
			}
			await request()
			return 'ok'
		} catch (error) {
			if (error instanceof SignedOut) {
				return 'signed-out'
			}
			// Nothing to change: the task was checked off already, by a tap before this one or somewhere else.
			if (error instanceof ApiProblem && error.status === 304) {
				return 'ok'
			}
			if (error instanceof ApiProblem && error.status === 401) {
				// The token is one the server no longer takes.
				held = null
				return 'signed-out'
			}
			return error instanceof ApiProblem && error.status >= 400 && error.status < 500 && error.status !== 429 ? 'refused' : 'failed'
		}
	}

	return {
		done: (task, as) => outcomeOf(as, () => patchTasksRead({client, path: {task}, body: [{op: 'replace', path: '/done', value: true}]})),
		snooze: (task, minutes, as) => outcomeOf(as, () => criaTaskSnooze({client, path: {task}, body: {minutes}})),
		forget: () => {
			held = null
		},
		read: (notification, as) => outcomeOf(as, () => notificationsMarkRead({client, path: {notificationid: notification}, body: {read: true}})),
	}
}
