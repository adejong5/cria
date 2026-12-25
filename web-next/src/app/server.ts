import {IN_APP} from '@/app/mode'
import {keep, kept} from '@/app/storage'
import {criaInfo} from '@/client/generated/sdk.gen'
import {createClient, createConfig} from '@/client/generated/client'

/**
 * The server the app talks to: the address the person gave on the first
 * start. Kept on the device, with the rest of the app's own storage.
 */
export const SERVER_KEY = 'cria.server'

/** The server's address, without a slash at its end. Empty when none is set. */
export function serverAddress(): string {
	return kept(SERVER_KEY) ?? ''
}

export function setServerAddress(address: string): void {
	keep(SERVER_KEY, address === '' ? null : address)
}

/**
 * Where the API is, as far as this build knows before it looks at the page
 * it is on: in the app, the server the person gave; in a browser, what the
 * server put into index.html.
 */
export function knownOrigin(): string | undefined {
	return IN_APP ? serverAddress() : window.API_URL
}

/**
 * Reads an address as someone types it: `cria.example.com`,
 * `https://cria.example.com/`, `http://192.168.1.5:3456`. Without a scheme
 * it is https: a server without a certificate has to be given with
 * `http://` in so many letters. Null when it is no address. What comes
 * back has no slash at its end.
 */
export function readAddress(typed: string): string | null {
	const text = typed.trim()
	if (text === '' || /\s/.test(text)) {
		return null
	}
	const withScheme = /^[a-z][a-z0-9+.-]*:\/\//i.test(text) ? text : `https://${text}`
	let address: URL
	try {
		address = new URL(withScheme)
	} catch {
		return null
	}
	if ((address.protocol !== 'https:' && address.protocol !== 'http:') || address.hostname === '' || address.username !== '' || address.password !== '') {
		return null
	}
	return (address.origin + address.pathname).replace(/\/+$/, '')
}

/**
 * Whether a page can ask a server at an address at all. A page that came
 * over https, as the app's own do, is kept away from plain http by the
 * browser inside it. The device itself is the browser's one exception.
 *
 * That exception is of use in a debug build of the app alone, which
 * reaches a server on the developer's computer that way. Android forbids
 * plain http to a release build whatever the address: there the request
 * fails, and the server screen says why (`onThisDevice`).
 */
export function withinReach(address: string, page: URL = new URL(window.location.href)): boolean {
	return !cameOverHttps(page) || new URL(address).protocol === 'https:' || onThisDevice(address)
}

/** Whether a page came over https, as the app's own pages do inside the app. */
export function cameOverHttps(page: URL = new URL(window.location.href)): boolean {
	return page.protocol === 'https:'
}

/** Whether an address is plain http on the device itself: see `withinReach`. */
export function onThisDevice(address: string | URL): boolean {
	const at = new URL(address)
	return at.protocol === 'http:' && (at.hostname === 'localhost' || at.hostname === '127.0.0.1')
}

/** What asking a server who it is came to. */
export type ServerCheck =
	| 'cria'
	/** Something answers there, but not a Cria server. */
	| 'other'
	/** Nothing answers, or not to this app (the server doesn't let it in). */
	| 'unreachable'

/** What a server answered Cria's own route with. */
export interface InfoAnswer {
	status: number
	/** The answer names a version: the route's own answer to someone signed in. */
	version: boolean
	/** The answer is the server's own refusal, a numbered error in JSON, not some gate's in front of it. */
	refusal: boolean
}

/**
 * Asks the server at an address who it is. A Cria server has a route that
 * tells its version to whoever is signed in. Asked by nobody, it refuses
 * in the server's own words, a numbered error; any other server says that
 * there is no such page, or answers every address with a page of its own,
 * and a gate in front of a site (a login page, basic auth) refuses in
 * words of its own. `ask` is how the route is asked, for tests.
 */
export async function checkServer(address: string, ask: (address: string) => Promise<InfoAnswer | null> = askCriaInfo): Promise<ServerCheck> {
	const answer = await ask(address)
	if (answer === null) {
		return 'unreachable'
	}
	return (answer.status === 401 && answer.refusal) || (answer.status === 200 && answer.version) ? 'cria' : 'other'
}

async function askCriaInfo(address: string): Promise<InfoAnswer | null> {
	const there = createClient(createConfig({baseUrl: `${address}/api/v2`, credentials: 'omit'}))
	try {
		const {response, data, error} = await criaInfo({client: there, throwOnError: false, signal: AbortSignal.timeout(10_000)})
		if (!response) {
			return null
		}
		return {
			status: response.status,
			version: typeof (data as {version?: unknown} | undefined)?.version === 'string',
			refusal: typeof (error as {code?: unknown} | null | undefined)?.code === 'number',
		}
	} catch {
		return null
	}
}
