import {watch} from 'vue'
import {createRouter, createWebHistory, type RouteMeta} from 'vue-router'
import {startSession, useSession} from '@/auth/session'
import {IN_APP} from '@/app/mode'
import {openOutside} from '@/app/outside'
import {serverAddress} from '@/app/server'
import {afterSession, beforeSession, type Verdict, withServer, withSession} from '@/router/guard'
import {routes} from '@/router/routes'

/** The title of a screen, from its route. Empty when it has none. */
export function screenTitle(route: {meta: RouteMeta}): string {
	return route.meta.title ?? ''
}

export const router = createRouter({
	history: createWebHistory(),
	routes,
})

const {signedIn, ending, providerSignOut} = useSession()

/**
 * Leaves this app for an address: another app on this site (the classic
 * app), or another site. A real page load in a browser, where replacing
 * keeps "back" from leading here again. The Android app has no classic app
 * in it: there the address is the server's, and opens in a browser on top.
 */
function away(address: string): void {
	if (IN_APP) {
		openOutside(address.startsWith('/') ? serverAddress() + address : address)
		return
	}
	window.location.replace(address)
}

router.beforeEach(async to => {
	let verdict: Verdict = IN_APP ? withServer(to, serverAddress()) : {go: 'on'}
	if (verdict.go === 'on') {
		verdict = beforeSession(to)
	}
	if (verdict.go === 'on') {
		await startSession()
		verdict = withSession(to, signedIn.value)
	}
	switch (verdict.go) {
		case 'on':
			return true
		case 'to':
			return verdict.to
		case 'away':
			away(verdict.address)
			return false
	}
})

// A session began or ended while a screen was open, here or in another tab.
// Where that leads is decided here and nowhere else: a sign-in page sends
// its visitor on once they are signed in (withSession), and the end of a
// session leads to signing in (afterSession).
watch(signedIn, now => {
	const at = router.currentRoute.value
	if (at.matched.length === 0) {
		return
	}
	const verdict = now ? withSession(at, true) : afterSession(at, ending.value, providerSignOut.value)
	if (verdict.go === 'to') {
		void router.replace(verdict.to)
	} else if (verdict.go === 'away') {
		away(verdict.address)
		if (IN_APP) {
			// The app itself stays open under the browser: at its sign-in screen.
			void router.replace({name: 'login', query: {notice: 'signed-out'}})
		}
	}
})

router.afterEach(to => {
	const title = screenTitle(to)
	document.title = title === '' ? 'Cria' : `${title} · Cria`
})
