import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type InfiniteData, type QueryClient, useInfiniteQuery, useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {criaPushKey, criaPushSettingsRead, criaPushSubscriptionsCreate, criaPushSubscriptionsDelete, criaPushSubscriptionsList, criaPushTest, notificationsList, notificationsMarkAllRead, notificationsMarkRead, patchCriaPushSettingsRead} from '@/client/generated/sdk.gen'
import type {CriaPushSubscription, DatabaseNotification, PaginatedDatabaseNotification} from '@/client/generated/types.gen'
import {NOTIFICATIONS, oneKey, PUSH_HERE, PUSH_KEY, PUSH_KINDS, SUBSCRIPTIONS, TASKS} from '@/client/queries/keys'
import {appDevice, askPermission, browserLabel, closeNotesHere, endpointHere, permission, pushSupport, setWantedBy, type Subscribed, subscribeHere, unsubscribeHere, wantedBy} from '@/notifications/device'
import {isUnread} from '@/notifications/text'
import type {WorkerNews} from '@/worker/message'

// The person's notifications: the list the server keeps of them, and
// their pushes to this browser and the others.

type Pages = InfiniteData<PaginatedDatabaseNotification, number>

/** How often the list is asked for again while the app is open. A push to this browser asks at once. */
const ASK_EVERY = 60_000

/** A subscribed browser, as the settings list it. */
export type Subscription = CriaPushSubscription & {id: number}

/** The key of the list, a page at a time, and of its newest page by itself: both under the notifications' own. */
const LIST = [...NOTIFICATIONS, 'list'] as const
const NEWEST = [...NOTIFICATIONS, 'newest'] as const

/** The person's notifications, newest first, a page at a time. */
export function useNotifications() {
	const queries = useQueryClient()
	return useInfiniteQuery({
		queryKey: LIST,
		queryFn: async ({pageParam}) => {
			const page = (await notificationsList({query: {page: pageParam}})).data
			if (pageParam === 1) {
				// The newest page is what the count of unread ones reads: it isn't asked for twice.
				queries.setQueryData<PaginatedDatabaseNotification>(NEWEST, page)
			}
			return page
		},
		initialPageParam: 1,
		getNextPageParam: (last, _, page) => page < (last.total_pages ?? 1) ? page + 1 : undefined,
	})
}

/**
 * How many of the newest notifications are unread, for the mark beside
 * the way to them. Asked for by itself, one page, also by the clock: the
 * list, however far it was paged, is not asked for again each minute.
 * The server has no count of all that is unread, so `more` says when
 * there may be others: the whole page is unread and it isn't the last.
 */
export function useUnread(wanted: MaybeRefOrGetter<boolean> = true) {
	const newest = useQuery({
		queryKey: NEWEST,
		queryFn: async () => (await notificationsList({query: {page: 1}})).data,
		enabled: computed(() => toValue(wanted)),
		refetchInterval: ASK_EVERY,
		// Shown in more than one place: coming to another of them doesn't ask again.
		staleTime: ASK_EVERY,
	})
	return computed(() => {
		const items = newest.data.value?.items ?? []
		const count = items.filter(isUnread).length
		return {count, more: count > 0 && count === items.length && (newest.data.value?.total_pages ?? 1) > 1}
	})
}

/** How the server writes "not read". */
const NEVER = '0001-01-01T00:00:00Z'

/** Writes when notifications were read into what is held of them, list and count alike. */
function setRead(queries: QueryClient, which: (notification: DatabaseNotification) => boolean, at: string): void {
	const page = (held: PaginatedDatabaseNotification): PaginatedDatabaseNotification => ({...held, items: held.items?.map(each => which(each) ? {...each, read_at: at} : each)})
	queries.setQueryData<Pages>(LIST, held => held && {...held, pages: held.pages.map(page)})
	queries.setQueryData<PaginatedDatabaseNotification>(NEWEST, held => held && page(held))
}

/**
 * Marks notifications as read in what is held, and gives the ids of
 * those it marked: the ones to put back when the server refuses. Others
 * are not this change's to touch: one marked a moment before stays.
 */
