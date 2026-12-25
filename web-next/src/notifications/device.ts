import {apiOrigin} from '@/client/apiUrl'
import {IN_APP} from '@/app/mode'
import type {AppPush} from '@/app/push'
import {knownOrigin} from '@/app/server'

// Push in this browser: whether it can, the service worker, and the
// browser's own subscription at its push service. What the server knows
// of it is the query module's business (client/queries/notifications.ts).

/** Whether this browser can get pushes here, and if not, why. */
export type Support =
	| 'ok'
	/** The page isn't served over https: browsers allow push only there. */
	| 'insecure'
	/** The browser has no push, or not for a site that isn't installed. */
	| 'unsupported'

/** Why notifications couldn't be turned on, in words for the person. */
export class NotTurnedOn extends Error {
	constructor(words: string) {
		super(words)
		this.name = 'NotTurnedOn'
	}
}

// The Android app gets its pushes another way than a browser's: through
// its native part (app/push.ts), which is made known here when the app
// starts. Where there is one, it answers in the browser's place.
let app: AppPush | undefined

export function setAppDevice(push: AppPush | undefined): void {
	app = push
}

/** The app's own pushes, when this is the app on a phone. */
export function appDevice(): AppPush | undefined {
	return app
}

export function pushSupport(): Support {
	if (app) {
		// A build made without a Firebase project has no pushes.
		return app.state().available ? 'ok' : 'unsupported'
	}
	// The app's build, run in a browser: no service worker is served with it.
	if (IN_APP) {
		return 'unsupported'
	}
	if (!window.isSecureContext) {
		return 'insecure'
	}
	return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window ? 'ok' : 'unsupported'
}

/** What the browser says about showing this site's notifications. "default" is not asked yet. */
export function permission(): NotificationPermission {
	if (app) {
		const answer = app.state().permission
		return answer === 'prompt' ? 'default' : answer
	}
	return pushSupport() === 'ok' ? Notification.permission : 'denied'
}

/**
 * The worker's address. The worker has no page to read the API's address
 * from, so it is told there when the API isn't on this origin.
 */
export function workerAddress(injected: string | undefined = knownOrigin(), pageOrigin: string = window.location.origin): string {
	const api = apiOrigin(injected, pageOrigin)
	return api === pageOrigin ? '/sw.js' : `/sw.js?api=${encodeURIComponent(api)}`
}

/** The bytes of a key written as base64url, as the server gives its own. */
export function keyBytes(key: string): Uint8Array<ArrayBuffer> {
	const padded = (key + '='.repeat((4 - key.length % 4) % 4)).replace(/-/g, '+').replace(/_/g, '/')
	return Uint8Array.from(atob(padded), char => char.charCodeAt(0))
}

function sameBytes(a: ArrayBuffer | null | undefined, b: Uint8Array): boolean {
	if (!a) {
		return false
	}
	const bytes = new Uint8Array(a)
	return bytes.length === b.length && bytes.every((byte, at) => byte === b[at])
}

/** A subscription of this browser, as the server takes it. */
export interface Subscribed {
	endpoint: string
	keys: {p256dh: string, auth: string}
}

function subscribed(subscription: PushSubscription): Subscribed {
	const {endpoint, keys} = subscription.toJSON()
	if (!endpoint || !keys?.p256dh || !keys.auth) {
		throw new Error('The browser gave a subscription without its keys.')
	}
	return {endpoint, keys: {p256dh: keys.p256dh, auth: keys.auth}}
}

/** The worker, registered when it isn't yet, and running. */
async function worker(): Promise<ServiceWorkerRegistration> {
	await navigator.serviceWorker.register(workerAddress())
	return navigator.serviceWorker.ready
}

/** This browser's subscription, if it has one. Asks for nothing. */
export async function subscriptionHere(): Promise<PushSubscription | null> {
	if (app || pushSupport() !== 'ok') {
		return null
	}
	return await (await navigator.serviceWorker.getRegistration('/'))?.pushManager.getSubscription() ?? null
}

/** The address of this browser's subscription: what the server lists it by. */
export async function endpointHere(): Promise<string | null> {
	if (app) {
		// Asked again: Android's settings, and the native part, change it behind the pages.
		return (await app.look()).endpoint
	}
	return (await subscriptionHere())?.endpoint ?? null
}

/**
 * Subscribes this browser with the server's key, and gives what the
 * server keeps of it. A subscription made with another key (the server's
 * keys were changed) is ended first: it can't be pushed to any more. The
 * browser must have said yes to notifications already.
 */
export async function subscribeHere(key: string): Promise<Subscribed> {
	const registration = await worker()
	const bytes = keyBytes(key)
	const held = await registration.pushManager.getSubscription()
	if (held) {
		if (sameBytes(held.options.applicationServerKey, bytes)) {
			return subscribed(held)
		}
		await held.unsubscribe()
	}
	return subscribed(await registration.pushManager.subscribe({userVisibleOnly: true, applicationServerKey: bytes}))
}

/** Ends this browser's subscription at its push service. Fine when there is none. */
export async function unsubscribeHere(): Promise<void> {
	if (app) {
		await app.turnOff()
		return
	}
	await (await subscriptionHere())?.unsubscribe()
}

/** Takes down the notifications of this site that are showing. Fine when there are none. */
export async function closeNotesHere(): Promise<void> {
	if (app) {
		await app.clear()
		return
	}
	if (pushSupport() !== 'ok') {
		return
	}
	for (const note of await (await navigator.serviceWorker.getRegistration('/'))?.getNotifications() ?? []) {
		note.close()
	}
}

/** Asks the person whether this site may show notifications, when that isn't settled. */
export async function askPermission(): Promise<NotificationPermission> {
	return Notification.permission === 'default' ? await Notification.requestPermission() : Notification.permission
}

/** Which browser a program says it is, or null when it names none of the ones known here. */
export function browserOf(agent: string): string | null {
	return /Edg\//.test(agent) ? 'Edge'
		: /OPR\//.test(agent) ? 'Opera'
			: /Firefox\//.test(agent) ? 'Firefox'
				: /Chrome\//.test(agent) ? 'Chrome'
					: /Safari\//.test(agent) ? 'Safari'
						: null
}

/** A name for this browser in the list of subscribed ones: "Firefox on Linux". */
export function browserLabel(agent: string = navigator.userAgent): string {
	const browser = browserOf(agent) ?? 'A browser'
	const system = /Android/.test(agent) ? 'Android'
		: /iPhone|iPad|iPod/.test(agent) ? 'iOS'
			: /Windows/.test(agent) ? 'Windows'
				: /Mac OS X/.test(agent) ? 'macOS'
					: /CrOS/.test(agent) ? 'ChromeOS'
						: /Linux/.test(agent) ? 'Linux'
							: ''
	return system ? `${browser} on ${system}` : browser
}

// Who turned notifications on in this browser. A subscription the server
// no longer has is made again only for them: never for whoever signs in
// here next.
const WANTED_BY = 'cria.push.user'

export function wantedBy(): number | null {
	try {
		const id = Number(localStorage.getItem(WANTED_BY))
		return Number.isInteger(id) && id > 0 ? id : null
	} catch {
		return null
	}
}

export function setWantedBy(user: number | null): void {
	try {
		if (user === null) {
			localStorage.removeItem(WANTED_BY)
		} else {
			localStorage.setItem(WANTED_BY, String(user))
		}
	} catch {
		// Storage is off: the subscription just isn't renewed by itself.
	}
}
