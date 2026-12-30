/**
 * Linking a Google account from the Android app. It happens on the
 * server's own site, in a browser on top of the app, and not in the app:
 *
 * The server ties a linking to the browser it began in, with a cookie, so
 * that a consent screen sent to someone else links nothing. The app is not
 * a page of the server and has no cookies, and Google's consent screen
 * can't open inside it. A linking begun by the app could only be finished
 * by handing Google's code to whoever holds the app's own link, and any app
 * on a phone can claim that. So the app begins none: it opens the server's
 * page for it (`linkingPage`), where the person is signed in to the server
 * in the browser itself, and that page offers the way back
 * (`LINKED_LINK`), which carries nothing.
 */

/** The app's own link that the server's page leads back with. */
export const LINKED_LINK = 'vikunja-cria://google-linked'

/**
 * The way back to the app, for the server's page to link to. Each one made
 * differs: the app follows one link once (app/shell.ts), and someone may
 * come and go more than once.
 */
export function backToApp(now: number = Date.now()): string {
	return `${LINKED_LINK}?at=${now.toString(36)}`
}

/** The server's page to link at, told that the person comes from the app. */
export function linkingPage(server: string): string {
	return `${server}/settings/calendar?from=app`
}

const FROM_APP_KEY = 'cria.from-app'

/**
 * On the server's site: remembers, for the browser tab, that the address
 * says the person came from the app. Google's consent screen lies between
 * coming and the way back, and the address no longer says it then.
 */
export function rememberFromApp(from: unknown): void {
	if (from !== 'app') {
		return
	}
	try {
		sessionStorage.setItem(FROM_APP_KEY, '1')
	} catch {
		// A tab that keeps nothing shows no way back after Google: the
		// browser tab can still be closed.
	}
}

/** On the server's site: whether the person came to this browser tab from the app. */
export function cameFromApp(): boolean {
	try {
		return sessionStorage.getItem(FROM_APP_KEY) === '1'
	} catch {
		return false
	}
}
