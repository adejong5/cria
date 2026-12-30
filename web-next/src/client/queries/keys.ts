import type {Query} from '@tanstack/vue-query'

// The keys that tasks are held under, apart from what asks for them: what
// changes something else that tasks hold a copy of (a label) asks for them
// again by these, without reading the module that reads it.

/** The key of every page of tasks that is held. */
export const TASKS = ['tasks'] as const

/** The key of everything held of one task by itself. */
export function oneKey(id: number | undefined): readonly ['task', number | undefined] {
	return ['task', id]
}

/** The key of a task's event in the calendar, as its panel holds it: under the task's own. */
export function eventKey(id: number | undefined) {
	return [...oneKey(id), 'event'] as const
}

/**
 * The key of the tasks a saved filter finds: every way they are asked
 * for, or the one through `view` (none: in the filter's own order).
 * `project` is the id the filter is listed under among the lists.
 */
export function foundKey(project: number | undefined, ...view: [number | undefined] | []) {
	return [...TASKS, 'filter', project, ...view] as const
}

/** Whether a key is of a saved filter's tasks. */
export function isFound(key: readonly unknown[]): boolean {
	return key[0] === TASKS[0] && key[1] === foundKey(undefined)[1]
}

/** The key of the open tasks with a label. */
export function labelledKey(label: number | undefined) {
	return [...TASKS, 'label', label] as const
}

/** Whether a key is of a label's tasks. */
export function isLabelled(key: readonly unknown[]): boolean {
	return key[0] === TASKS[0] && key[1] === labelledKey(undefined)[1]
}

/** The key of a list's departments; everything about them is held under it. */
export function departmentsKey(list: number | undefined) {
	return ['departments', list] as const
}

/** The key of which lists are stores. */
export const STORES = ['stores'] as const

/** The key of which department each open task of a list is in. */
export function placedKey(list: number | undefined) {
	return [...departmentsKey(list), 'tasks'] as const
}

/** The key of the department one task is in, as its panel holds it: under the task's own. */
export function taskDepartmentKey(task: number | undefined) {
	return [...oneKey(task), 'department'] as const
}

/** Whether a query is the department of one task. */
export function isTaskDepartment(query: Pick<Query, 'queryKey'>): boolean {
	const key = query.queryKey
	return key[0] === oneKey(undefined)[0] && key.length === 3 && key[2] === taskDepartmentKey(undefined)[2]
}

/** The key of the open tasks due in a week, in a time zone. */
export function weekKey(week: string, zone: string) {
	return [...TASKS, 'week', week, zone] as const
}

/** The key of the open tasks without a date. */
export const UNDATED = [...TASKS, 'undated'] as const

/** Whether a key is of the tasks without a date. */
export function isUndated(key: readonly unknown[]): boolean {
	return key[0] === TASKS[0] && key[1] === UNDATED[1]
}

/** The key of the person's link to Google; everything read through it is held under it. */
export const GOOGLE = ['google'] as const

/** The key of the calendars the linked Google account has. */
export const CALENDARS = [...GOOGLE, 'calendars'] as const

/** The key of the events of every week that is held. */
export const EVENTS = [...GOOGLE, 'events'] as const

/** The key of the events of one week, in a time zone. */
export function weekEventsKey(week: string, zone: string) {
	return [...EVENTS, week, zone] as const
}

/** The key of how many tasks a label is on. */
export function labelUseKey(label: number | undefined) {
	return ['label-use', label] as const
}

/** The key of a saved filter whole, with what it asks. */
export function filterKey(filter: number | undefined) {
	return ['filter', filter] as const
}

/** Whether a query is a task by itself: not what else is held under its key (its event). */
export function isOne(query: Pick<Query, 'queryKey'>): boolean {
	return query.queryKey[0] === oneKey(undefined)[0] && query.queryKey.length === 2
}

/** The key of the person's notifications, as the list holds them. */
export const NOTIFICATIONS = ['notifications'] as const

/** The key of everything about push: the server's key, the subscribed browsers, the kinds. */
export const PUSH = ['push'] as const

/** The key of whether this server pushes, and with which key. */
export const PUSH_KEY = [...PUSH, 'key'] as const

/** The key of the browsers that get the person's pushes. */
export const SUBSCRIPTIONS = [...PUSH, 'subscriptions'] as const

/** The key of this browser's own subscription: its address at the push service. */
export const PUSH_HERE = [...PUSH, 'here'] as const

/** The key of which kinds of notification are pushed. */
export const PUSH_KINDS = [...PUSH, 'kinds'] as const

/** The person's own settings: what isn't part of who is signed in (auth/session.ts). */
export const ACCOUNT = ['account'] as const

/** The time zones the server knows. */
export const TIMEZONES = [...ACCOUNT, 'timezones'] as const

/** The sign-ins of the person, one per device. */
export const SESSIONS = [...ACCOUNT, 'sessions'] as const

/** Whether two-factor codes are on. */
export const TOTP = [...ACCOUNT, 'totp'] as const

/** The picture for setting two-factor codes up. */
export const TOTP_PICTURE = [...TOTP, 'picture'] as const

/** Where the person's picture comes from, and the picture. */
export const AVATAR = [...ACCOUNT, 'avatar'] as const

/** The tokens for calendar apps. */
export const CALDAV_TOKENS = [...ACCOUNT, 'caldav'] as const

/** The tokens for other programs, and what one can be allowed. */
export const API_TOKENS = [...ACCOUNT, 'tokens'] as const
export const API_ROUTES = [...ACCOUNT, 'routes'] as const
