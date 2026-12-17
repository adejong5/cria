import {watch} from 'vue'
import {createRouter, createWebHistory, type RouteMeta, type RouteRecordRaw} from 'vue-router'
import {startSession, useSession} from '@/auth/session'
import {beforeSession, type Verdict, withSession} from '@/router/guard'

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
	{path: '/lists', name: 'lists', component: () => import('@/pages/ComingSoon.vue'), meta: {title: 'Lists'}},
	{path: '/about/look', name: 'look', component: () => import('@/pages/ComponentsPage.vue'), meta: {title: 'Look and feel'}},
	{path: '/more', name: 'more', component: () => import('@/pages/MorePage.vue'), meta: {title: 'More'}},
	{path: '/about', name: 'about', component: () => import('@/pages/AboutPage.vue'), meta: {title: 'About'}},
	{path: '/:rest(.*)*', name: 'not-found', component: () => import('@/pages/NotFound.vue'), meta: {title: 'Not found'}},
]

export const router = createRouter({
	history: createWebHistory(),
	routes,
})

const {signedIn, ending} = useSession()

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
		case 'classic':
			// Another app on this site, so a real page load. Replacing
			// keeps "back" from leading here again.
			window.location.replace(verdict.address)
			return false
	}
})

// The session ended while a screen was open: in another tab, or because the
// server no longer takes it.
// Where the end of a session leads, and nobody else decides it: after a
// sign-out here, to the sign-in page, which says so; after any other end, to
// the sign-in page and from there back to the page that was open.
watch(signedIn, now => {
	const at = router.currentRoute.value
	if (now || at.meta.public === true || at.matched.length === 0) {
		return
	}
	if (ending.value === 'signed-out') {
		void router.replace({name: 'login', query: {notice: 'signed-out'}})
		return
	}
	const verdict = withSession(at, false)
	if (verdict.go === 'to') {
		void router.replace(verdict.to)
	}
})

router.afterEach(to => {
	const title = screenTitle(to)
	document.title = title === '' ? 'Cria' : `${title} · Cria`
})
