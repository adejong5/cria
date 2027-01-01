import {vi} from 'vitest'
import {json, problem} from '@/client/testAnswers'
import {accountAnswer, type StoredAccount} from '@/settings/testAccount'

// For tests: a server with tasks in lists, that filters, orders and pages
// them the way the real one does for what the app asks, takes changes, and
// remembers what it was sent.

export interface StoredTask {
	id: number
	title: string
	project_id: number
	done?: boolean
	done_at?: string
	due_date?: string
	start_date?: string
	end_date?: string
	reminders?: unknown[] | null
	priority?: number
	position?: number
	description?: string
	comment_count?: number
	labels?: {id: number, title: string, hex_color?: string}[]
	assignees?: {id: number, username: string, name?: string}[]
	attachments?: unknown[]
	related_tasks?: Record<string, {done?: boolean}[]>
	repeat_after?: number
	repeat_mode?: number
	created?: string
	updated?: string
	created_by?: {id: number, username: string, name?: string}
	/** In the trash. */
	deleted?: boolean
}

export interface StoredSchedule {
	has_time?: boolean
	timezone?: string
	rrule?: string
	repeat_from?: 'due' | 'completion'
	/** Whether the rule gives no next date. Left out (undefined): the server hasn't worked it out. */
	rule_stalled?: boolean
}

export interface StoredList {
	id: number
	title: string
	max_permission: number
	views?: {id: number, view_kind: string}[]
	hex_color?: string
	is_archived?: boolean
}

export interface World {
	/** The person's time zone. */
	zone?: string
	/** The day the person's weeks start on: 0 is Sunday. Monday unless said. */
	weekStart?: number
	/** The person's quick-add shortcuts, as the classic app's setting has them. */
	style?: string
	inbox?: number
	lists: StoredList[]
	tasks: StoredTask[]
	schedules?: Record<number, StoredSchedule>
	/** For how many more answers the server hasn't worked out whether a rule gives a next date. Counted down. */
	unsettledFor?: number
	/** The labels there are. */
	labels?: {id: number, title: string, hex_color?: string, description?: string, created_by?: {id: number, username?: string, name?: string}}[]
	/** The person's saved filters. The server lists each among the lists, under an id below -1. */
	filters?: StoredFilter[]
	/** Who can see each list, by the list's id: the people its tasks can be given to. */
	people?: Record<number, {id: number, username: string, name?: string}[]>
	/** Holds back the answer to asking for this path, with this filter, for as long as the promise it gives takes. */
	holds?: (path: string, filter: string) => Promise<void> | undefined
	/** How many tasks a page has. */
	perPage?: number
	/** Holds back the answer to a change (never a GET) for as long as the promise it gives takes. */
	holdsChange?: (path: string, body: unknown) => Promise<void> | undefined
	/** Whether a change (never a GET) to this path is refused. Asked once for each change. */
	refuses?: (path: string, method: string) => boolean
	/** Whether asking for this path, with this filter, fails on the server's side. */
	fails?: (path: string, filter: string) => boolean
	/** The files of each task, by the task's id. */
	attachments?: Record<number, StoredAttachment[]>
	/** The server's limit for a file, in its own words. "20MB" unless said. */
	maxFileSize?: string
	/** Whether the server has attachments turned off. */
	noAttachments?: boolean
	/** Holds back an upload before any of it reaches the server, for as long as the promise it gives takes. */
	holdsUpload?: () => Promise<void> | undefined
	/** The attachments, by id, that say they are pictures and that the server can't read as one. */
	unreadable?: number[]
	/** How many times the server is too busy to make a picture's small copy, before it does. */
	busyPreviews?: number
	/** Holds back the server's answer to an upload once all of it has gone and is stored. */
	holdsSaved?: () => Promise<void> | undefined
	/** The comments of each task, by the task's id, oldest first. */
	comments?: Record<number, StoredComment[]>
	/** The tasks each task is a subtask of, by the subtask's id. */
	parents?: Record<number, number[]>
	/** The departments of the lists that are stores. */
	departments?: StoredDepartment[]
	/** The department each task is in, by the task's id. */
	inDepartment?: Record<number, number>
	/** The department an item name was last put in, by "list:item". */
	remembered?: Record<string, number>
	/** What the server's language model picks for an item name the list remembers nothing for: a department's id. */
	guesses?: Record<string, number>
	/**
	 * The server's language model: whether it answers, and what it reads a
	 * sentence as (the fields it names; the rest are as if nothing was said).
	 * `hears` is what its speech-to-text writes down of any clip: without it
	 * the server has none.
	 * Without one the server has no AI, and being asked about it isn't noted in `asked`.
	 */
	ai?: {
		ready: boolean
		reads?: (text: string, list: number | undefined, zone: string | undefined) => Record<string, unknown>
		hears?: string
		/** What it answers to a question: the text, and the tasks that is about. */
		answers?: (question: string) => {answer: string, tasks?: Record<string, unknown>[]}
		/** The model makes nothing of a question. */
		baffled?: boolean
		/** How many times it first says a time is being found already. */
		busy?: number
		/** The times it finds for a task, and whose calendar it couldn't look at. */
		finds?: (task: number, zone: string | undefined) => {slots: {start: string, end: string, reason?: string}[], calendars_missing?: string[], not_sharing?: string[], until_due?: boolean}
		/** The person's hours, as the server has them. Left out: what someone who saved none has. */
		hours?: Record<string, unknown>
		/** How long the model guessed tasks take, in minutes by the task's id, or 'none' for a thing to buy. Left out: a server that estimates nothing. */
		estimates?: Record<number, number | 'none'>
		/** Whether the person wants their tasks estimated. Left out: they do. */
		estimatesWanted?: boolean
	}
	/** The state of each task's calendar event, by the task's id. */
	events?: Record<number, {state: string, link?: string, user_id?: number}>
	/** The person's Google account, as the server has it. Left out: this server can't link any. */
	google?: StoredGoogle
	/** The person's notifications, newest first. */
	notifications?: StoredNotification[]
	/** The person and their settings, beyond the ones above (settings/testAccount.ts). */
	account?: StoredAccount
	/** Push, as the server has it. Left out: this server sends none. */
	push?: StoredPush
}

/** A notification as the stand-in server keeps it. */
export interface StoredNotification {
	id: number
	name: string
	notification: unknown
	created: string
	/** Left out: unread. */
	read_at?: string
}