function marked(queries: QueryClient, read: (notification: DatabaseNotification) => boolean): Set<number> {
	const ids = new Set<number>()
	setRead(queries, each => {
		if (each.id === undefined || !read(each) || !isUnread(each)) {
			return false
		}
		ids.add(each.id)
		return true
	}, new Date().toISOString())
	return ids
}

/**
 * Asks for the notifications again after news from outside this page (a
 * push, something done from a notification). One request does it: the
 * list's first page is the count's too (useNotifications).
 * - The list shows, on its first page: the list is asked for.
 * - The list shows further down: it is left where it is, and asked for
 *   again the next time it is opened; the count is asked for.
 * - The list doesn't show: what was loaded beyond its first page is let
 *   go, so that it isn't asked for page by page later; the count is
 *   asked for.
 */
async function again(queries: QueryClient): Promise<void> {
	const pages = queries.getQueryData<Pages>(LIST)?.pages.length ?? 0
	const lookedAt = (queries.getQueryCache().find({queryKey: LIST, exact: true})?.getObserversCount() ?? 0) > 0
	if (lookedAt && pages <= 1) {
		await queries.invalidateQueries({queryKey: LIST, exact: true})
		return
	}
	if (!lookedAt) {
		queries.setQueryData<Pages>(LIST, held => held && held.pages.length > 1
			? {pages: held.pages.slice(0, 1), pageParams: held.pageParams.slice(0, 1)}
			: held)
	}
	await Promise.all([
		queries.invalidateQueries({queryKey: LIST, exact: true, refetchType: 'none'}),
		queries.invalidateQueries({queryKey: NEWEST, exact: true}),
	])
}

/**
 * Marking notifications as read. It shows at once, in the list and in
 * the count, and what it marked is unread again when the server refuses. Only the
 * count is asked for again after: the list is as it shows.
 */
export function useNotificationChanges() {
	const queries = useQueryClient()
	const putBack = (_: unknown, __: unknown, ids: Set<number> | undefined) => {
		if (ids?.size) {
			setRead(queries, each => each.id !== undefined && ids.has(each.id), NEVER)
		}
	}
	const settled = () => queries.invalidateQueries({queryKey: NEWEST, exact: true})

	const read = useMutation({
		mutationFn: async (notification: number) => {
			await notificationsMarkRead({path: {notificationid: notification}, body: {read: true}})
		},
		onMutate: async notification => {
			await queries.cancelQueries({queryKey: NOTIFICATIONS})
			return marked(queries, each => each.id === notification)
		},
		onError: putBack,
		onSettled: settled,
	})

	const readAll = useMutation({
		mutationFn: async () => {
			await notificationsMarkAllRead()
		},
		onMutate: async () => {
			await queries.cancelQueries({queryKey: NOTIFICATIONS})
			return marked(queries, () => true)
		},
		onError: putBack,
		onSettled: settled,
	})

	return {read, readAll}
}

/**
 * A notification was tapped outside the pages (the Android app's own): it
 * is read. Never fails: when it can't be marked, it only stays unread.
 */
export async function readOutside(queries: QueryClient, notification: number): Promise<void> {
	try {
		await notificationsMarkRead({path: {notificationid: notification}, body: {read: true}})
	} catch {
		return
	}
	await again(queries)
}

/**
 * What the service worker says is taken up: a push means a new
 * notification, and what was done from a notification's buttons changed
 * a task.
 */
export function heardFromWorker(queries: QueryClient, news: Exclude<WorkerNews, {type: 'cria.open'}>): void {
	void again(queries)
	if (news.type === 'cria.changed' && news.task !== undefined) {
		void queries.invalidateQueries({queryKey: TASKS})
		void queries.invalidateQueries({queryKey: oneKey(news.task)})
	}
}

/**
 * `enabled` is whether the server pushes to where this runs: to browsers
 * with its key, to the Android app through the Firebase project the app
 * was built for.
 */
async function readKey(): Promise<{enabled: boolean, key: string, project: string}> {
	// The server's own `enabled` is about browsers alone: one that pushes
	// only through Firebase says false, and reaches the app all the same.
	const {enabled, public_key = '', fcm_project: project = ''} = (await criaPushKey()).data
	const key = enabled === true ? public_key : ''
	return {enabled: reachesHere(key, project), key, project}
}

