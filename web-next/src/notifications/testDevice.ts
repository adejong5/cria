import {vi} from 'vitest'
import {keyBytes} from '@/notifications/device'

// For tests: a browser that can get pushes, as far as the app asks it.
// What it has (its permission, its subscription) is the test's to set
// and to read.

export interface Device {
	/** What the browser says about notifications. */
	permission: NotificationPermission
	/** What the person answers when the browser asks them. */
	answers: NotificationPermission
	/** The subscription it has: its address and the key it was made with. */
	subscription: {endpoint: string, key: string} | null
	/** How many subscriptions it has made. */
	made: number
	/** The addresses workers were registered at. */
	registered: string[]
	/** Whether a worker is registered. */
	hasWorker: boolean
	/** The titles of the notifications that are showing. */
	notes: string[]
	/** Whether subscribing fails. */
	refuses?: boolean
	/** Sends the pages what a worker would. */
	say(news: unknown): void
}

function keyOf(bytes: Uint8Array): string {
	return btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

/** Makes this test's browser one that can get pushes. Undone by vi.unstubAllGlobals(). */
export function standInDevice(start: Partial<Device> = {}): Device {
	const listeners = new Set<(event: MessageEvent) => void>()
	const device: Device = {
		permission: 'default',
		answers: 'granted',
		subscription: null,
		made: 0,
		registered: [],
		hasWorker: false,
		notes: [],
		say: news => listeners.forEach(listener => listener(new MessageEvent('message', {data: news}))),
		...start,
	}
	const subscription = () => device.subscription && {
		endpoint: device.subscription.endpoint,
		options: {applicationServerKey: keyBytes(device.subscription.key).buffer},
		toJSON: () => ({endpoint: device.subscription?.endpoint, keys: {p256dh: 'p256dh-of-the-browser', auth: 'auth-of-the-browser'}}),
		unsubscribe: async () => {
			device.subscription = null
			return true
		},
	}
	const registration = {
		getNotifications: async () => device.notes.map(title => ({
			title,
			close: () => {
				device.notes = device.notes.filter(each => each !== title)
			},
		})),
		pushManager: {
			getSubscription: async () => subscription(),
			subscribe: async ({applicationServerKey}: {applicationServerKey: Uint8Array}) => {
				if (device.refuses) {
					throw new Error('The push service can\'t be reached.')
				}
				device.made++
				device.subscription = {endpoint: `https://push.example.com/send/${device.made}`, key: keyOf(applicationServerKey)}
				return subscription()
			},
		},
	}
	vi.stubGlobal('isSecureContext', true)
	vi.stubGlobal('PushManager', class {})
	vi.stubGlobal('Notification', {
		get permission() {
			return device.permission
		},
		requestPermission: async () => {
			device.permission = device.answers
			return device.permission
		},
	})
	Object.defineProperty(navigator, 'serviceWorker', {
		configurable: true,
		value: {
			register: async (address: string) => {
				device.registered.push(address)
				device.hasWorker = true
				return registration
			},
			get ready() {
				return Promise.resolve(registration)
			},
			getRegistration: async () => device.hasWorker ? registration : undefined,
			addEventListener: (_: string, listener: (event: MessageEvent) => void) => listeners.add(listener),
			removeEventListener: (_: string, listener: (event: MessageEvent) => void) => listeners.delete(listener),
		},
	})
	return device
}

/** As a browser without push: after a test that had one. */
export function removeDevice(): void {
	Reflect.deleteProperty(navigator, 'serviceWorker')
}