/** Push, as the stand-in server has it. */
export interface StoredPush {
	/** The browsers subscribed. */
	subscriptions?: {id: number, endpoint: string, label?: string, created?: string, kind?: string}[]
	/** Which kinds are pushed. */
	types?: Record<string, boolean>
	/** What a test is answered with: the counts, or the status it is refused with. */
	test?: {sent: number, failed: number, removed: number} | number
	/** The Firebase project the server pushes to the Android app through. Left out: none, and browsers get the key. */
	project?: string
	/** With a project: the server has a key for browsers as well. */
	browsersToo?: boolean
}

/** The key the stand-in server gives browsers to subscribe with. */
export const STAND_IN_VAPID_KEY = 'BPushKeyOfTheStandInServerAA'

/** A Google account's link, calendars and events as the stand-in server keeps them. */
export interface StoredGoogle {
	/** The address of the linked account. Left out: none is linked. */
	email?: string
	/** Google stopped accepting the link. */
	needsRelink?: boolean
	calendars?: {id: string, name: string, color?: string, primary?: boolean, shown?: boolean, access_role?: string}[]
	events?: StoredEvent[]
	/** The calendars whose events are missing, and why. */
	failed?: {calendar_id: string, reason: 'not_found' | 'unavailable' | 'truncated'}[]
	/** What asking for events is answered with, in place of them: 429, 502. */
	eventsStatus?: number
	/** The server's code for why the calendars can't be listed, in place of them: 90023, 90028. */
	calendarsCode?: number
	/** Whether Google can't be reached to end the link. */
	keepsLink?: boolean
}

/** An event of a calendar as the stand-in server keeps it. */
export interface StoredEvent {
	id: string
	calendar_id: string
	title: string
	start: string
	end: string
	all_day?: boolean
	task_id?: number
	link?: string
	location?: string
}

/** A store's department as the stand-in server keeps it. */
export interface StoredDepartment {
	id: number
	project_id: number
	title: string
	position: number
}

/** As the server reads a title as an item name: "Eggs" and "egg" are one. */
function itemOf(title: string): string {
	return title.trim().toLowerCase().replace(/s$/, '')
}

/** A saved filter as the stand-in server keeps it. */
export interface StoredFilter {
	id: number
	title: string
	description?: string
	is_favorite?: boolean
	filters: {filter: string, sort_by?: string[], order_by?: string[]}
	/** Its list view was deleted. One that has it: the view's id is the filter's plus 500. */
	noView?: boolean
}

/** An attachment as the stand-in server keeps it. */
export interface StoredAttachment {
	id: number
	task_id: number
	file: {id: number, name: string, mime: string, size: number}
	created_by?: {id: number, username: string, name?: string}
	created?: string
}

/** The files a request carries. They come by XMLHttpRequest, which the app uploads with to say how far it is. */
const carried = new WeakMap<Request, File[]>()

/** A comment as the stand-in server keeps it. */
export interface StoredComment {
	id: number
	comment: string
	author: {id: number, username: string, name?: string}
	created: string
	updated: string
}

const NO_DATE = '0001-01-01T00:00:00Z'

/** A list with a list view, whose id is the list's plus 100. */
export function taskList(id: number, title: string, may = 2): StoredList {
	return {id, title, max_permission: may, views: [{id: id + 100, view_kind: 'list'}, {id: id + 200, view_kind: 'kanban'}]}
}

/** The parts of the filter language that the app uses. */
function passes(task: StoredTask, filter: string, nulls = false): boolean {
	return filter.split('&&').map(part => part.trim()).filter(Boolean).every(part => {
		const [, field, how, value] = /^(\w+)\s*(=|<|>=|not in|in)\s*'?([^']*)'?$/.exec(part) ?? []
		if (field === 'done') {
			return Boolean(task.done) === (value === 'true')
		}
		const among = (value ?? '').split(',').map(each => each.trim())
		if (field === 'labels' && how === 'in') {
			return (task.labels ?? []).some(label => among.includes(String(label.id)))
		}
		if (field === 'assignees' && how === 'in') {
			// As the server does: a task of nobody is found too when those without are asked for.
			return (nulls && !task.assignees?.length) || (task.assignees ?? []).some(person => among.includes(person.username))
		}
		if (field === 'priority' && value) {
			const priority = task.priority ?? 0
			return how === 'in' ? among.includes(String(priority)) : how === '>=' ? priority >= Number(value) : how === '=' && priority === Number(value)
		}
		if (field === 'project' && how === 'not in') {
			return !among.includes(String(task.project_id))
		}
		if (field === 'project' && how === '=') {
			return task.project_id === Number(value)
		}
		if (field === 'due_date' && value) {
			// As the server does: a task without a date is in no range of dates, unless those are asked for too.
			if (!task.due_date || task.due_date === NO_DATE) {
				return nulls
			}
			const due = Date.parse(task.due_date)
			return how === '<' ? due < Date.parse(value) : due >= Date.parse(value)
		}
		throw new Error(`the stand-in server doesn't know the filter "${part}"`)
	})
}

function compare(a: StoredTask, b: StoredTask, field: string): number {
	if (field === 'title') {
		return a.title.localeCompare(b.title)
	}
	if (field === 'due_date' || field === 'done_at') {
		// As the server does: no date comes last.
		const at = (task: StoredTask) => task[field] && task[field] !== NO_DATE ? Date.parse(task[field]) : Infinity
		return at(a) === at(b) ? 0 : at(a) < at(b) ? -1 : 1
	}
	if (field === 'id' || field === 'priority' || field === 'position') {
		return (a[field] ?? 0) - (b[field] ?? 0)
	}
	throw new Error(`the stand-in server doesn't sort by "${field}"`)
}

/** What a request carried: its JSON, or for a form with a file just that it was one. */
function parsed(text: string): unknown {
	try {
		return JSON.parse(text)
	} catch {
		return {form: true}
	}
}

