import {criaGoogleAuthUrl, criaGoogleLink} from '@/client/generated/sdk.gen'
import {serverAddress} from '@/app/server'
import {keep, kept} from '@/app/storage'

/**
 * Linking a Google account, in the Android app. In a browser the server
 * ties a linking to the browser it began in with a cookie. The app is not
 * a page of the server: it has no cookies, and Google's consent screen
 * opens in a browser outside it. So:
 *
 *  1. The app asks the server for a linking of its own kind, and gets a
 *     key in place of the cookie (beginLinking). It keeps the key on the
 *     device and opens Google's consent screen in a browser.
 *  2. Google sends the browser to the server, and the server sends it on
 *     to the app's own link, with what Google answered.
 *  3. The app finishes the linking at the server, signed in, with that
 *     answer and the key (finishLinking).
 *
 * Without the key and the sign-in of who began, what Google answered links
 * nothing: a consent screen sent to someone else, or a link another app on
 * the phone caught, is of no use.
 */

/** The app's own link that Google's answer comes back with. The server names it too (`AppLink`, pkg/cria/google/oauth.go). */
export const LINKED_LINK = 'vikunja-cria://google-linked'

const BEGUN_KEY = 'cria.linking'

/** How a linking ended, as the server says it. */
export type Linked = 'linked' | 'denied' | 'scopes' | 'expired' | 'failed'

interface Begun {
	state: string
	key: string
	server: string
}

/**
 * Begins a linking: the address of Google's consent screen, to open in a
 * browser. The key is kept until the answer comes back: the app may be
 * closed while the browser is open.
 */
export async function beginLinking(server: string = serverAddress()): Promise<string> {
	const {url, key} = (await criaGoogleAuthUrl({query: {app: true}})).data
	const state = url ? new URL(url).searchParams.get('state') : null
	if (!url || !key || !state) {
		throw new Error('The server sent no address to link at.')
	}
	keep(BEGUN_KEY, JSON.stringify({state, key, server} satisfies Begun))
	return url
}

function begun(): Begun | null {
	try {
		const was: unknown = JSON.parse(kept(BEGUN_KEY) ?? 'null')
		if (typeof was !== 'object' || was === null) {
			return null
		}
		const {state, key, server} = was as Record<string, unknown>
		return typeof state === 'string' && typeof key === 'string' && typeof server === 'string' ? {state, key, server} : null
	} catch {
		return null
	}
}

/**
 * Finishes a linking with what the app was opened with. An answer that
 * belongs to no linking begun here, or to one at another server, is sent
 * nowhere. Throws when the server can't be asked: the linking can then be
 * begun again.
 */
export async function finishLinking(query: Record<string, unknown>): Promise<Linked> {
	const was = begun()
	const state = typeof query.state === 'string' ? query.state : ''
	const code = typeof query.code === 'string' ? query.code : ''
	const error = typeof query.error === 'string' ? query.error : ''
	// One answer for one linking: the next has to begin anew.
	keep(BEGUN_KEY, null)
	if (was === null || state === '' || state !== was.state || was.server !== serverAddress()) {
		return 'expired'
	}
	const {outcome} = (await criaGoogleLink({body: {
		state,
		key: was.key,
		...(code === '' ? {} : {code}),
		...(error === '' ? {} : {error: error.slice(0, 200)}),
	}})).data
	return outcome ?? 'failed'
}
