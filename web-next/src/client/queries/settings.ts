import {computed} from 'vue'
import {useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {reloadUser, sessionEnded, settingsSaved, useSession} from '@/auth/session'
import {
	avatarGet,
	caldavTokensCreate,
	caldavTokensDelete,
	caldavTokensList,
	sessionsDelete,
	sessionsList,
	tokenRoutes,
	tokensCreate,
	tokensDelete,
	tokensList,
	totpDisable,
	totpEnable,
	totpEnroll,
	totpGet,
	totpQrcode,
	userAvatarUpload,
	userCancelEmailUpdate,
	userChangePassword,
	userGetAvatarProvider,
	userSetAvatarProvider,
	userTimezones,
	userUpdateEmail,
	userUpdateSettings,
} from '@/client/generated/sdk.gen'
import type {ApiTokenWritable, UserGeneralSettings, UserGeneralSettingsWritable} from '@/client/generated/types.gen'
import {ApiProblem} from '@/client/problem'
import {API_ROUTES, API_TOKENS, AVATAR, CALDAV_TOKENS, SESSIONS, TIMEZONES, TOTP, TOTP_PICTURE} from '@/client/queries/keys'

// The person's own settings. The general ones (name, time zone, reminders,
// and what the apps keep for themselves in `frontend_settings`) come with
// who is signed in (auth/session.ts) and are saved whole; the rest has its
// own requests.

/** The settings as they are sent: what the server sets itself is left out. */
function writable(settings: UserGeneralSettings | undefined): UserGeneralSettingsWritable {
	const rest: Record<string, unknown> = {...settings}
	delete rest.$schema
	delete rest.extra_settings_links
	return rest
}

/** What the apps keep for themselves on the account, as an object: the classic app's keys are kept as they are. */
export function frontendSettings(settings: UserGeneralSettings | undefined): Record<string, unknown> {
	const kept = settings?.frontend_settings
	return typeof kept === 'object' && kept !== null && !Array.isArray(kept) ? kept as Record<string, unknown> : {}
}

/** The save under way, and those waiting behind it. */
let saving: Promise<unknown> = Promise.resolve()

/**
 * Runs one save after another, whichever section asked: every save
 * carries all the settings, so two at once would each send the other's
 * old value, and the one that lands last would undo the other.
 */
function inTurn<Got>(save: () => Promise<Got>): Promise<Got> {
	const mine = saving.then(save, save)
	saving = mine.catch(() => undefined)
	return mine
}

/**
 * Saving general settings: the ones given change, the others stay. Everything
 * that reads them follows once the server has them, not before: a setting
 * that didn't save is not in effect.
 */
export function useSaveSettings() {
	const {user} = useSession()
	return useMutation({
		mutationFn: (change: UserGeneralSettingsWritable | ((settings: UserGeneralSettings | undefined) => UserGeneralSettingsWritable)) => inTurn(async () => {
			// From what the save before left: never from what was there when this one was asked for.
			const settings = user.value?.settings
			const next = {...writable(settings), ...(typeof change === 'function' ? change(settings) : change)}
			await userUpdateSettings({body: next})
			settingsSaved({...user.value?.settings, ...next})
		}),
	})
}

const PER_PAGE = 50

/** A whole list, page by page: these are short, and one left out can't be ended or deleted. */
async function everyPage<Item>(read: (page: number) => Promise<{items?: Item[] | null, total_pages?: number}>): Promise<Item[]> {
	const all: Item[] = []
	for (let page = 1; ; page++) {
		const got = await read(page)
		all.push(...got.items ?? [])
		if (page >= (got.total_pages ?? 1) || !got.items?.length) {
			return all
		}
	}
}

/** The time zones the server knows, by name. */
export function useTimezones() {
	return useQuery({
		queryKey: TIMEZONES,
		queryFn: async () => (await userTimezones()).data ?? [],
		staleTime: Infinity,
	})
}

/**
 * The password. The server ends every sign-in of the person with it, this
 * one too: the way on is to sign in again.
 */
export function useChangePassword() {
	return useMutation({
		mutationFn: (body: {old_password: string, new_password: string}) => userChangePassword({body}),
		onSuccess: () => sessionEnded('password-set'),
	})
}

/** The email address: changed (pending until confirmed, where the server sends mail), or a pending change given up. */
export function useEmailChanges() {
	const change = useMutation({
		mutationFn: (body: {new_email: string, password: string}) => userUpdateEmail({body}),
		onSuccess: reloadUser,
	})
	const cancel = useMutation({
		mutationFn: () => userCancelEmailUpdate(),
		onSuccess: reloadUser,
	})
	return {change, cancel}
}

/** Whether two-factor codes are on, and whether setting them up was begun. */
export function useTotp(wanted: () => boolean) {
	return useQuery({
		queryKey: TOTP,
		queryFn: async () => {
			try {
				const {data} = await totpGet()
				return {begun: true, enabled: data.enabled === true, secret: data.secret ?? ''}
			} catch (error) {
				// Never begun: the server says so with 412.
				if (error instanceof ApiProblem && error.status === 412) {
					return {begun: false, enabled: false, secret: ''}
				}
				throw error
			}
		},
		enabled: wanted,
	})
}

/** The picture an authenticator app scans, while two-factor codes are being set up. */
export function useTotpPicture(wanted: () => boolean) {
	return useQuery({
		queryKey: TOTP_PICTURE,
		queryFn: async (): Promise<Blob> => (await totpQrcode({parseAs: 'blob'})).data as Blob,
		enabled: wanted,
		staleTime: Infinity,
	})
}

/** Two-factor codes: begun, confirmed with a first code, and turned off. */
export function useTotpChanges() {
	const queries = useQueryClient()
	const again = () => queries.invalidateQueries({queryKey: TOTP})
	const begin = useMutation({
		mutationFn: (password: string) => totpEnroll({body: {password}}),
		onSuccess: again,
	})
	const confirm = useMutation({
		mutationFn: (body: {passcode: string, password: string}) => totpEnable({body}),
		// As with a new password: every sign-in is over, this one too.
		onSuccess: () => sessionEnded('codes-on'),
	})
	const turnOff = useMutation({
		mutationFn: (body: {password: string, totp_passcode: string}) => totpDisable({body}),
		onSuccess: again,
	})
	return {begin, confirm, turnOff}
}

/** The person's sign-ins, the one last used first. */
export function useSessions() {
	return useQuery({
		queryKey: SESSIONS,
		queryFn: () => everyPage(async page => (await sessionsList({query: {page, per_page: PER_PAGE}})).data),
	})
}

/** Ends a sign-in on another device. */
export function useEndSession() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: (session: string) => sessionsDelete({path: {session}}),
		onSettled: () => queries.invalidateQueries({queryKey: SESSIONS}),
	})
}