/** Stands in for the server. Returns what was sent to it, GETs left out; `asked` has every address asked for. */
export function server(world: World) {
	const asked: string[] = []
	const sent: {method: string, path: string, body: unknown}[] = []
	const all = world.tasks
	let stamps = 0
	/** The tasks there are: what is in the trash is in no list. */
	const tasks = () => all.filter(task => !task.deleted)
	const schedules = (world.schedules ??= {})
	/** A task's schedule as it is read. As the server does: one that was never saved reads as nothing set. */
	const scheduleOf = (id: number) => {
		const read = {task_id: id, has_time: false, rrule: '', repeat_from: 'due', timezone: '', rule_stalled: false as boolean | undefined, ...schedules[id]}
		if (read.rrule && (world.unsettledFor ?? 0) > 0) {
			world.unsettledFor!--
			read.rule_stalled = undefined
		}
		return read
	}
	const labels = (world.labels ??= [])
	const filters = (world.filters ??= [])
	/** As the server does: what a filter asks is read before it is kept, and one it can't read is refused. */
	const unreadable = (filter: string): Response | null => {
		try {
			passes({id: 0, title: '', project_id: 0}, filter)
			return null
		} catch {
			return problem(400, `The task field '${/^\w+/.exec(filter.split('&&').at(-1)!.trim())?.[0] ?? ''}' is invalid.`)
		}
	}
	const parents = (world.parents ??= {})
	/** A task as it is sent: with its parents and its subtasks, as far as it has any. One that says its own keeps those. */
	const withRelated = <Sent extends StoredTask>(task: Sent): Sent => {
		const brief = (each: number) => all.filter(other => other.id === each && !other.deleted).map(other => ({id: other.id, title: other.title, done: Boolean(other.done), project_id: other.project_id}))
		const parenttask = (parents[task.id] ?? []).flatMap(brief)
		const subtask = Object.entries(parents).filter(([, under]) => under.includes(task.id)).flatMap(([child]) => brief(Number(child)))
		if (task.related_tasks || (!parenttask.length && !subtask.length)) {
			return task
		}
		return {...task, related_tasks: {...(parenttask.length ? {parenttask} : {}), ...(subtask.length ? {subtask} : {})}}
	}

	function listed(from: StoredTask[], url: URL, positioned: boolean): Response {
		const sortBy = url.searchParams.getAll('sort_by')
		const orderBy = url.searchParams.getAll('order_by')
		const found = from
			.filter(task => passes(task, url.searchParams.get('filter') ?? '', url.searchParams.get('filter_include_nulls') === 'true'))
			.sort((a, b) => {
				for (const [index, field] of sortBy.entries()) {
					const by = compare(a, b, field) * (orderBy[index] === 'desc' ? -1 : 1)
					if (by) {
						return by
					}
				}
				return 0
			})
			// As the server does: a position is only sent when tasks are asked of a view.
			.map(task => withRelated({due_date: NO_DATE, ...task, position: positioned ? task.position ?? 0 : 0}))
		const perPage = Number(url.searchParams.get('per_page') ?? world.perPage ?? 50)
		const page = Number(url.searchParams.get('page') ?? 1)
		return json({
			items: found.slice((page - 1) * perPage, page * perPage),
			page,
			per_page: perPage,
			total: found.length,
			total_pages: Math.max(1, Math.ceil(found.length / perPage)),
		})
	}

	const answers = vi.fn(async (input: Request): Promise<Response> => {
		const url = new URL(input.url)
		const path = url.pathname.replace('/api/v2', '')
		if (path === '/ai' && !world.ai) {
			// Every add bar asks, and on most of these servers there is nothing to say.
			return json({enabled: false, ready: false, model: '', speech: false})
		}
		asked.push(path + url.search)
		const files = carried.get(input)
		const text = files ? '' : await input.clone().text()
		const body: unknown = files ? {files: files.map(file => file.name)} : text ? parsed(text) : undefined
		const parts = path.split('/').filter(Boolean)
		const get = input.method === 'GET'
		const id = Number(parts[1])

		const account = await accountAnswer(world, input.method, path, body, async () => {
			await world.holdsChange?.(path, body)
			sent.push({method: input.method, path, body})
			return world.refuses?.(path, input.method) ? problem(403, 'Forbidden') : undefined
		})
		if (account) {
			return account
		}
		if (get) {
			await world.holds?.(path, url.searchParams.get('filter') ?? '')
		}
		if (get && world.fails?.(path, url.searchParams.get('filter') ?? '')) {
			return problem(500, 'Internal server error')
		}
		if (get && path === '/ai') {
			return json({enabled: true, ready: world.ai?.ready === true, model: 'stand-in:1b', speech: world.ai?.hears !== undefined})
		}
		if (input.method === 'POST' && path === '/ai/ask') {
			await world.holdsChange?.(path, body)
			sent.push({method: input.method, path, body})
			if (world.refuses?.(path, input.method)) {
				return problem(502, 'the language model gave no answer, try again later', 90061)
			}
			if (world.ai?.baffled) {
				return problem(502, 'the question could not be worked out, try asking it another way', 90071)
			}
			return json({tasks: [], ...world.ai?.answers?.((body as {question: string}).question)})
		}
		if (input.method === 'POST' && path === '/ai/schedule') {
			await world.holdsChange?.(path, body)
			sent.push({method: input.method, path, body})
			if (world.refuses?.(path, input.method)) {
				return problem(502, 'the language model gave no answer, try again later', 90061)
			}
			if (world.ai?.busy) {
				world.ai.busy--
				return problem(429, 'a time is being found for you already', 90077)
			}
			const asked = body as {task_id: number, timezone?: string, minutes?: number}
			return json({calendars_missing: [], not_sharing: [], until_due: false, timezone: asked.timezone ?? 'UTC', minutes: asked.minutes ?? 60, ...world.ai?.finds?.(asked.task_id, asked.timezone)})
		}
		if (path === '/ai/schedule/hours' && (input.method === 'GET' || input.method === 'PUT')) {
			const hours = {sleep_from: 1320, sleep_to: 420, work_from: 540, work_to: 1020, work_days: [], timezone: '', shared_with: [], ...world.ai?.hours}
			if (input.method === 'GET') {
				return world.refuses?.(path, input.method) ? problem(500, 'Internal Server Error') : json(hours)
			}
			await world.holdsChange?.(path, body)
			sent.push({method: input.method, path, body})
			if (world.refuses?.(path, input.method)) {
				return problem(500, 'Internal Server Error')
			}
			// As the server does: the days and the names in order.
			const saved = body as {work_days: number[], shared_with: string[]}
			world.ai = {ready: false, ...world.ai, hours: {...saved, work_days: [...saved.work_days].sort(), shared_with: [...saved.shared_with].sort()}}
			return json(world.ai.hours)
		}
		if (path === '/ai/estimates' && (input.method === 'GET' || input.method === 'PUT')) {
			const enabled = world.ai?.estimates !== undefined
			if (input.method === 'PUT') {
				await world.holdsChange?.(path, body)
				sent.push({method: input.method, path, body})
				if (world.refuses?.(path, input.method)) {
					return problem(500, 'Internal Server Error')
				}
				world.ai = {ready: false, ...world.ai, estimatesWanted: (body as {wanted: boolean}).wanted}
			}
			return json({enabled, wanted: world.ai?.estimatesWanted !== false})
		}
		if (input.method === 'POST' && path === '/ai/transcribe') {
			// What is noted of a clip is its kind and how much there is of it.
			const clip = (await input.clone().formData()).get('clip')
			const noted = clip instanceof Blob ? {clip: {kind: clip.type, size: clip.size}} : {}
			await world.holdsChange?.(path, noted)
			sent.push({method: input.method, path, body: noted})
			if (world.refuses?.(path, input.method)) {
				return problem(502, 'the speech-to-text server gave no answer, try again later', 90066)
			}
			return json({text: world.ai?.hears ?? ''})
		}
		if (input.method === 'POST' && path === '/ai/parse-task') {
			await world.holdsChange?.(path, body)
			sent.push({method: input.method, path, body})
			if (world.refuses?.(path, input.method)) {
				return problem(502, 'the language model gave no answer, try again later', 90061)
			}
			const {text, list_id: list, timezone} = body as {text: string, list_id?: number, timezone?: string}
			return json({
				title: text, more_titles: [], notes: '', list_id: 0, due_date: '', due_time: '', timezone: timezone ?? 'UTC', repeat: '',
				reminders: [], assignees: [], priority: 0, labels: [], left_out: [],
				...world.ai?.reads?.(text, list, timezone),
			})
		}
		if (path === '/info') {
			return json({version: 'test', max_file_size: world.maxFileSize ?? '20MB', task_attachments_enabled: !world.noAttachments, ...world.account?.server})
		}
		if (get && path === '/projects') {
			// As the server does: the saved filters are listed too, each under an id below -1.
			return json({items: [...world.lists, ...filters.map(each => ({id: -each.id - 1, title: each.title, max_permission: 2, views: each.noView ? [] : [{id: each.id + 500, view_kind: 'list'}]}))], page: 1, total_pages: 1})
		}
		if (get && path === '/stores') {
			return json({project_ids: [...new Set((world.departments ?? []).map(each => each.project_id))]})
		}
		if (parts[0] === 'projects' && parts[2] === 'departments') {
			const departments = (world.departments ??= [])
			const within = (world.inDepartment ??= {})
			const remembered = (world.remembered ??= {})
			const ofList = () => departments.filter(each => each.project_id === id).sort((a, b) => a.position - b.position)
			if (get && parts.length === 3) {
				return json(ofList())
			}
			if (get && parts[3] === 'suggest') {
				const item = itemOf(url.searchParams.get('title') ?? '')
				const department = ofList().find(each => each.id === remembered[`${id}:${item}`])
				const guessed = department ? undefined : ofList().find(each => each.id === world.guesses?.[item])
				return json({item, ...(department ? {department, source: 'remembered'} : guessed ? {department: guessed, source: 'model'} : {})})
			}
			if (get && parts[3] === 'tasks') {
				const open = tasks().filter(task => task.project_id === id && (!task.done || url.searchParams.get('done') === 'true') && within[task.id])
				const perPage = world.perPage ?? 50
				const page = Number(url.searchParams.get('page') ?? 1)
				return json({
					items: open.slice((page - 1) * perPage, page * perPage).map(task => ({task_id: task.id, department_id: within[task.id]})),
					page,
					total_pages: Math.max(1, Math.ceil(open.length / perPage)),
				})
			}
			if (get) {
				return problem(404, 'Not found')
			}
			await world.holdsChange?.(path, body)
			sent.push({method: input.method, path, body})
			if (world.refuses?.(path, input.method)) {
				return problem(403, 'Forbidden')
			}
			if (input.method === 'PUT' && parts[3] === 'order') {
				const order = (body as {department_ids: number[]}).department_ids
				const now = [...order.flatMap(each => ofList().filter(department => department.id === each)), ...ofList().filter(each => !order.includes(each.id))]
				now.forEach((each, index) => {
					each.position = index + 1
				})
				return json(ofList())
			}
			const title = ((body as {title?: string} | undefined)?.title ?? '').trim()
			const one = ofList().find(each => each.id === Number(parts[3]))
			if (input.method !== 'DELETE' && ofList().some(each => each !== one && each.title.toLowerCase() === title.toLowerCase())) {
				return problem(409, 'This project already has a department with this title.')
			}
			if (input.method === 'POST' && parts.length === 3) {
				const made = {id: Math.max(0, ...departments.map(each => each.id)) + 1, project_id: id, title, position: Math.max(0, ...ofList().map(each => each.position)) + 1}
				departments.push(made)
				return json(made, 201)
			}
			if (!one) {
				return problem(404, 'This department does not exist.')
			}
			if (input.method === 'PUT') {
				one.title = title
				return json(one)
			}
			// As the server does: its tasks are left without one, and what was remembered for it is forgotten.
			departments.splice(departments.indexOf(one), 1)
			for (const [task, department] of Object.entries(within)) {
				if (department === one.id) {
					delete within[Number(task)]
				}
			}
			for (const [item, department] of Object.entries(remembered)) {
				if (department === one.id) {
					delete remembered[item]
				}
			}
			return new Response(null, {status: 204})
		}
		if (get && parts[0] === 'tasks' && parts[2] === 'department') {
			return tasks().some(each => each.id === id)
				? json({task_id: id, department_id: world.inDepartment?.[id] ?? 0})
				: problem(404, 'This task does not exist')
		}
		if (parts[0] === 'notifications' || parts[0] === 'push' || (parts[0] === 'tasks' && parts[2] === 'snooze')) {
			if (!get) {
				await world.holdsChange?.(path, body)
				sent.push({method: input.method, path, body})
				if (world.refuses?.(path, input.method)) {
					return problem(403, 'Forbidden')
				}
			}
			const notifications = (world.notifications ??= [])
			const now = '2026-12-23T12:00:00Z'
			if (get && path === '/notifications') {
				const perPage = world.perPage ?? 50
				const page = Number(url.searchParams.get('page') ?? 1)
				return json({
					items: notifications.slice((page - 1) * perPage, page * perPage).map(each => ({read_at: NO_DATE, ...each})),
					page,
					per_page: perPage,
					total: notifications.length,
					total_pages: Math.max(1, Math.ceil(notifications.length / perPage)),
				})
			}
			if (input.method === 'POST' && path === '/notifications') {
				notifications.forEach(each => {
					each.read_at ??= now
				})
				return json({message: 'success'})
			}
			if (input.method === 'PUT' && parts[0] === 'notifications') {
				const one = notifications.find(each => each.id === id)
				if (!one) {
					return problem(404, 'This notification does not exist.')
				}
				if ((body as {read?: boolean}).read) {
					one.read_at ??= now
				} else {
					delete one.read_at
				}
				return json({read_at: NO_DATE, ...one})
			}
			if (input.method === 'POST' && parts[0] === 'tasks') {
				return all.some(each => each.id === id && !each.deleted)
					? json({reminder: '2026-12-23T13:00:00Z'}, 201)
					: problem(404, 'This task does not exist')
			}
			const push = world.push
			if (get && path === '/push/key') {
				// As the server: `enabled` is about browsers only, true when it has a key for them.
				const web = push !== undefined && (!push.project || push.browsersToo === true)
				return json({enabled: web, public_key: web ? STAND_IN_VAPID_KEY : '', fcm_project: push?.project ?? ''})
			}
			const subscriptions = push ? (push.subscriptions ??= []) : []
			if (get && path === '/push/subscriptions') {
				return json(subscriptions.map(each => ({kind: 'web', created: '2026-12-20T09:00:00Z', last_used: NO_DATE, ...each})))
			}
			const types = push?.types ?? {'task.reminder': true, 'task.undone.overdue': true, 'task.assigned': true, 'task.comment': true}
			if (get && path === '/push/settings') {
				return json({types})
			}
			if (input.method === 'PATCH' && path === '/push/settings') {
				for (const each of body as {op: string, path: string, value: boolean}[]) {
					types[each.path.replace('/types/', '').replace(/~1/g, '/').replace(/~0/g, '~')] = each.value
				}
				if (push) {
					push.types = types
				}
				return json({types})
			}
			if (!push) {
				return problem(503, 'Push notifications are not configured on this server.')
			}
			if (input.method === 'POST' && path === '/push/subscriptions') {
				const asked = body as {endpoint: string, label?: string}
				let one = subscriptions.find(each => each.endpoint === asked.endpoint)
				if (!one) {
					one = {id: Math.max(0, ...subscriptions.map(each => each.id)) + 1, endpoint: asked.endpoint}
					subscriptions.unshift(one)
				}
				one.label = asked.label
				return json({kind: 'web', created: now, last_used: NO_DATE, ...one}, 201)
			}
			if (input.method === 'DELETE' && parts[1] === 'subscriptions') {
				const at = subscriptions.findIndex(each => each.id === Number(parts[2]))
				if (at < 0) {
					return problem(404, 'This subscription does not exist.')
				}
				subscriptions.splice(at, 1)
				return new Response(null, {status: 204})
			}
			if (input.method === 'POST' && path === '/push/test') {
				return typeof push.test === 'number'
					? problem(push.test, 'A test was sent a moment ago.')
					: json(push.test ?? {sent: subscriptions.length, failed: 0, removed: 0})
			}
			return problem(404, 'Not found')
		}
		if (parts[0] === 'google' || path === '/calendar/events') {
			const google = world.google
			const status = {configured: google !== undefined, linked: Boolean(google?.email), email: google?.email ?? '', needs_relink: Boolean(google?.needsRelink), linked_at: google?.email ? '2026-12-01T09:00:00Z' : '0001-01-01T00:00:00Z', scopes: []}
			if (get && path === '/google') {
				return json(status)
			}
			if (!get) {
				await world.holdsChange?.(path, body)
				sent.push({method: input.method, path, body})
				if (world.refuses?.(path, input.method)) {
					return problem(403, 'Forbidden')
				}
			}
			if (!google) {
				return problem(503, 'This server has no Google OAuth client.')
			}
			if (input.method === 'POST' && path === '/google/auth-url') {
				return json({url: 'https://accounts.example.com/consent?state=abc'})
			}
			if (input.method === 'DELETE' && path === '/google') {
				if (google.keepsLink) {
					return problem(502, 'Google could not be reached.')
				}
				delete google.email
				google.needsRelink = false
				google.calendars?.forEach(each => {
					each.shown = false
				})
				return new Response(null, {status: 204})
			}
			if (!google.email) {
				return problem(404, 'No Google account is linked.')
			}
			if (google.needsRelink) {
				return problem(409, 'The Google account has to be linked again.')
			}
			const calendars = [...google.calendars ?? []].sort((a, b) => Number(b.primary ?? false) - Number(a.primary ?? false))
			if (get && path === '/google/calendars') {
				if (google.calendarsCode) {
					return problem(502, 'Google did not answer as wanted.', google.calendarsCode)
				}
				return json(calendars)
			}
			if (input.method === 'PUT' && path === '/google/calendars/shown') {
				const shown = (body as {shown: string[]}).shown
				if (shown.some(each => !calendars.some(calendar => calendar.id === each))) {
					return problem(422, 'The account has no such calendar.')
				}
				calendars.forEach(each => {
					each.shown = shown.includes(each.id)
				})
				return json(calendars)
			}
			if (get && path === '/calendar/events') {
				if (google.eventsStatus) {
					return problem(google.eventsStatus, 'The calendars could not be read.', google.eventsStatus === 502 ? 90023 : undefined)
				}
				const from = Date.parse(url.searchParams.get('from') ?? '')
				const to = Date.parse(url.searchParams.get('to') ?? '')
				if (!(from < to)) {
					return problem(422, 'The range is empty.')
				}
				const shown = calendars.filter(each => each.shown)
				const gone = new Set((google.failed ?? []).filter(each => each.reason !== 'truncated').map(each => each.calendar_id))
				return json({
					calendars: shown,
					events: (google.events ?? [])
						.filter(each => shown.some(calendar => calendar.id === each.calendar_id) && !gone.has(each.calendar_id))
						.filter(each => Date.parse(each.start) < to && (Date.parse(each.end) > from || Date.parse(each.start) >= from))
						.sort((a, b) => Date.parse(a.start) - Date.parse(b.start) || Date.parse(a.end) - Date.parse(b.end)),
					failed: (google.failed ?? []).filter(each => shown.some(calendar => calendar.id === each.calendar_id)),
				})
			}
			return problem(404, 'Not found')
		}
		if (get && parts[0] === 'filters') {
			const found = filters.find(each => each.id === id)
			return found ? json({...found, max_permission: 2}) : problem(404, 'This saved filter does not exist.')
		}
		if (get && path === '/tasks/schedules') {
			// As the server does: the ids are one value, with commas between them.
			const ids = (url.searchParams.get('task_ids') ?? '').split(',').map(Number)
			return json(ids.filter(each => tasks().some(task => task.id === each)).map(each => scheduleOf(each)))
		}
		if (get && path === '/tasks/estimates') {
			// As the server does: the ids are one value, with commas between them. Given once for each, only the first would count.
			if (url.searchParams.getAll('task_ids').length !== 1) {
				return problem(422, 'task_ids is to be given once, with commas between the ids')
			}
			const ids = (url.searchParams.get('task_ids') ?? '').split(',').map(Number)
			const estimates = world.ai?.estimatesWanted === false ? {} : world.ai?.estimates ?? {}
			return json(ids.filter(each => estimates[each] !== undefined).map(each => ({task_id: each, minutes: estimates[each] === 'none' ? 0 : estimates[each], no_length: estimates[each] === 'none'})))
		}
		if (get && path === '/tasks') {
			return listed(tasks(), url, false)
		}
		if (get && parts[0] === 'tasks' && (parts.length <= 3 || parts[2] === 'attachments') && Number.isInteger(id)) {
			const one = all.find(each => each.id === id)
			if (!one) {
				return problem(404, 'This task does not exist')
			}
			if (one.deleted) {
				return problem(404, 'This task is in the trash.')
			}
			if (parts[2] === 'schedule') {
				return json(scheduleOf(id))
			}
			if (parts[2] === 'calendar-event') {
				return json({state: 'none', link: '', user_id: 1, ...world.events?.[id]})
			}
			if (parts[2] === 'comments') {
				return json({items: world.comments?.[id] ?? [], page: 1, total_pages: 1})
			}
			if (parts[2] === 'attachments' && parts.length === 3) {
				return json({items: world.attachments?.[id] ?? [], page: 1, total_pages: 1})
			}
			if (parts[2] === 'attachments') {
				const found = world.attachments?.[id]?.find(each => each.id === Number(parts[3]))
				if (!found) {
					return problem(404, 'This task attachment does not exist.')
				}
				if (parts[4] === 'preview') {
					if (world.busyPreviews) {
						world.busyPreviews--
						return problem(503, 'The server is busy making other previews.')
					}
					// As the server does: a small copy is made of a picture, and of nothing else.
					return found.file.mime.startsWith('image/') && !world.unreadable?.includes(found.id)
						? new Response(new Blob([`preview ${url.searchParams.get('size')} of ${found.file.name}`], {type: 'image/jpeg'}), {headers: {'Content-Type': 'image/jpeg'}})
						: problem(422, 'No preview can be made of this attachment.')
				}
				return new Response(new Blob([`bytes of ${found.file.name}`], {type: found.file.mime}), {headers: {'Content-Type': found.file.mime}})
			}
			if (parts.length === 2) {
				const list = world.lists.find(each => each.id === one.project_id)
				return json(withRelated({due_date: NO_DATE, start_date: NO_DATE, end_date: NO_DATE, ...one, position: 0, max_permission: list?.max_permission ?? 0}))
			}
		}
		if (get && path === '/labels') {
			return json({items: labels, page: 1, total_pages: 1})
		}
		if (get && parts[0] === 'projects' && parts[2] === 'users' && parts[3] === 'search') {
			return json({items: world.people?.[id] ?? [{id: 1, username: 'robin'}], page: 1, total_pages: 1})
		}
		if (get && parts[0] === 'projects' && parts[2] === 'views' && parts[4] === 'tasks' && id >= -1) {
			return listed(tasks().filter(task => task.project_id === id), url, true)
		}
		if (get && parts[0] === 'projects' && (parts[2] === 'tasks' || (parts[2] === 'views' && parts[4] === 'tasks')) && id < -1) {
			// A saved filter: its tasks are in every list, and its own order comes after whatever is asked.
			const found = filters.find(each => each.id === -id - 1)
			if (!found) {
				return problem(404, 'This saved filter does not exist.')
			}
			found.filters.sort_by?.forEach((field, index) => {
				url.searchParams.append('sort_by', field)
				url.searchParams.append('order_by', found.filters.order_by?.[index] ?? 'asc')
			})
			return listed(tasks().filter(task => passes(task, found.filters.filter)), url, parts[2] === 'views')
		}
		if (get && parts[0] === 'projects' && parts[2] === 'tasks') {
			return listed(tasks().filter(task => task.project_id === id), url, false)
		}
		if (get) {
			return problem(404, 'Not found')
		}

		await world.holdsChange?.(path, body)
		sent.push({method: input.method, path, body})
		if (world.refuses?.(path, input.method)) {
			return problem(403, 'Forbidden')
		}

		if (input.method === 'POST' && parts[0] === 'projects' && parts[2] === 'tasks') {
			const {assignees, ...given} = body as {title: string, assignees?: {id: number}[]}
			const made: StoredTask = {
				...given,
				// As the server does: people are told apart by their id.
				...(assignees ? {assignees: assignees.map(each => (world.people?.[id] ?? []).find(person => person.id === each.id) ?? {id: each.id, username: ''})} : {}),
				id: Math.max(0, ...all.map(task => task.id)) + 1,
				project_id: id,
				// As the server does: a new task goes to the top of the manual order.
				position: Math.min(2 ** 17, ...tasks().filter(task => task.project_id === id).map(task => task.position ?? 0)) / 2,
			}
			all.push(made)
			return json(made, 201)
		}
		if (input.method === 'POST' && path === '/labels') {
			const made = {...(body as {title: string}), id: Math.max(0, ...labels.map(each => each.id)) + 1, created_by: {id: 1, username: 'robin'}}
			labels.push(made)
			return json(made, 201)
		}
		if (parts[0] === 'labels' && parts.length === 2) {
			const at = labels.findIndex(each => each.id === id)
			if (at < 0) {
				return problem(404, 'This label does not exist.')
			}
			// As the server does: a label is its maker's to change.
			if (labels[at]!.created_by?.id !== 1) {
				return problem(403, 'Forbidden')
			}
			if (input.method === 'PUT') {
				// Written whole: what isn't sent is emptied.
				labels[at] = {id, created_by: labels[at]!.created_by, title: '', hex_color: '', description: '', ...(body as {title?: string})}
				all.forEach(each => {
					each.labels = each.labels?.map(label => label.id === id ? labels[at]! : label)
				})
				return json(labels[at])
			}
			if (input.method === 'DELETE') {
				labels.splice(at, 1)
				// It comes off every task that had it.
				all.forEach(each => {
					each.labels = each.labels?.filter(label => label.id !== id)
				})
				return new Response(null, {status: 204})
			}
		}
		if (parts[0] === 'filters') {
			const given = body as {title: string, description?: string, is_favorite?: boolean, filters?: StoredFilter['filters']} | undefined
			// As the server does: the body is validated first (a name has at most 250 characters), then what the filter asks is read.
			if (given && given.title.length > 250) {
				return problem(422, 'validation failed')
			}
			const refused = given ? unreadable(given.filters?.filter ?? '') : null
			if (refused) {
				return refused
			}
			if (input.method === 'POST' && given) {
				const made = {...given, filters: given.filters ?? {filter: ''}, id: Math.max(0, ...filters.map(each => each.id)) + 1}
				filters.push(made)
				return json(made, 201)
			}
			const at = filters.findIndex(each => each.id === id)
			if (at < 0) {
				return problem(404, 'This saved filter does not exist.')
			}
			if (input.method === 'PUT' && given) {
				filters[at] = {...given, filters: given.filters ?? {filter: ''}, id}
				return json(filters[at])
			}
			if (input.method === 'DELETE') {
				filters.splice(at, 1)
				return new Response(null, {status: 204})
			}
		}
		if (input.method === 'POST' && parts[0] === 'tasks' && parts[2] === 'restore') {
			const gone = all.find(each => each.id === id && each.deleted)
			if (!gone) {
				return problem(404, 'Not found')
			}
			gone.deleted = false
			return json(gone)
		}
		const task = tasks().find(each => each.id === id)
		if (parts[0] !== 'tasks' || !task) {
			return problem(404, 'Not found')
		}
		if (input.method === 'DELETE' && parts.length === 2) {
			task.deleted = true
			return new Response(null, {status: 204})
		}
		if (parts[2] === 'attachments') {
			const held = (world.attachments ??= {})[id] ??= []
			if (input.method === 'POST') {
				// As the server does: each file by itself, and the request is taken even when a file isn't.
				const megabytes = Number.parseInt(world.maxFileSize ?? '20', 10)
				const success: StoredAttachment[] = []
				const errors: {code: number, message: string}[] = []
				for (const file of files ?? []) {
					if (file.size > megabytes * 1024 * 1024) {
						errors.push({code: 4012, message: `The task attachment exceeds the configured file size of 0 bytes, filesize was ${file.size}`})
						continue
					}
					const next = Math.max(0, ...Object.values(world.attachments).flat().map(each => each.id)) + 1
					const made = {id: next, task_id: id, file: {id: next, name: file.name, mime: file.type || 'application/octet-stream', size: file.size}, created_by: {id: 1, username: 'robin'}}
					held.push(made)
					success.push(made)
				}
				return json({success: success.length ? success : null, errors: errors.length ? errors : null}, 201)
			}
			if (input.method === 'DELETE') {
				const at = held.findIndex(each => each.id === Number(parts[3]))
				if (at < 0) {
					return problem(404, 'This task attachment does not exist.')
				}
				held.splice(at, 1)
				return new Response(null, {status: 204})
			}
		}
		if (parts[2] === 'comments') {
			const comments = (world.comments ??= {})[id] ??= []
			const stamp = () => new Date(Date.parse('2026-12-18T18:00:00Z') + ++stamps * 60_000).toISOString().replace('.000Z', 'Z')
			if (input.method === 'POST') {
				const made: StoredComment = {
					id: Math.max(0, ...Object.values(world.comments).flat().map(each => each.id)) + 1,
					comment: (body as {comment: string}).comment,
					// As the server does: it is by who asks.
					author: {id: 1, username: 'robin'},
					created: stamp(),
					updated: '',
				}
				made.updated = made.created
				comments.push(made)
				return json(made, 201)
			}
			const comment = comments.find(each => each.id === Number(parts[3]))
			if (!comment) {
				return problem(404, 'This task comment does not exist.')
			}
			// As the server does: a comment is changed and deleted by who wrote it.
			if (comment.author.id !== 1) {
				return problem(403, 'Forbidden')
			}
			if (input.method === 'DELETE') {
				comments.splice(comments.indexOf(comment), 1)
				return new Response(null, {status: 204})
			}
			if (input.method === 'PUT') {
				comment.comment = (body as {comment: string}).comment
				comment.updated = stamp()
				// As the server does: the answer is the comment without who wrote it.
				return json({id: comment.id, comment: comment.comment, created: comment.created, updated: comment.updated})
			}
		}
		if (input.method === 'POST' && parts[2] === 'duplicate') {
			const copy: StoredTask = {...task, id: Math.max(0, ...all.map(each => each.id)) + 1}
			all.push(copy)
			if (schedules[id]) {
				schedules[copy.id] = {...schedules[id]}
			}
			return json({duplicated_task: copy}, 201)
		}
		if (parts[2] === 'relations') {
			// As the server does: a relation is made from either side, and is there on both.
			const post = input.method === 'POST'
			const {other_task_id: other, relation_kind: kind} = post ? body as {other_task_id: number, relation_kind: string} : {other_task_id: Number(parts[4]), relation_kind: parts[3]!}
			if (kind !== 'subtask' && kind !== 'parenttask') {
				throw new Error(`the stand-in server doesn't know the relation "${kind}"`)
			}
			const [child, parent] = kind === 'parenttask' ? [id, other] : [other, id]
			if (!tasks().some(each => each.id === other)) {
				return problem(404, 'This task does not exist')
			}
			const has = (parents[child] ?? []).includes(parent)
			if (post) {
				if (has) {
					return problem(409, 'The task relation already exists.')
				}
				// A task under itself, at any depth.
				const above = (each: number): boolean => each === child || (parents[each] ?? []).some(above)
				if (above(parent)) {
					return problem(409, 'This task relation would create a cycle.')
				}
				parents[child] = [...(parents[child] ?? []), parent]
				return json(body, 201)
			}
			if (!has) {
				return problem(404, 'The task relation does not exist.')
			}
			parents[child] = parents[child]!.filter(each => each !== parent)
			return new Response(null, {status: 204})
		}
		if (input.method === 'POST' && parts[2] === 'labels') {
			const label = labels.find(each => each.id === (body as {label_id: number}).label_id)
			if (!label) {
				return problem(404, 'This label does not exist')
			}
			task.labels = [...(task.labels ?? []), label]
			return json(body, 201)
		}
		if (input.method === 'DELETE' && parts[2] === 'labels') {
			task.labels = (task.labels ?? []).filter(each => each.id !== Number(parts[3]))
			return new Response(null, {status: 204})
		}
		if (input.method === 'POST' && parts[2] === 'assignees') {
			const who = (body as {user_id: number}).user_id
			task.assignees = [...(task.assignees ?? []), (world.people?.[task.project_id] ?? []).find(person => person.id === who) ?? {id: who, username: ''}]
			return json(body, 201)
		}
		if (input.method === 'DELETE' && parts[2] === 'assignees') {
			task.assignees = (task.assignees ?? []).filter(each => each.id !== Number(parts[3]))
			return new Response(null, {status: 204})
		}
		if (input.method === 'PATCH' && parts[2] === 'schedule') {
			// As the server does: a schedule that was never saved starts from what is read of it.
			const now: StoredSchedule = {has_time: false, timezone: '', rrule: '', ...schedules[id]}
			for (const {path: field, value} of body as {path: string, value: unknown}[]) {
				Object.assign(now, {[field.slice(1)]: value})
			}
			schedules[id] = now
			return json({task_id: id, ...now})
		}
		if (input.method === 'PUT' && parts[2] === 'schedule') {
			schedules[id] = body as StoredSchedule
			return json({task_id: id, ...schedules[id]})
		}
		if (input.method === 'PUT' && parts[2] === 'labels' && parts[3] === 'bulk') {
			task.labels = (body as {labels: {id: number}[]}).labels.map(each => labels.find(label => label.id === each.id)!)
			return json(body)
		}
		if (parts[2] === 'department') {
			const within = (world.inDepartment ??= {})
			if (input.method === 'DELETE') {
				delete within[id]
				return new Response(null, {status: 204})
			}
			const to = (body as {department_id: number}).department_id
			if (!world.departments?.some(each => each.id === to && each.project_id === task.project_id)) {
				return problem(404, 'This department does not exist.')
			}
			within[id] = to
			// As the server does: the list remembers it for the task's title.
			;(world.remembered ??= {})[`${task.project_id}:${itemOf(task.title ?? '')}`] = to
			return json({task_id: id, department_id: to})
		}
		if (input.method === 'PUT' && parts[2] === 'position') {
			task.position = (body as {position: number}).position
			return json(body)
		}
		if (input.method === 'PATCH') {
			for (const {op, path: field, value} of body as {op: string, path: string, value: unknown}[]) {
				if (op !== 'replace' && op !== 'add') {
					throw new Error(`the stand-in server doesn't know the patch "${op}"`)
				}
				// As the server does: a date that is taken away is "no date".
				Object.assign(task, {[field.slice(1)]: value === null && field.endsWith('_date') ? NO_DATE : value})
			}
			if (task.done && (schedules[id]?.rrule || task.repeat_after)) {
				// As the server does: a repeating task moves on a day and stays open.
				task.done = false
				task.due_date = new Date(Date.parse(task.due_date!) + 86_400_000).toISOString().replace('.000Z', 'Z')
			}
			task.done_at = task.done ? '2026-12-18T12:00:00Z' : NO_DATE
			// As the server does: every change is stamped, each later than the last.
			task.updated = new Date(Date.parse('2026-12-18T12:00:00Z') + ++stamps * 1000).toISOString()
			// As the server does: a task that isn't asked of a view has no position, and no count of comments.
			return json({due_date: NO_DATE, ...task, position: 0, comment_count: undefined})
		}
		return problem(404, 'Not found')
	})
	vi.stubGlobal('fetch', answers)
	// Uploads come by XMLHttpRequest. This one hands them to the stand-in
	// above, and says how far it is twice: at half, and when all is sent.
	vi.stubGlobal('XMLHttpRequest', class {
		upload: {onprogress: ((event: {lengthComputable: boolean, loaded: number, total: number}) => void) | null} = {onprogress: null}
		onload: (() => void) | null = null
		onerror: (() => void) | null = null
		onabort: (() => void) | null = null
		responseType = ''
		withCredentials = false
		status = 0
		statusText = ''
		response: Blob | null = null
		private method = ''
		private url = ''
		private headers = new Headers()
		private answered = new Headers()
		private aborted = false

		open(method: string, url: string): void {
			this.method = method
			this.url = url
		}

		setRequestHeader(name: string, value: string): void {
			this.headers.set(name, value)
		}

		getAllResponseHeaders(): string {
			return [...this.answered].map(([name, value]) => `${name}: ${value}`).join('\r\n')
		}

		abort(): void {
			if (!this.aborted && this.status === 0) {
				this.aborted = true
				this.onabort?.()
			}
		}

		send(form: FormData): void {
			void (async () => {
				const files = form.getAll('files').filter((each): each is File => each instanceof File)
				const total = files.reduce((sum, file) => sum + file.size, 0)
				this.upload.onprogress?.({lengthComputable: true, loaded: Math.floor(total / 2), total})
				await world.holdsUpload?.()
				// Cancelled on its way: the server never has it.
				if (this.aborted) {
					return
				}
				this.upload.onprogress?.({lengthComputable: true, loaded: total, total})
				const request = new Request(this.url, {method: this.method, headers: this.headers})
				carried.set(request, files)
				try {
					const answer = await answers(request)
					await world.holdsSaved?.()
					if (this.aborted) {
						return
					}
					this.answered = answer.headers
					this.response = await answer.blob()
					this.statusText = answer.statusText
					this.status = answer.status
					this.onload?.()
				} catch {
					this.onerror?.()
				}
			})()
		}
	})
	// Not counted among what was sent, when that is compared.
	Object.defineProperty(sent, 'asked', {value: asked, enumerable: false})
	return sent as typeof sent & {asked: string[]}
}
