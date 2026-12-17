import {watch} from 'vue'
import {createRouter, createWebHistory, type RouteMeta} from 'vue-router'
import {startSession, useSession} from '@/auth/session'
import {afterSession, beforeSession, type Verdict, withSession} from '@/router/guard'
import {routes} from '@/router/routes'

/** The title of a screen, from its route. Empty when it has none. */
export function screenTitle(route: {meta: RouteMeta}): string {
	return route.meta.title ?? ''
}

export {routes}

export const router = createRouter({
	history: createWebHistory(),
	routes,
})

const {signedIn, ending, providerSignOut} = useSession()

router.beforeEach(async to => {
	let verdict: Verdict = beforeSession(to)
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
			// Another app on this site, so a real page load. Replacing
			// keeps "back" from leading here again.
			window.location.replace(verdict.address)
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
		window.location.replace(verdict.address)
	}
})

router.afterEach(to => {
	const title = screenTitle(to)
	document.title = title === '' ? 'Cria' : `${title} · Cria`
})