/** Whether a server with this key and this Firebase project can push to where this runs. */
function reachesHere(key: string, project: string): boolean {
	const app = appDevice()
	if (!app) {
		// A browser subscribes with the server's key.
		return key !== ''
	}
	if (!app.state().available) {
		// A build of the app without pushes says so itself, whatever the server has.
		return key !== '' || project !== ''
	}
	// The app is reached through the one project it was built for.
	return project !== '' && project === app.state().project
}

/** Whether this server pushes here at all, with the key a browser subscribes with, and its Firebase project. */
export function usePushKey() {
	return useQuery({
		queryKey: PUSH_KEY,
		queryFn: readKey,
		// Set where the server is run: it doesn't change while the app is open.
		staleTime: Infinity,
	})
}

function isSubscription(subscription: CriaPushSubscription): subscription is Subscription {
	return typeof subscription.id === 'number'
}

async function readSubscriptions(): Promise<Subscription[]> {
	return ((await criaPushSubscriptionsList()).data ?? []).filter(isSubscription)
}

/** The browsers that get the person's pushes, the most recently used first. */
export function useSubscriptions() {
	return useQuery({queryKey: SUBSCRIPTIONS, queryFn: readSubscriptions})
}

/** The address of this browser's own subscription, or null: what the server's list knows it by. */
export function usePushHere() {
	return useQuery({
		queryKey: PUSH_HERE,
		queryFn: endpointHere,
		// The browser's own answer, which costs nothing to ask for again.
		staleTime: 0,
	})
}

/** Which kinds of notification are pushed, by the server's names for them. */
export function usePushKinds() {
	return useQuery({
		queryKey: PUSH_KINDS,
		queryFn: async () => (await criaPushSettingsRead()).data.types,
	})
}

/** How turning notifications on ended, when it didn't fail. */
export type TurnedOn =
	| 'on'
	/** The person, or the browser's settings, said no. */
	| 'denied'
	/** The browser's question was closed without an answer. */
	| 'unanswered'

/** Saves a subscription of this browser with the server, under this sign-in. */
async function save(subscription: Subscribed): Promise<void> {
	await criaPushSubscriptionsCreate({body: {...subscription, label: browserLabel()}})
}

/** Asks again which browsers are subscribed, and whether this one is. */
function refreshSubscriptions(queries: QueryClient): Promise<unknown> {
	return Promise.all([
		queries.invalidateQueries({queryKey: SUBSCRIPTIONS}),
		queries.invalidateQueries({queryKey: PUSH_HERE}),
	])
}

