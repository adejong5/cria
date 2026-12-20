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
	'/oauth',
	'/share',
	'/user',
	'/tasks',
	'/labels',
	'/filters',
	'/projects',
	'/teams',
	'/migrate',
	'/trash',
	'/time-tracking',
	'/admin',
]

/**
 * A task by its number is this app's: the task panel. So are the labels,
 * a label by its number and a saved filter by its number. The classic
 * app's other addresses under those (/tasks/PROJ-12, /tasks/by/upcoming,
 * /labels/new, /filters/3/edit) stay its own.
 */
const own = /^\/(?:labels|(?:tasks|labels|filters)\/\d+)\/?$/

/**
 * Links in emails carry these, in the query or after the #, at any address.
 * The classic app's are SENSITIVE_QUERY_PARAMS
 * (frontend/src/helpers/sensitiveQueryParams.ts). The ones for a password
 * reset and an email confirmation are this app's now (auth/linkTokens.ts).
 */
const handedOverToken = /[?&#](accountDeletionConfirm)=/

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
	const handed = !own.test(path) && handedOver.some(prefix => path === prefix || path.startsWith(prefix + '/'))
	const rest = fullPath.slice(path.length)
	const token = handedOverToken.test(rest)
	return handed || token ? CLASSIC_PREFIX + fullPath : null
}

/** The classic app's first screen. */
export const CLASSIC_HOME = CLASSIC_PREFIX + '/'
