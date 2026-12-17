// Retires the service worker of the stock app.
//
// The stock app used to be served at /, where it registered a worker from
// /sw.js that answers page loads from its own cache. A browser that has it
// would keep showing the stock app here. The browser asks for /sw.js again to
// see whether the worker changed; this is that change: it removes the old
// worker's caches and itself, and loads the open pages again.
//
// This app registers no worker yet. Its own, for push notifications, takes
// this file's place.
self.addEventListener('install', () => self.skipWaiting())

self.addEventListener('activate', event => {
	event.waitUntil((async () => {
		// The stock app, now under /classic/, names its caches after that path.
		const names = await caches.keys()
		await Promise.all(names.filter(name => !name.includes('/classic/')).map(name => caches.delete(name)))
		await self.registration.unregister()
		const pages = await self.clients.matchAll({type: 'window'})
		await Promise.all(pages.map(page => page.navigate(page.url).catch(() => undefined)))
	})())
})
