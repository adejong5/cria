/**
 * The classic app is upstream's stock app, which the server serves beside
 * this one under /classic. It keeps its own addresses there: /tasks/12 is
 * /classic/tasks/12.
 *
 * Until this app has a screen for them, addresses that the server puts in
 * emails, notifications and redirects are handed over to the classic app, so
 * that those links keep working. Take an entry out when its screen is built
 * here.
 */
export const CLASSIC_PREFIX = '/classic'

const handedOver = [
	'/login',
	'/register',
	'/password-reset',
	'/get-password-reset',
	'/auth',
	'/oauth',
	'/share',
	'/user',
	'/tasks',
	'/projects',
	'/labels',
	'/filters',
	'/teams',
	'/migrate',
	'/trash',
	'/time-tracking',
	'/admin',
]

/**
 * Links in emails carry these, in the query or after the #, at any address.
 * The same as SENSITIVE_QUERY_PARAMS in the classic app
 * (frontend/src/helpers/sensitiveQueryParams.ts).
 */
const handedOverTokens = ['userPasswordReset', 'userEmailConfirm', 'accountDeletionConfirm']

/**
 * The classic app's address for an address of this app that it still has to
 * answer, or null when the address is this app's own.
 *
 * `path` is the path alone and `fullPath` the same with its query and hash,
 * both as the router has them: starting with one slash.
 */
export function classicAddress(path: string, fullPath: string): string | null {
	if (!path.startsWith('/') || !fullPath.startsWith(path)) {
		return null
	}
	const handed = handedOver.some(prefix => path === prefix || path.startsWith(prefix + '/'))
	const rest = fullPath.slice(path.length)
	const token = handedOverTokens.some(name => new RegExp(`[?&#]${name}=`).test(rest))
	return handed || token ? CLASSIC_PREFIX + fullPath : null
}

/** Where the classic app shows what a screen of this app will show. */
export function classicScreen(name: unknown): string {
	switch (name) {
		case 'upcoming':
			return CLASSIC_PREFIX + '/tasks/by/upcoming'
		case 'lists':
			return CLASSIC_PREFIX + '/projects'
		default:
			return CLASSIC_PREFIX + '/'
	}
}
