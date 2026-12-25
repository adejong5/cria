import {Capacitor, registerPlugin} from '@capacitor/core'
import {Unreachable} from '@/client/problem'
import type {Keeper} from '@/app/signIn'

/**
 * The app's own native part (android/app/src/main/java/app/cria/android/NativePlugin.java).
 * It keeps the sign-in: see Session.java for why.
 */
export interface CriaNative {
	/** A sign-in began at the server, continued with this token. */
	begin(options: {server: string, refresh: string}): Promise<void>
	/** Forgets the sign-in. */
	end(): Promise<void>
	/**
	 * A token for the sign-in at the server. Null when none is kept for that
	 * server, or the server ended it. Rejects with the code "unreachable"
	 * when the server can't be asked, and "not-kept" when the phone's
	 * storage failed.
	 */
	token(options: {server: string}): Promise<{token: string | null}>
}

/** Why the native part rejected a call: "unreachable", "not-kept", "bad-call" or "failed" (NativePlugin.java). */
function codeOf(error: unknown): string | undefined {
	const code = typeof error === 'object' && error !== null ? (error as {code?: unknown}).code : undefined
	return typeof code === 'string' ? code : undefined
}

/** Keeps what continues the sign-in in the app's native part. */
/** How often forgetting the sign-in is tried, and how long between tries. */
const FORGET_TRIES = 3
const FORGET_WAIT = 1000

export function nativeKeeper(
	native: CriaNative,
	wait: (ms: number) => Promise<void> = ms => new Promise(resolve => setTimeout(resolve, ms)),
): Keeper {
	// Tried again when the phone could not do it: a sign-in that was ended
	// and stays on the phone would be back when the app starts again. The
	// native part removes it by other means too (Session.end).
	async function forgotten(): Promise<void> {
		for (let tried = 1; ; tried++) {
			try {
				await native.end()
				return
			} catch (error) {
				if (tried === FORGET_TRIES) {
					console.error('The sign-in could not be forgotten', error)
					return
				}
				await wait(FORGET_WAIT)
			}
		}
	}
	return {
		began: (server, refresh) => native.begin({server, refresh}),
		async next(server) {
			try {
				return (await native.token({server})).token
			} catch (error) {
				// The server couldn't be asked: tried again later. Anything
				// else (the phone didn't keep the sign-in) is not that.
				if (codeOf(error) === 'unreachable') {
					throw new Unreachable(error)
				}
				throw error
			}
		},
		forget() {
			// Nothing waits for it: the page is signed out at once either way.
			void forgotten()
		},
	}
}

/** Who keeps the sign-in where the app runs: its native part on a phone, and nobody else in a browser. */
export function keeperHere(): Keeper | undefined {
	return Capacitor.isNativePlatform() ? nativeKeeper(registerPlugin<CriaNative>('CriaNative')) : undefined
}
