import {client} from '@/client/generated/client.gen'
import {apiBaseUrl} from '@/client/apiUrl'
import {toProblem} from '@/client/problem'
import {sessionRefused, tokenForRequest} from '@/auth/session'

let ready = false

/**
 * Points the generated client at this server and gives it the session.
 * Called once, before the app starts.
 */
export function setupClient(): void {
	client.setConfig({
		baseUrl: apiBaseUrl(),
		// The refresh cookie, also when the API is on another origin.
		credentials: 'include',
		// Asked for by the routes that need a sign-in, and by no others.
		auth: () => tokenForRequest(),
	})
	if (ready) {
		return
	}
	ready = true
	// Every failed request throws one kind of error.
	client.interceptors.error.use((error, response, _request, options) => {
		const problem = toProblem(error, response)
		// A token the server no longer takes: the session is over.
		if (response?.status === 401 && options.security?.length) {
			sessionRefused()
		}
		return problem
	})
}
