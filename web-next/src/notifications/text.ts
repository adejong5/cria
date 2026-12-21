import type {DatabaseNotification} from '@/client/generated/types.gen'
import {inert} from '@/notes/html'

// What a notification of the list says, and where it leads. The server
// stores each with what it is about (a task, a list, who did it); the
// sentence is written here.

/** A notification as the list shows it. */
export interface Said {
	id: number
	/** The sentence: "Robin assigned you Water the plants". */
	text: string
	/** More to read under it: a comment's text. */
	more?: string
	/** The task it is about, to open. */
	task?: number
	/** The list it is about, when it isn't about a task. */
	list?: number
	at: Date | null
	unread: boolean
}

type Fields = Record<string, unknown>

function fields(value: unknown): Fields {
	return typeof value === 'object' && value !== null ? value as Fields : {}
}

function text(value: unknown): string {
	return typeof value === 'string' ? value.trim() : ''
}

function id(value: unknown): number | undefined {
	return typeof value === 'number' && Number.isInteger(value) && value > 0 ? value : undefined
}

function nameOf(person: Fields): string {
	return text(person.name) || text(person.username) || 'Someone'
}

/** The server writes "never" as the year 1. */
function instant(value: unknown): Date | null {
	const at = new Date(text(value))
	return Number.isNaN(at.getTime()) || at.getUTCFullYear() < 1970 ? null : at
}

/** Whether a notification hasn't been read. */
export function isUnread(notification: DatabaseNotification): boolean {
	return instant(notification.read_at) === null
}

/** A comment's text without its markup, shortened. Taken apart where nothing of it runs or loads (notes/html.ts). */
function plain(html: string): string {
	// The end of a paragraph or a line is a space between its words and the next ones.
	const apart = html.replace(/<\/(p|div|li|h[1-6]|blockquote)>|<br\s*\/?>/gi, '$& ')
	const said = (inert(apart).content.textContent ?? '').replace(/\s+/g, ' ').trim()
	return said.length > 200 ? said.slice(0, 199) + '…' : said
}

/** What a notification says to the person with this id. */
export function sayNotification(notification: DatabaseNotification, me: number | undefined): Said {
	const about = fields(notification.notification)
	const task = fields(about.task)
	const list = fields(about.project)
	const doer = nameOf(fields(about.doer))
	const title = text(task.title) || 'a task'
	const said: Said = {
		id: notification.id ?? 0,
		text: '',
		at: instant(notification.created),
		unread: isUnread(notification),
	}
	const taskId = id(task.id)
	switch (notification.name) {
		case 'task.reminder':
			return {...said, text: `Reminder: ${title}`, task: taskId}
		case 'task.undone.overdue':
			return {...said, text: taskId ? `Overdue: ${title}` : 'You have overdue tasks', task: taskId}
		case 'task.comment':
			return {...said, text: about.mentioned === true ? `${doer} mentioned you in a comment on ${title}` : `${doer} commented on ${title}`, more: plain(text(fields(about.comment).comment)) || undefined, task: taskId}
		case 'task.mentioned':
			return {...said, text: `${doer} mentioned you in ${title}`, task: taskId}
		case 'task.assigned': {
			const assignee = fields(about.assignee)
			const who = id(assignee.id) === me ? 'you' : nameOf(assignee)
			return {...said, text: `${doer} assigned ${title} to ${who}`, task: taskId}
		}
		case 'task.created':
			return {...said, text: `${doer} added ${title}`, task: taskId}
		case 'task.deleted':
			// Nothing to open: the task is gone.
			return {...said, text: `${doer} deleted ${title}`}
		case 'project.created':
			return {...said, text: `${doer} made the list ${text(list.title) || 'without a name'}`, list: id(list.id)}
		case 'team.member.added': {
			const member = fields(about.member)
			const who = id(member.id) === me ? 'you' : nameOf(member)
			return {...said, text: `${doer} added ${who} to the team ${text(fields(about.team).name)}`.trim()}
		}
		case 'data.export.ready':
			return {...said, text: 'Your data export is ready to download in the classic app'}
		case 'api_token.expiring.week':
		case 'api_token.expiring.day': {
			const token = text(fields(about.api_token).title)
			return {...said, text: `Your API token ${token ? `“${token}” ` : ''}stops working in a ${notification.name === 'api_token.expiring.day' ? 'day' : 'week'}`}
		}
		default:
			return {...said, text: notification.name || 'A notification'}
	}
}

/** The kinds of notification, as the settings name them. Others show by the server's own name. */
const KINDS: Record<string, {name: string, about?: string}> = {
	'task.reminder': {name: 'Reminders', about: 'A task\'s reminder is due.'},
	'task.undone.overdue': {name: 'Overdue tasks', about: 'Once a day, at the time of your overdue reminders.'},
	'task.assigned': {name: 'Assignments', about: 'A task is given to you, or to someone else on a task you follow.'},
	'task.comment': {name: 'Comments', about: 'Someone comments on a task you follow.'},
	'task.mentioned': {name: 'Mentions', about: 'Someone mentions you in a task.'},
	'task.created': {name: 'New tasks', about: 'A task is added to a list you follow.'},
	'task.deleted': {name: 'Deleted tasks', about: 'A task you follow is deleted.'},
	'project.created': {name: 'New lists', about: 'A list is made where you follow.'},
	'team.member.added': {name: 'Teams', about: 'You are added to a team.'},
	'data.export.ready': {name: 'Data export', about: 'Your data export is ready.'},
	'api_token.expiring.week': {name: 'API tokens, a week ahead', about: 'An API token of yours stops working in a week.'},
	'api_token.expiring.day': {name: 'API tokens, a day ahead', about: 'An API token of yours stops working in a day.'},
}

/** A kind's name and what it is, for the settings. In the order above, then the others by name. */
export function kindsOf(types: Record<string, boolean>): {type: string, name: string, about?: string, on: boolean}[] {
	const order = Object.keys(KINDS)
	const rank = (type: string) => order.includes(type) ? order.indexOf(type) : order.length
	return Object.keys(types)
		.sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))
		.map(type => ({type, name: KINDS[type]?.name ?? type, about: KINDS[type]?.about, on: types[type] === true}))
}
