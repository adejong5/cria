import {apiOrigin} from '@/client/apiUrl'
import {workerApi} from '@/worker/api'
import {ofApp, onClick, onPush, type Page, type Scope} from '@/worker/handlers'

// Cria's service worker: it shows the server's pushes as notifications,
// and does what their buttons say. It answers no page loads and keeps no
// cache: the app is loaded from the server every time.
//
// Built by itself into /sw.js (vite.config.ts), apart from the app.

/** What an event lets the worker finish before the browser stops it. */
interface Waits {
	waitUntil(work: Promise<unknown>): void
}

/** The worker's global scope, as far as this file uses it. */
interface WorkerScope {
	location: {href: string, origin: string}
	registration: {showNotification(title: string, options: object): Promise<void>}
	clients: {
		matchAll(options: {type: 'window', includeUncontrolled: boolean}): Promise<(Page & {navigate(url: string): Promise<unknown>})[]>
		openWindow(url: string): Promise<unknown>
		claim(): Promise<void>
	}
	skipWaiting(): Promise<void>
	addEventListener(type: 'install', listener: (event: Waits) => void): void
	addEventListener(type: 'activate', listener: (event: Waits) => void): void
	addEventListener(type: 'push', listener: (event: Waits & {data: {text(): string} | null}) => void): void
	addEventListener(type: 'notificationclick', listener: (event: Waits & {action: string, notification: {data: unknown, close(): void}}) => void): void
}

const worker = self as unknown as WorkerScope

// Where the API is: the page that registered the worker says so in the
// worker's address, when it isn't this origin (notifications/device.ts).
const api = workerApi(apiOrigin(new URL(worker.location.href).searchParams.get('api') ?? '', worker.location.origin), navigator.locks)

const pages = () => worker.clients.matchAll({type: 'window', includeUncontrolled: true})
const scope: Scope = {
	show: note => worker.registration.showNotification(note.title, note.options),
	pages: async () => (await pages()).filter(page => ofApp(page.url)),
	open: path => worker.clients.openWindow(path),
}

worker.addEventListener('install', () => {
	void worker.skipWaiting()
})

worker.addEventListener('activate', event => {
	event.waitUntil((async () => {
		// The stock app used to be served at /, where it registered a worker
		// from /sw.js that answers page loads from its own cache. A browser
		// that has it gets this file as that worker's next version: its caches
		// go, and the pages it showed are loaded again, as this app. The stock
		// app, now under /classic/, names its caches after that path.
		const names = (await caches.keys()).filter(name => !name.includes('/classic/'))
		await Promise.all(names.map(name => caches.delete(name)))
		await worker.clients.claim()
		if (names.length > 0) {
			await Promise.all((await pages()).map(page => page.navigate(page.url).catch(() => undefined)))
		}
	})())
})

worker.addEventListener('push', event => {
	event.waitUntil(onPush(scope, event.data ? event.data.text() : ''))
})

worker.addEventListener('notificationclick', event => {
	event.notification.close()
	event.waitUntil(onClick(scope, api, event.action, event.notification.data))
})
