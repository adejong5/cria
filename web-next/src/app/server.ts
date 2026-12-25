import {IN_APP} from '@/app/mode'
import {criaInfo} from '@/client/generated/sdk.gen'
import {createClient, createConfig} from '@/client/generated/client'

/**
 * The server the app talks to: the address the person gave on the first
 * start. Kept on the device, with the rest of the app's own storage.
 */
export const SERVER_KEY = 'cria.server'

/** The server's address, without a slash at its end. Empty when none is set. */
export function serverAddress(): string {
	try {
		return localStorage.getItem(SERVER_KEY) ?? ''
	} catch {
		return ''
	}
}

export function setServerAddress(address: string): void {
	try {
		if (address === '') {
			localStorage.removeItem(SERVER_KEY)
		} else {
			localStorage.setItem(SERVER_KEY, address)
		}
	} catch {
		// Storage that can't be written to: the app asks again next time.
	}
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
 * it is https, except for an address on the local network given with a
 * port, which is where a server without a certificate is. Null when it is
 * no address. What comes back has no slash at its end.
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

/** What asking a server who it is came to. */
export type ServerCheck =
	| 'cria'
	/** Something answers there, but not a Cria server. */
	| 'other'
	/** Nothing answers, or not to this app (the server doesn't let it in). */
	| 'unreachable'

/** What a server answered Cria's own route with: its status, and whether the answer names a version. */
export interface InfoAnswer {
	status: number
	version: boolean
}

/**
 * Asks the server at an address who it is. A Cria server has a route that
 * tells its version to whoever is signed in: asked by nobody, it says that
 * a sign-in is needed, where any other server says that there is no such
 * page, or answers every address with a page of its own. `ask` is how the
 * route is asked, for tests.
 */
export async function checkServer(address: string, ask: (address: string) => Promise<InfoAnswer | null> = askCriaInfo): Promise<ServerCheck> {
	const answer = await ask(address)
	if (answer === null) {
		return 'unreachable'
	}
	return answer.status === 401 || (answer.status === 200 && answer.version) ? 'cria' : 'other'
}

async function askCriaInfo(address: string): Promise<InfoAnswer | null> {
	const there = createClient(createConfig({baseUrl: `${address}/api/v2`, credentials: 'omit'}))
	try {
		const {response, data} = await criaInfo({client: there, throwOnError: false, signal: AbortSignal.timeout(10_000)})
		if (!response) {
			return null
		}
		return {status: response.status, version: typeof (data as {version?: unknown} | undefined)?.version === 'string'}
	} catch {
		return null
	}
}
