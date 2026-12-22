import {computed, type ComputedRef} from 'vue'
import {useAi} from '@/client/queries/ai'

/** The main screens, in the order the navigation shows them. */
export const navigation = [
	{name: 'inbox', label: 'Inbox', icon: 'M4 13l3-8h10l3 8v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-5zm0 0h5a3 3 0 0 0 6 0h5'},
	{name: 'today', label: 'Today', icon: 'M5 6h14a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1zm3-3v4m8-4v4M9 14l2 2 4-4'},
	{name: 'upcoming', label: 'Upcoming', icon: 'M5 6h14a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1zm3-3v4m8-4v4M4 11h16'},
	{name: 'calendar', label: 'Calendar', icon: 'M5 6h14a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1zm3-3v4m8-4v4M4 11h16M9 11v9m6-9v9'},
	{name: 'lists', label: 'Lists', icon: 'M8 7h12M8 12h12M8 17h12M4 7h.01M4 12h.01M4 17h.01'},
] as const

/** What the sidebar has below the main screens, and the More page on a phone. */
export const secondaryNavigation = [
	{name: 'notifications', label: 'Notifications'},
	{name: 'labels', label: 'Labels'},
	{name: 'settings', label: 'Settings'},
	{name: 'about', label: 'About'},
] as const

/** Asking a question about one's tasks: shown where the server has a language model that answers. */
const ask = {name: 'ask', label: 'Ask'} as const

/** What the sidebar has below the main screens, with what this server can do besides. */
export function useSecondaryNavigation(): ComputedRef<ReadonlyArray<{name: string, label: string}>> {
	const {ready} = useAi()
	return computed(() => ready.value ? [ask, ...secondaryNavigation] : secondaryNavigation)
}

/** On a phone, the way to everything the sidebar has below the main screens. */
const more = {name: 'more', label: 'More', icon: 'M5 12h.01M12 12h.01M19 12h.01'} as const

/** The navigation at the bottom of a phone's screen. */
export const phoneNavigation = [...navigation, more] as const