/** Changes to push: this browser on and off, another browser removed, a test, a kind on or off. */
export function usePushChanges() {
	const queries = useQueryClient()
	const refresh = () => refreshSubscriptions(queries)

	/** Turns notifications on in this browser, for the person with this id. The browser asks them first when it hasn't. */
	const turnOn = useMutation({
		mutationFn: async (user: number): Promise<TurnedOn> => {
			const {enabled, key, project} = await queries.fetchQuery({queryKey: PUSH_KEY, queryFn: readKey, staleTime: Infinity})
			if (!enabled) {
				throw new Error('This server doesn\'t send push notifications.')
			}
			const app = appDevice()
			if (app) {
				// The native part asks the person, and tells the server itself.
				const how = await app.turnOn(project)
				if (how === 'on') {
					setWantedBy(user)
				}
				return how
			}
			const answer = await askPermission()
			if (answer !== 'granted') {
				return answer === 'denied' ? 'denied' : 'unanswered'
			}
			await save(await subscribeHere(key))
			setWantedBy(user)
			return 'on'
		},
		onSettled: refresh,
	})

	/** Removes a subscribed browser. This one's own subscription ends at its push service too. */
	const remove = useMutation({
		mutationFn: async (subscription: Subscription) => {
			const here = await endpointHere()
			await criaPushSubscriptionsDelete({path: {id: subscription.id}})
			if (here !== null && here === subscription.endpoint) {
				setWantedBy(null)
				await unsubscribeHere()
			}
		},
		onSettled: refresh,
	})

	/** Sends a test to every subscribed browser, and says how many it reached. */
	const test = useMutation({
		mutationFn: async () => (await criaPushTest()).data,
		// A browser the push service says is gone was removed from the list.
		onSettled: refresh,
	})

	/** Turns one kind of notification on or off, and leaves the others as they are. */
	const setKind = useMutation({
		mutationFn: async ({type, on}: {type: string, on: boolean}) => {
			// A name in a JSON pointer: ~ and / are written as ~0 and ~1.
			const name = type.replace(/~/g, '~0').replace(/\//g, '~1')
			return (await patchCriaPushSettingsRead({body: [{op: 'add', path: `/types/${name}`, value: on}]})).data.types
		},
		mutationKey: [...PUSH_KINDS, 'set'],
		onMutate: async ({type, on}) => {
			await queries.cancelQueries({queryKey: PUSH_KINDS})
			const before = queries.getQueryData<Record<string, boolean>>(PUSH_KINDS)?.[type]
			queries.setQueryData<Record<string, boolean>>(PUSH_KINDS, held => held && {...held, [type]: on})
			return {before}
		},
		onError: (_, {type}, context) => {
			const before = context?.before
			if (before !== undefined) {
				queries.setQueryData<Record<string, boolean>>(PUSH_KINDS, held => held && {...held, [type]: before})
			}
		},
		// Asked for again once the last change has its answer: an answer from between two changes would undo the second for a moment.
		onSettled: () => queries.isMutating({mutationKey: [...PUSH_KINDS, 'set']}) === 1
			? queries.invalidateQueries({queryKey: PUSH_KINDS, exact: true})
			: undefined,
	})

	return {turnOn, remove, test, setKind}
}

/**
 * Keeps this browser subscribed for the person who turned notifications
 * on here: when the server no longer has its subscription (its keys were
 * changed, a new sign-in began, the push service dropped it), it is made
 * and saved again. Asks the person nothing, and says nothing when it
 * fails: the settings show how things stand.
 */
export async function keepSubscribed(queries: QueryClient, user: number): Promise<void> {
	if (wantedBy() !== user || pushSupport() !== 'ok' || permission() !== 'granted') {
		return
	}
	try {
		const {enabled, key, project} = await queries.fetchQuery({queryKey: PUSH_KEY, queryFn: readKey, staleTime: Infinity})
		if (!enabled) {
			return
		}
		const app = appDevice()
		if (app) {
			// As for a browser below: nothing is asked of Firebase or sent
			// to the server while the server has this app's subscription.
			const {on, endpoint} = await app.look()
			if (on && endpoint !== null) {
				const saved = await queries.fetchQuery({queryKey: SUBSCRIPTIONS, queryFn: readSubscriptions})
				if (saved.some(each => each.endpoint === endpoint)) {
					return
				}
			}
			// The server is told the app's token again: it answers with the
			// subscription it has, or has it made anew.
			await app.keepOn(project)
			// Whatever the server has now is what the settings show.
			await refreshSubscriptions(queries)
			return
		}
		const before = await endpointHere()
		// The one it has, unless that was made with other keys: then a new one.
		const subscription = await subscribeHere(key)
		// Read now, and kept for the settings to show.
		const saved = await queries.fetchQuery({queryKey: SUBSCRIPTIONS, queryFn: readSubscriptions})
		if (subscription.endpoint === before && saved.some(each => each.endpoint === before)) {
			return
		}
		await save(subscription)
		await refreshSubscriptions(queries)
	} catch {
		// Tried again the next time the app is opened.
	}
}

/**
 * Ends this browser's subscription as the person signs out: the server
 * stops pushing to it with the sign-in, and the browser's push service is
 * told too. Never fails: signing out goes on.
 */
export async function leavePush(): Promise<void> {
	setWantedBy(null)
	try {
		// What is still showing is theirs: its text, and its buttons, are not for whoever is here next.
		await closeNotesHere()
		await unsubscribeHere()
	} catch {
		// The server pushes nothing to it any more either way.
	}
}
