/**
 * What the Android app keeps on the device: the app's own storage, which
 * no other app reads. Storage that can't be used keeps nothing, and the
 * app asks again: for the server, or for a sign-in.
 */

/** What is kept under a key. Null when nothing is. */
export function kept(key: string): string | null {
	try {
		return localStorage.getItem(key)
	} catch {
		return null
	}
}

/** Keeps a value under a key. Null keeps nothing there any more. */
export function keep(key: string, value: string | null): void {
	try {
		if (value === null) {
			localStorage.removeItem(key)
		} else {
			localStorage.setItem(key, value)
		}
	} catch {
		// Nothing is kept: see above.
	}
}
