import {type Note, noteOf, pathOf, type PushMessage, readMessage, type WorkerNews} from '@/worker/message'

// What the service worker does with a push and with a tap on a
// notification. It is given what it works with (the scope, the API), so
// that it runs in a test as it does in a browser.

/** An open page of the app, as the worker sees it. */
export interface Page {
	url: string
	focused?: boolean
	visibilityState?: string
	focus(): Promise<unknown>
	postMessage(news: WorkerNews): void
}

/** The worker's own surroundings. */
export interface Scope {
	show(note: Note): Promise<void>
	/** This app's open pages: not the classic app's, which is served beside it (ofApp). */
	pages(): Promise<Page[]>
	/** Opens the app at a path, in a new window. */
	open(path: string): Promise<unknown>
}

/** How a request from a notification ended. */
export type Outcome =
	| 'ok'
	/** The sign-in this browser subscribed in is over, or someone else is signed in here now. */
	| 'signed-out'
	/** The server said no: the task is gone, or may not be changed. */
	| 'refused'
	/** The server couldn't be reached, or failed. */
	| 'failed'

/**
 * What a notification's buttons ask of the server. `as` is the person the
 * notification was for, when it says: with someone else signed in here by
 * now, nothing is asked and it ends as signed out.
 */
export interface Api {
	done(task: number, as: number | undefined): Promise<Outcome>
	snooze(task: number, minutes: number, as: number | undefined): Promise<Outcome>
	/** Marks a notification of the list as read. */
	read(notification: number, as: number | undefined): Promise<Outcome>
	/**
	 * Lets go of the token it holds. A token is for one tap: by the next,
	 * someone else may be signed in here, and the worker isn't told.
	 */
	forget(): void
}

/** Whether an open page is this app's, and not the classic app's under /classic. */
export function ofApp(url: string): boolean {
	try {
		return !/^\/classic(\/|$)/.test(new URL(url).pathname)
	} catch {
		return false
	}
}

/** For how long Snooze puts a reminder off, in minutes. */
export const SNOOZE_MINUTES = 60

async function tell(scope: Scope, news: WorkerNews): Promise<void> {
	for (const page of await scope.pages()) {
		page.postMessage(news)
	}
}

/** A push came in: it is shown, always, and the open pages hear of it. */
export async function onPush(scope: Scope, text: string): Promise<void> {
	const message = readMessage(text)
	// The pages hear of it also where the browser can't show it.
	const shown = scope.show(noteOf(message))
	await tell(scope, {type: 'cria.push', message}).catch(() => undefined)
	await shown
}

/** Shows a path of the app: in a page that is open, or else in a new one. */
async function show(scope: Scope, path: string): Promise<void> {
	const pages = await scope.pages()
	const page = pages.find(each => each.focused) ?? pages.find(each => each.visibilityState === 'visible') ?? pages[0]
	if (!page) {
		await scope.open(path)
		return
	}
	// A browser may refuse the focus; the page shows the path either way.
	await page.focus().catch(() => undefined)
	page.postMessage({type: 'cria.open', path})
}

/** What is said when a button's request didn't go through. Tapping it opens the task. */
function failureOf(message: PushMessage, action: string, outcome: Exclude<Outcome, 'ok'>): Note {
	const what = action === 'done' ? 'checked off' : 'snoozed'
	const why: Record<typeof outcome, string> = {
		'signed-out': 'You are signed out of Cria in this browser, or someone else is signed in. Tap to open Cria.',
		'refused': 'The task is gone, or you may not change it. Tap to open Cria.',
		'failed': 'Cria couldn\'t be reached. Tap to open the task.',
	}
	return {
		title: `Not ${what}: ${message.title}`,
		options: {
			body: why[outcome],
			tag: `cria:failed:${message.task_id ?? ''}`,
			icon: '/icons/icon-192.png',
			badge: '/icons/icon-192.png',
			// Without buttons: the same request would end the same way.
			data: {type: message.type, title: message.title, task_id: outcome === 'failed' ? message.task_id : undefined},
			actions: [],
		},
	}
}

/**
 * A notification was tapped: on **Done** or **Snooze**, which are done
 * here without opening the app, or on the notification itself, which
 * opens what it is about. `data` is what the note was shown with.
 */
export async function onClick(scope: Scope, api: Api, action: string, data: unknown): Promise<void> {
	try {
		await tapped(scope, api, action, data)
	} finally {
		api.forget()
	}
}

async function tapped(scope: Scope, api: Api, action: string, data: unknown): Promise<void> {
	// As it was shown: read again, in case a note of an older worker is tapped.
	const message = readMessage(JSON.stringify(data ?? null))
	const task = message.task_id
	if ((action === 'done' || action === 'snooze') && task) {
		const outcome = action === 'done' ? await api.done(task, message.user_id) : await api.snooze(task, SNOOZE_MINUTES, message.user_id)
		if (outcome !== 'ok') {
			await scope.show(failureOf(message, action, outcome))
			return
		}
		// Dealt with: it isn't unread in the list any more. If that fails, it only stays marked.
		if (message.notification_id) {
			await api.read(message.notification_id, message.user_id)
		}
		await tell(scope, {type: 'cria.changed', task})
		return
	}
	// First, while the tap still counts as one: a browser opens a window only then.
	await show(scope, pathOf(message))
	if (message.notification_id && await api.read(message.notification_id, message.user_id) === 'ok') {
		await tell(scope, {type: 'cria.changed'})
	}
}
