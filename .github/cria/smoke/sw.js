// The service worker of the release smoke test's push page: it hands each
// push to the page that waits for it.
self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()))
self.addEventListener('push', event => {
	const text = event.data ? event.data.text() : ''
	event.waitUntil((async () => {
		const pages = await self.clients.matchAll({includeUncontrolled: true, type: 'window'})
		pages.forEach(page => page.postMessage({push: text}))
		await self.registration.showNotification('Cria smoke test', {body: text.slice(0, 80)})
	})())
})
