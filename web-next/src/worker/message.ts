// What the server pushes, and what the service worker and the pages of
// the app tell each other. Read by both: nothing here knows about a
// window or a worker.

/** A push, as the server writes it (pkg/cria/push). */
export interface PushMessage {
	/** The notification's name, like "task.reminder"; "cria.test" for a test. */
	type: string
	title: string
	body?: string
	task_id?: number
	notification_id?: number
	/** Who the push is for: nothing is done from it for anyone else. */
	user_id?: number
	/** The buttons to show: "done" and "snooze" on a task that is due. */
	actions?: string[]
}

/** The type of a test push. */
export const TEST = 'cria.test'

/** What a notification is shown with. */
export interface Note {
	title: string
	options: {
		body?: string
		/** A later note with the same tag takes the place of the one before. */
		tag: string
		icon: string
		badge: string
		data: PushMessage
		actions: {action: string, title: string}[]
	}
}

/** What the worker tells the open pages of the app. */
export type WorkerNews =
	/** A push came in. */
	| {type: 'cria.push', message: PushMessage}
	/** Something was changed from a notification: a task checked off or snoozed, a notification read. */
	| {type: 'cria.changed', task?: number}
	/** A notification was tapped: show this path. */
	| {type: 'cria.open', path: string}

/** An id as the server gives one, or undefined for anything else. */
export function idOf(value: unknown): number | undefined {
	return typeof value === 'number' && Number.isInteger(value) && value > 0 ? value : undefined
}

/**
 * Reads a push. What isn't a message of the server's is still shown, as a
 * plain note: a push that shows nothing counts against the site.
 */
export function readMessage(text: string): PushMessage {
	let read: unknown
	try {
		read = JSON.parse(text)
	} catch {
		read = null
	}
	const from: Record<string, unknown> = typeof read === 'object' && read !== null ? read as Record<string, unknown> : {}
	const title = typeof from.title === 'string' ? from.title.trim() : ''
	const body = typeof from.body === 'string' ? from.body.trim() : ''
	return {
		type: typeof from.type === 'string' ? from.type : '',
		title: title || 'Cria',
		body: body || (title ? undefined : 'You have a new notification.'),
		task_id: idOf(from.task_id),
		notification_id: idOf(from.notification_id),
		user_id: idOf(from.user_id),
		actions: Array.isArray(from.actions) ? from.actions.filter((each): each is string => typeof each === 'string') : undefined,
	}
}

/** The buttons a note can have, with what they say. */
const BUTTONS: Record<string, string> = {done: 'Done', snooze: 'Snooze'}

/** How a push is shown. */
export function noteOf(message: PushMessage): Note {
	return {
		title: message.title,
		options: {
			body: message.body,
			tag: message.notification_id ? `cria:${message.notification_id}` : `cria:${message.type}:${message.task_id ?? ''}`,
			icon: '/icons/icon-192.png',
			badge: '/icons/icon-192.png',
			data: message,
			// Buttons act on a task: without one there is nothing to press them for.
			actions: message.task_id
				? (message.actions ?? []).flatMap(action => BUTTONS[action] ? [{action, title: BUTTONS[action]}] : [])
				: [],
		},
	}
}

/** Where tapping a note leads, in the app. */
export function pathOf(message: PushMessage): string {
	if (message.task_id) {
		return `/tasks/${message.task_id}`
	}
	return message.type === TEST ? '/settings/notifications' : '/notifications'
}

/** Whether something a page was sent is news from the worker. */
export function isNews(data: unknown): data is WorkerNews {
	if (typeof data !== 'object' || data === null) {
		return false
	}
	const news = data as Record<string, unknown>
	switch (news.type) {
		case 'cria.push': return typeof news.message === 'object' && news.message !== null
		case 'cria.changed': return news.task === undefined || typeof news.task === 'number'
		// Only a path of this app: never an address somewhere else.
		case 'cria.open': return typeof news.path === 'string' && /^\/(?!\/)/.test(news.path)
		default: return false
	}
}