/** Where the person's picture comes from. */
export function useAvatarProvider() {
	return useQuery({
		queryKey: [...AVATAR, 'provider'],
		queryFn: async () => (await userGetAvatarProvider()).data.avatar_provider ?? '',
	})
}

/** The person's picture as the server makes it. */
export function useAvatar(username: () => string | undefined) {
	return useQuery({
		queryKey: computed(() => [...AVATAR, 'picture', username()]),
		queryFn: async (): Promise<Blob> => (await avatarGet({path: {username: username() ?? ''}, query: {size: 96}, parseAs: 'blob'})).data as Blob,
		enabled: () => Boolean(username()),
		staleTime: Infinity,
	})
}

/** The picture: where it comes from, or one of the person's own. */
export function useAvatarChanges() {
	const queries = useQueryClient()
	const again = () => queries.invalidateQueries({queryKey: AVATAR})
	const from = useMutation({
		mutationFn: (provider: string) => userSetAvatarProvider({body: {avatar_provider: provider}}),
		onSuccess: again,
	})
	const upload = useMutation({
		mutationFn: (avatar: File) => userAvatarUpload({body: {avatar}}),
		onSuccess: again,
	})
	return {from, upload}
}

/** The tokens calendar apps sign in with. */
export function useCaldavTokens(wanted: () => boolean) {
	return useQuery({
		queryKey: CALDAV_TOKENS,
		queryFn: () => everyPage(async page => (await caldavTokensList({query: {page, per_page: PER_PAGE}})).data),
		enabled: wanted,
	})
}

/** A calendar app's token: made (it is readable once, in the answer), or taken back. */
export function useCaldavTokenChanges() {
	const queries = useQueryClient()
	const again = () => queries.invalidateQueries({queryKey: CALDAV_TOKENS})
	const create = useMutation({
		mutationFn: async () => (await caldavTokensCreate()).data,
		onSuccess: again,
	})
	const remove = useMutation({
		mutationFn: (id: number) => caldavTokensDelete({path: {id}}),
		onSettled: again,
	})
	return {create, remove}
}

/** The tokens other programs use the API with. */
export function useApiTokens() {
	return useQuery({
		queryKey: API_TOKENS,
		queryFn: () => everyPage(async page => (await tokensList({query: {page, per_page: PER_PAGE}})).data),
	})
}

/** What a token can be allowed: by area (tasks, lists), what can be done there. */
export function useApiRoutes(wanted: () => boolean) {
	return useQuery({
		queryKey: API_ROUTES,
		queryFn: async () => (await tokenRoutes()).data,
		enabled: wanted,
		staleTime: Infinity,
	})
}

/** A program's token: made (it is readable once, in the answer), or taken back. */
export function useApiTokenChanges() {
	const queries = useQueryClient()
	const again = () => queries.invalidateQueries({queryKey: API_TOKENS})
	const create = useMutation({
		mutationFn: async (body: ApiTokenWritable) => (await tokensCreate({body})).data,
		onSuccess: again,
	})
	const remove = useMutation({
		mutationFn: (id: number) => tokensDelete({path: {id}}),
		onSettled: again,
	})
	return {create, remove}
}
