import {client} from '@/client/generated/client.gen'
import {apiBaseUrl} from '@/client/apiUrl'
import {IN_APP} from '@/app/mode'
import {toProblem} from '@/client/problem'
import {sessionRefused, tokenForRequest} from '@/auth/session'

let ready = false

/**
 * Points the generated client at this server and gives it the session.
 * Called once, before the app starts, and in the Android app again when
 * the person names another server.
 */
export function setupClient(): void {
	client.setConfig({
		baseUrl: apiBaseUrl(),
		// The refresh cookie, also when the API is on another origin. The
		// Android app has none: it keeps its sign-in itself (app/signIn.ts).
		credentials: IN_APP ? 'omit' : 'include',
		// Asked for by the routes that need a sign-in, and by no others.
		auth: () => tokenForRequest(),
	})
	if (ready) {
		return
	}
	ready = true
	// Every failed request throws one kind of error.
	client.interceptors.error.use((error, response, request, options) => {
		const problem = toProblem(error, response, request)
		// A token the server no longer takes: the session it belongs to
		// is over. Which one that is, the request itself says.
		if (response?.status === 401 && options.security?.length) {
			sessionRefused(sentToken(request))
		}
		return problem
	})
}

/** The token a request went out with. */
function sentToken(request: Request | undefined): string | null {
	const sent = request?.headers.get('Authorization') ?? ''
	return sent.startsWith('Bearer ') ? sent.slice('Bearer '.length) : null
}
