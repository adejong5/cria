import {watch} from 'vue'
import {createRouter, createWebHistory, type RouteMeta, type RouteRecordRaw} from 'vue-router'
import {startSession, useSession} from '@/auth/session'
import {afterSession, beforeSession, type Verdict, withSession} from '@/router/guard'

/** The title of a screen, from its route. Empty when it has none. */
export function screenTitle(route: {meta: RouteMeta}): string {
	return route.meta.title ?? ''
}

/**
 * The app's screens. Addresses that have none here yet are the classic
 * app's (classic.ts): a task's (/tasks/12), which links and notifications
 * open, is one of them for now.
 *
 * Every screen needs a sign-in, except those marked `public`, which are
 * also the ones shown without the app's navigation around them (App.vue).
 */
export const routes: RouteRecordRaw[] = [
	{path: '/login', name: 'login', component: () => import('@/pages/auth/LoginPage.vue'), meta: {public: true, title: 'Sign in'}},
	{path: '/register', name: 'register', component: () => import('@/pages/auth/RegisterPage.vue'), meta: {public: true, title: 'Create an account'}},
	{path: '/get-password-reset', name: 'forgot-password', component: () => import('@/pages/auth/ForgotPasswordPage.vue'), meta: {public: true, title: 'Reset your password'}},
	{path: '/password-reset', name: 'reset-password', component: () => import('@/pages/auth/ResetPasswordPage.vue'), meta: {public: true, title: 'Set a new password'}},
	{path: '/confirm-email', name: 'confirm-email', component: () => import('@/pages/auth/ConfirmEmailPage.vue'), meta: {public: true, title: 'Confirm your email address'}},
	// Registered at the OpenID provider: this address never changes.
	{path: '/auth/openid/:provider', name: 'openid', component: () => import('@/pages/auth/OpenIdPage.vue'), meta: {public: true, title: 'Signing in'}},

	{path: '/', redirect: {name: 'today'}},
	{path: '/inbox', name: 'inbox', component: () => import('@/pages/ComingSoon.vue'), meta: {title: 'Inbox'}},
	{path: '/today', name: 'today', component: () => import('@/pages/ComingSoon.vue'), meta: {title: 'Today'}},
	{path: '/upcoming', name: 'upcoming', component: () => import('@/pages/ComingSoon.vue'), meta: {title: 'Upcoming'}},
	{path: '/lists', name: 'lists', component: () => import('@/pages/ListsPage.vue'), meta: {title: 'Lists'}},
	{path: '/lists/:id(\\d+)', name: 'list', component: () => import('@/pages/ListPage.vue'), meta: {title: 'List'}},
	{path: '/about/look', name: 'look', component: () => import('@/pages/ComponentsPage.vue'), meta: {title: 'Look and feel'}},
	{path: '/more', name: 'more', component: () => import('@/pages/MorePage.vue'), meta: {title: 'More'}},
	{path: '/about', name: 'about', component: () => import('@/pages/AboutPage.vue'), meta: {title: 'About'}},
	{path: '/:rest(.*)*', name: 'not-found', component: () => import('@/pages/NotFound.vue'), meta: {title: 'Not found'}},
]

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
