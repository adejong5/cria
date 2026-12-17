import {createRouter, createWebHistory, type RouteRecordRaw} from 'vue-router'
import AppLayout from '@/layouts/AppLayout.vue'
import {classicAddress} from '@/router/classic'

/** The title of a screen, from its route. Empty when it has none. */
export function screenTitle(route: {meta: Record<PropertyKey, unknown>}): string {
	return typeof route.meta.title === 'string' ? route.meta.title : ''
}

/**
 * The app's screens. Addresses that have none here yet are the classic
 * app's (classic.ts): a task's (/tasks/12), which links and notifications
 * open, is one of them for now.
 */
export const routes: RouteRecordRaw[] = [
	{
		path: '/',
		component: AppLayout,
		children: [
			{path: '', redirect: {name: 'today'}},
			{path: 'inbox', name: 'inbox', component: () => import('@/pages/ComingSoon.vue'), meta: {title: 'Inbox'}},
			{path: 'today', name: 'today', component: () => import('@/pages/ComingSoon.vue'), meta: {title: 'Today'}},
			{path: 'upcoming', name: 'upcoming', component: () => import('@/pages/ComingSoon.vue'), meta: {title: 'Upcoming'}},
			{path: 'lists', name: 'lists', component: () => import('@/pages/ComingSoon.vue'), meta: {title: 'Lists'}},
			{path: 'about/look', name: 'look', component: () => import('@/pages/ComponentsPage.vue'), meta: {title: 'Look and feel'}},
			{path: 'about', name: 'about', component: () => import('@/pages/AboutPage.vue'), meta: {title: 'About'}},
			{path: ':rest(.*)*', name: 'not-found', component: () => import('@/pages/NotFound.vue'), meta: {title: 'Not found'}},
		],
	},
]

export const router = createRouter({
	history: createWebHistory(),
	routes,
})

router.beforeEach(to => {
	const classic = classicAddress(to.path, to.fullPath)
	if (classic === null) {
		return true
	}
	// Another app on this site, so a real page load. Replacing keeps "back"
	// from leading here again.
	window.location.replace(classic)
	return false
})

router.afterEach(to => {
	const title = screenTitle(to)
	document.title = title === '' ? 'Cria' : `${title} · Cria`
})
