import {json, problem} from '@/client/testAnswers'

// For tests: the part of the stand-in server (tasks/testServer.ts) that
// answers for the person's own settings.

/** The person as the stand-in server has them. Everything is optional: a test says what matters to it. */
export interface StoredAccount {
	name?: string
	email?: string
	pendingEmail?: string
	/** Signs in with a password of this server's (the default), or through another service. */
	local?: boolean
	authProvider?: string
	/** The password that is taken. */
	password?: string
	/** General settings beyond the ones the world says (zone, weekStart, style, inbox). */
	settings?: Record<string, unknown>
	/** What the apps keep for themselves, beyond the shortcut style. */
	frontend?: Record<string, unknown>
	/** What the server says it can do (/info). */
	server?: {totp_enabled?: boolean, caldav_enabled?: boolean, email_reminders_enabled?: boolean}
	/** Two-factor codes: never begun when left out. The code that is taken is 123456. */
	totp?: {enabled: boolean}
	sessions?: {id: string, device_info?: string, last_active?: string}[]
	avatarProvider?: string
	caldav?: {id: number, created?: string}[]
	/** A change to the general settings changes nothing: the server answers 304, with nothing in it. */
	unchanged?: boolean
	/** The calendar tokens can't be listed. */
	caldavFails?: boolean
	tokens?: {id: number, title: string, expires_at?: string, permissions?: Record<string, string[]>}[]
	zones?: string[]
}

/** What the world says of the person, for the settings the tasks' tests set. */
interface Basics {
	inbox?: number
	zone?: string
	weekStart?: number
	style?: string
	account?: StoredAccount
}

const PASSWORD = 'secret12'
export const TOTP_CODE = '123456'
const ROUTES = {
	tasks: {read_all: {method: 'GET', path: '/tasks'}, create: {method: 'POST', path: '/tasks'}},
	projects: {read_all: {method: 'GET', path: '/projects'}},
	labels: {read_all: {method: 'GET', path: '/labels'}},
	migration: {start: {method: 'POST', path: '/migration/start'}},
}

function settingsOf(world: Basics): Record<string, unknown> {
	const account = world.account
	const frontend = {...(world.style ? {quick_add_magic_mode: world.style} : {}), ...account?.frontend}
	return {
		name: account?.name ?? '',
		default_project_id: world.inbox ?? 1,
		timezone: world.zone ?? 'UTC',
		week_start: world.weekStart ?? 1,
		language: 'en',
		email_reminders_enabled: false,
		overdue_tasks_reminders_enabled: false,
		overdue_tasks_reminders_time: '09:00',
		discoverable_by_name: false,
		discoverable_by_email: false,
		frontend_settings: Object.keys(frontend).length ? frontend : null,
		...account?.settings,
	}
}

/**
 * Answers a request about the person, or nothing when it is about
 * something else. A change is in effect for the requests after it.
 * Changes are noted in `sent`, held and refused by the caller's rules (`note`).
 */
