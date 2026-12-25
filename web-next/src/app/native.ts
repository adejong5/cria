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
	 * server, or the server ended it. Rejects when the server can't be asked.
	 */
	token(options: {server: string}): Promise<{token: string | null}>
}

/** Keeps what continues the sign-in in the app's native part. */
export function nativeKeeper(native: CriaNative): Keeper {
	return {
		began: (server, refresh) => native.begin({server, refresh}),
		async next(server) {
			try {
				return (await native.token({server})).token
			} catch (error) {
				throw new Unreachable(error)
			}
		},
		forget() {
			// Nothing waits for it, and a failure leaves what the next sign-in replaces.
			native.end().catch((error: unknown) => console.error('The sign-in could not be forgotten', error))
		},
	}
}

/** Who keeps the sign-in where the app runs: its native part on a phone, and nobody else in a browser. */
export function keeperHere(): Keeper | undefined {
	return Capacitor.isNativePlatform() ? nativeKeeper(registerPlugin<CriaNative>('CriaNative')) : undefined
}
