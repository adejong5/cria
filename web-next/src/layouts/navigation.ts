/** The main screens, in the order the navigation shows them. */
export const navigation = [
	{name: 'inbox', label: 'Inbox', icon: 'M4 13l3-8h10l3 8v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-5zm0 0h5a3 3 0 0 0 6 0h5'},
	{name: 'today', label: 'Today', icon: 'M5 6h14a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1zm3-3v4m8-4v4M9 14l2 2 4-4'},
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

/** On a phone, the way to everything the sidebar has below the main screens. */
const more = {name: 'more', label: 'More', icon: 'M5 12h.01M12 12h.01M19 12h.01'} as const

/** The navigation at the bottom of a phone's screen. */
export const phoneNavigation = [...navigation, more] as const

/** The mark of asking a question about one's tasks: on the buttons that open it. */
export const ASK = 'M5 5h14a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1h-7l-4 4v-4H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1zM10 9a2 2 0 1 1 3 1.7c-.6.4-1 .8-1 1.3m0 2h.01'
