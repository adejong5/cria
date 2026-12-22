import type {RouteRecordRaw} from 'vue-router'

/**
 * The app's screens. Addresses that have none here yet are the classic
 * app's (classic.ts).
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

	// Linking a Google account ends here, with how it went: that is said where the link is.
	{path: '/', redirect: to => typeof to.query.google === 'string' ? {name: 'calendar-settings', query: {google: to.query.google}} : {name: 'today'}},
	{path: '/inbox', name: 'inbox', component: () => import('@/pages/ListPage.vue'), meta: {title: 'Inbox', needsPerson: true}},
	{path: '/today', name: 'today', component: () => import('@/pages/TodayPage.vue'), meta: {title: 'Today', needsPerson: true}},
	{path: '/upcoming', name: 'upcoming', component: () => import('@/pages/UpcomingPage.vue'), meta: {title: 'Upcoming', needsPerson: true}},
	{path: '/calendar', name: 'calendar', component: () => import('@/pages/CalendarPage.vue'), meta: {title: 'Calendar', needsPerson: true}},
	{path: '/settings', name: 'settings', component: () => import('@/pages/SettingsPage.vue'), meta: {title: 'Settings', needsPerson: true}},
	{path: '/settings/calendar', name: 'calendar-settings', component: () => import('@/pages/CalendarSettingsPage.vue'), meta: {title: 'Google Calendar'}},
	{path: '/notifications', name: 'notifications', component: () => import('@/pages/NotificationsPage.vue'), meta: {title: 'Notifications', needsPerson: true}},
	{path: '/settings/notifications', name: 'notification-settings', component: () => import('@/pages/NotificationSettingsPage.vue'), meta: {title: 'Notification settings', needsPerson: true}},
	{path: '/lists', name: 'lists', component: () => import('@/pages/ListsPage.vue'), meta: {title: 'Lists'}},
	{path: '/lists/:id(\\d+)', name: 'list', component: () => import('@/pages/ListPage.vue'), meta: {title: 'List', needsPerson: true}},
	{path: '/ask', name: 'ask', component: () => import('@/pages/AskPage.vue'), meta: {title: 'Ask', needsPerson: true}},
	{path: '/labels', name: 'labels', component: () => import('@/pages/LabelsPage.vue'), meta: {title: 'Labels', needsPerson: true}},
	{path: '/labels/:id(\\d+)', name: 'label', component: () => import('@/pages/LabelPage.vue'), meta: {title: 'Label', needsPerson: true}},
	{path: '/filters/:id(\\d+)', name: 'filter', component: () => import('@/pages/FilterPage.vue'), meta: {title: 'Filter', needsPerson: true}},
	// A task's own address, which links and notifications open. The task is a
	// panel beside whatever screen it was opened from (AppLayout); opened by
	// its address alone, that screen is Today.
	{path: '/tasks/:id(\\d+)', name: 'task', component: () => import('@/pages/TodayPage.vue'), meta: {title: 'Task', needsPerson: true}},
	{path: '/about/look', name: 'look', component: () => import('@/pages/ComponentsPage.vue'), meta: {title: 'Look and feel'}},
	{path: '/more', name: 'more', component: () => import('@/pages/MorePage.vue'), meta: {title: 'More'}},
	{path: '/about', name: 'about', component: () => import('@/pages/AboutPage.vue'), meta: {title: 'About'}},
	{path: '/:rest(.*)*', name: 'not-found', component: () => import('@/pages/NotFound.vue'), meta: {title: 'Not found'}},
]
