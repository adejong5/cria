import {nativeHere} from '@/app/native'
import {NotTurnedOn} from '@/notifications/device'

/**
 * Push notifications in the Android app. A browser gets its pushes
 * through a service worker (notifications/device.ts, worker/); the app
 * gets them through Firebase Cloud Messaging, in its native part
 * (android/app/src/main/java/app/cria/android/: Pushes, MessagingService,
 * Notes), which shows them itself, with their buttons, also while no page
 * of the app is open.
 */

/** How notifications stand on the phone, as the native part says. */
export interface PushState {
	/** Whether this build of the app can get pushes at all: it was built for a Firebase project. */
	available: boolean
	/** That project's id. Only a server set up for the same project reaches the app. */
	project: string | null
	/** Android's word on showing the app's notifications. "prompt": the person is yet to be asked. */
	permission: 'granted' | 'denied' | 'prompt'
	/** Whether the server has the app's subscription. */
	on: boolean
	/** What the server lists that subscription by. */
	endpoint: string | null
}

/** What the server said when it was told the app's token. */
export type Asked = 'on' | 'code-sent' | 'not-set-up' | 'signed-out' | 'failed'

/** The part of the app's native plugin that is about pushes (NativePlugin.java). */
export interface NativePush {
	pushState(): Promise<PushState>
	/** Asks the person where Android has them asked, and tells the server the app's token. `asked` is missing when it didn't get that far. */
	pushOn(): Promise<PushState & {asked?: Asked}>
	pushOff(): Promise<PushState>
	/** Takes down the notifications that are showing. */
	pushClear(): Promise<void>
	/** Whether a link carries the key the app's own notifications carry. */
	pushTapped(options: {key: string}): Promise<{ours: boolean}>
	addListener(name: 'news', hear: (news: unknown) => void): Promise<{remove: () => Promise<void>}>
}

/** How long the server's code may take to come back through Firebase. */
export const CODE_WAIT = 20_000

/** How turning notifications on in the app ended. */
export type AppTurnedOn = 'on' | 'denied' | 'unanswered'

/** The app's pushes, for the pages: what a browser's push is to them (notifications/device.ts). */
export interface AppPush {
	/** How things stood when last asked. */
	state(): PushState
	/** Asks again. */
	look(): Promise<PushState>
	/**
	 * Turns notifications on. Throws NotTurnedOn when the server can't
	 * push to this app, or couldn't be told.
	 */
	turnOn(serverProject: string): Promise<AppTurnedOn>
	/** As turnOn, for a person who turned them on before: asks them nothing, and says nothing. */
	keepOn(serverProject: string): Promise<void>
	turnOff(): Promise<void>
	clear(): Promise<void>
	/**
	 * Whether what opened the app was a notification of its own. Any app
	 * on the phone can open this one with a link; only the app's own
	 * notifications carry the key the native part made.
	 */
	own(opened: Opened): Promise<boolean>
	/** Hears what the native part tells the pages. Gives what stops it. */
	listen(hear: (news: unknown) => void): () => void
}

/** Over after so long, or never once `stopped` says nobody waits for it any more: its timer is taken down then. */
function pause(ms: number, stopped: AbortSignal): Promise<void> {
	return new Promise(resolve => {
		const timer = setTimeout(resolve, ms)
		stopped.addEventListener('abort', () => clearTimeout(timer), {once: true})
	})
}

