import {client} from '@/client/generated/client.gen'
import {apiBaseUrl} from '@/client/apiUrl'

/**
 * Points the generated client at this server. Called once, before the app
 * starts. Signing in adds the session to it.
 */
export function setupClient(): void {
	client.setConfig({baseUrl: apiBaseUrl()})
}
