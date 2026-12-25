import {Capacitor, registerPlugin} from '@capacitor/core'
import {Unreachable} from '@/client/problem'
import type {Keeper} from '@/app/signIn'
import type {NativePush} from '@/app/push'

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
export function nativeKeeper(native: CriaNative): Keeper {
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
			// Nothing waits for it: the page is signed out at once either
			// way. Asked once: the native part removes it by more than one
			// means (Session.end), and a second asking that came late
			// would end a sign-in begun since.
			native.end().catch((error: unknown) => console.error('The sign-in could not be forgotten', error))
		},
	}
}

/** Who keeps the sign-in where the app runs: its native part on a phone, and nobody else in a browser. */
export function keeperHere(): Keeper | undefined {
	const native = nativeHere()
	return native ? nativeKeeper(native) : undefined
}

let registered: (CriaNative & NativePush) | undefined

/**
 * The app's native part where the app runs on a phone: one plugin, with
 * the sign-in (above) and the pushes (push.ts), registered once.
 */
export function nativeHere(): (CriaNative & NativePush) | undefined {
	if (!Capacitor.isNativePlatform()) {
		return undefined
	}
	registered ??= registerPlugin<CriaNative & NativePush>('CriaNative')
	return registered
}