export function appPush(native: NativePush, first: PushState, wait: (ms: number, stopped: AbortSignal) => Promise<void> = pause): AppPush {
	let state = first
	const keep = (next: PushState): PushState => {
		const {available, project, permission, on, endpoint} = next
		state = {available, project, permission, on, endpoint}
		return state
	}
	const look = async () => keep(await native.pushState())

	/** Whether the server pushes through the project this app was built for. */
	const reaches = (serverProject: string) => state.available && state.project !== null && serverProject === state.project

	/** The server sent a code to the app, which the native part sends back: until that is done. */
	async function confirmed(): Promise<boolean> {
		// The native part says when it is (NativePlugin.subscribed).
		let heard: () => void = () => undefined
		const subscribed = new Promise<void>(resolve => {
			heard = resolve
		})
		const waiting = new AbortController()
		const listening = native.addListener('news', news => {
			if (typeof news === 'object' && news !== null && (news as {type?: unknown}).type === 'cria.subscribed') {
				heard()
			}
		})
		try {
			await listening
			// It may have been done before anyone listened.
			if ((await look()).on) {
				return true
			}
			await Promise.race([subscribed, wait(CODE_WAIT, waiting.signal)])
			return (await look()).on
		} finally {
			// The wait is over, whichever way: its timer doesn't run on.
			waiting.abort()
			void listening.then(handle => handle.remove()).catch(() => undefined)
		}
	}

	return {
		state: () => state,
		look,
		async turnOn(serverProject) {
			if (!reaches(serverProject)) {
				throw new NotTurnedOn('This server isn\'t set up to send notifications to this app.')
			}
			const answer = await native.pushOn()
			keep(answer)
			if (answer.permission !== 'granted') {
				// Android asks twice at most: after that only its settings change it.
				return answer.permission === 'denied' ? 'denied' : 'unanswered'
			}
			switch (answer.asked) {
				case 'on':
					return 'on'
				case 'code-sent':
					// Not known to be on when the native part can't be asked, either.
					if (await confirmed().catch(() => false)) {
						return 'on'
					}
					// Not turned on, so not left half on either: a code that
					// comes late subscribes nothing behind the person's back.
					keep(await native.pushOff())
					throw new NotTurnedOn('The server\'s check didn\'t reach this phone. Check its connection, and try again in a moment.')
				case 'not-set-up':
					throw new NotTurnedOn('This server isn\'t set up to send notifications to this app.')
				case 'signed-out':
					throw new NotTurnedOn('You are signed out. Sign in, and try again.')
				default:
					throw new NotTurnedOn('Notifications couldn\'t be turned on. Check the phone\'s connection, and try again.')
			}
		},
		async keepOn(serverProject) {
			if (!reaches(serverProject) || state.permission !== 'granted') {
				return
			}
			// Granted already: nothing is asked. The server sends a code only for a token it doesn't have.
			const answer = await native.pushOn()
			keep(answer)
			if (answer.asked === 'code-sent') {
				await confirmed()
			}
		},
		async turnOff() {
			keep(await native.pushOff())
		},
		clear: () => native.pushClear(),
		async own(opened) {
			if (opened.key === undefined) {
				return false
			}
			try {
				return (await native.pushTapped({key: opened.key})).ours
			} catch {
				return false
			}
		},
		listen(hear) {
			const listening = native.addListener('news', hear)
			return () => void listening.then(handle => handle.remove()).catch(() => undefined)
		},
	}
}

/** The app's pushes where the app runs: on a phone, its native part; in a browser, none. */
export async function appPushHere(): Promise<AppPush | undefined> {
	const native = nativeHere()
	if (!native) {
		return undefined
	}
	try {
		return appPush(native, await native.pushState())
	} catch (error) {
		console.error('The app\'s notifications could not be asked about', error)
		return undefined
	}
}

/** What a tapped notification opens. */
export interface Opened {
	/** A path of the app. */
	path: string
	/** The notification it was about, to mark as read. */
	notification?: number
	/** What says the link is a notification's of this app: for the native part to check (AppPush.own). */
	key?: string
}

const OPEN_LINK = 'vikunja-cria://open?'

/**
 * Reads the link a tapped notification opens the app with (Notes.java).
 * Null for any other link, and for one that leads anywhere but where a
 * notification can: Android lets another app send the app a link too, and
 * the app has pages that act on what their address carries.
 */
export function openedBy(link: string): Opened | null {
	if (!link.startsWith(OPEN_LINK)) {
		return null
	}
	const carried = new URLSearchParams(link.slice(OPEN_LINK.length).split('#')[0])
	const path = carried.get('path') ?? ''
	// Only where a notification leads (PushMessage.path in the native
	// part): a task, the list of notifications, their settings. No other
	// page of the app, and nothing after the path.
	if (!/^\/(tasks\/[1-9][0-9]*|notifications|settings\/notifications)$/.test(path)) {
		return null
	}
	const opened: Opened = {path}
	const notification = Number(carried.get('notification'))
	if (Number.isInteger(notification) && notification > 0) {
		opened.notification = notification
	}
	const key = carried.get('key')
	if (key) {
		opened.key = key
	}
	return opened
}