export async function accountAnswer(world: Basics, method: string, path: string, body: unknown, note: () => Promise<Response | undefined>): Promise<Response | undefined> {
	const get = method === 'GET'
	const said = (body ?? {}) as Record<string, unknown>
	if (path === '/user') {
		const account = world.account
		return json({
			id: 1,
			username: 'robin',
			name: account?.name ?? '',
			email: account?.email ?? 'robin@example.com',
			...(account?.pendingEmail ? {pending_email: account.pendingEmail} : {}),
			is_local_user: account?.local ?? true,
			auth_provider: account?.authProvider ?? '',
			settings: settingsOf(world),
		})
	}
	const mine = path.startsWith('/user/') || path === '/tokens' || path.startsWith('/tokens/') || path === '/routes' || path.startsWith('/avatar/')
	if (!mine) {
		return undefined
	}
	if (!get) {
		const refused = await note()
		if (refused) {
			return refused
		}
	}
	const account = (world.account ??= {})
	const wrongPassword = (given: unknown) => given === (account.password ?? PASSWORD) ? undefined : problem(412, 'Wrong username or password.')

	if (get && path === '/user/timezones') {
		return json(account.zones ?? ['Europe/Amsterdam', 'America/New_York', 'UTC'])
	}
	// A merge patch, as the app sends: what it names changes, key by key in `frontend_settings`.
	if (method === 'PATCH' && path === '/user/settings/general') {
		if (account.unchanged) {
			return new Response(null, {status: 304})
		}
		const {frontend_settings: frontend, name, default_project_id: inbox, timezone, week_start: weekStart, ...rest} = said
		if (typeof name === 'string') {
			account.name = name
		}
		if (inbox !== undefined) {
			world.inbox = Number(inbox)
		}
		if (timezone !== undefined) {
			world.zone = String(timezone)
		}
		if (weekStart !== undefined) {
			world.weekStart = Number(weekStart)
		}
		if (frontend) {
			account.frontend = {...(world.style ? {quick_add_magic_mode: world.style} : {}), ...account.frontend, ...frontend as Record<string, unknown>}
			world.style = undefined
		}
		account.settings = {...account.settings, ...rest}
		return json(settingsOf(world))
	}
	if (method === 'POST' && path === '/user/password') {
		const wrong = wrongPassword(said.old_password)
		if (wrong) {
			return wrong
		}
		account.password = String(said.new_password)
		return json({message: 'The password was updated successfully.'})
	}
	if (path === '/user/settings/email') {
		if (method === 'DELETE') {
			account.pendingEmail = undefined
			return json({message: 'The email update was cancelled.'})
		}
		const wrong = wrongPassword(said.password)
		if (wrong) {
			return wrong
		}
		account.pendingEmail = String(said.new_email)
		return json({message: 'We sent you email with a link to confirm your email address.'})
	}
	if (path === '/user/settings/totp') {
		return account.totp ? json({enabled: account.totp.enabled, secret: 'JBSWY3DPEHPK3PXP', url: 'otpauth://totp/Cria:robin?secret=JBSWY3DPEHPK3PXP'}) : problem(412, 'There is no totp enrolled for this user.')
	}
	if (path === '/user/settings/totp/qrcode') {
		// As text: one test DOM's Blob is not a body to the other's Response.
		return new Response('a picture', {headers: {'Content-Type': 'image/jpeg'}})
	}
	if (path === '/user/settings/totp/enroll') {
		const wrong = wrongPassword(said.password)
		if (wrong) {
			return wrong
		}
		account.totp = {enabled: false}
		return json({enabled: false, secret: 'JBSWY3DPEHPK3PXP', url: ''})
	}
	if (path === '/user/settings/totp/enable' || path === '/user/settings/totp/disable') {
		const wrong = wrongPassword(said.password)
		if (wrong) {
			return wrong
		}
		if ((said.passcode ?? said.totp_passcode) !== TOTP_CODE) {
			return problem(412, 'Invalid totp passcode.')
		}
		account.totp = path.endsWith('enable') ? {enabled: true} : undefined
		return json({message: 'success'})
	}
	if (get && path === '/user/sessions') {
		return json({items: (account.sessions ?? []).map(each => ({created: '2026-12-01T09:00:00Z', last_active: '2026-12-23T09:00:00Z', device_info: '', ...each})), page: 1, total_pages: 1})
	}
	if (method === 'DELETE' && path.startsWith('/user/sessions/')) {
		account.sessions = (account.sessions ?? []).filter(each => each.id !== path.split('/')[3])
		return new Response(null, {status: 204})
	}
	if (path === '/user/settings/avatar/provider') {
		if (!get) {
			account.avatarProvider = String(said.avatar_provider)
		}
		return json({avatar_provider: account.avatarProvider ?? 'initials'})
	}
	if (method === 'PUT' && path === '/user/settings/avatar') {
		account.avatarProvider = 'upload'
		return json({message: 'The avatar was set successfully.'})
	}
	if (get && path.startsWith('/avatar/')) {
		return new Response(`the ${account.avatarProvider ?? 'initials'} picture`, {headers: {'Content-Type': 'image/png'}})
	}
	if (path === '/user/settings/token/caldav') {
		const tokens = (account.caldav ??= [])
		if (get && account.caldavFails) {
			return problem(500, 'Internal server error')
		}
		if (get) {
			return json({items: tokens.map(each => ({created: '2026-12-01T09:00:00Z', ...each})), page: 1, total_pages: 1})
		}
		const made = {id: Math.max(0, ...tokens.map(each => each.id)) + 1, created: '2026-12-23T12:00:00Z'}
		tokens.push(made)
		return json({...made, token: 'caldav-token-in-clear'}, 201)
	}
	if (method === 'DELETE' && path.startsWith('/user/settings/token/caldav/')) {
		account.caldav = (account.caldav ?? []).filter(each => each.id !== Number(path.split('/')[5]))
		return new Response(null, {status: 204})
	}
	if (get && path === '/routes') {
		return json(ROUTES)
	}
	if (path === '/tokens') {
		const tokens = (account.tokens ??= [])
		if (get) {
			return json({items: tokens.map(each => ({created: '2026-12-01T09:00:00Z', ...each})), page: 1, total_pages: 1})
		}
		const made = {id: Math.max(0, ...tokens.map(each => each.id)) + 1, title: String(said.title), expires_at: String(said.expires_at), permissions: said.permissions as Record<string, string[]>}
		tokens.push(made)
		return json({...made, token: 'tk_api-token-in-clear'}, 201)
	}
	if (method === 'DELETE' && path.startsWith('/tokens/')) {
		account.tokens = (account.tokens ?? []).filter(each => each.id !== Number(path.split('/')[2]))
		return new Response(null, {status: 204})
	}
	return problem(404, `the stand-in server has no ${method} ${path}`)
}
