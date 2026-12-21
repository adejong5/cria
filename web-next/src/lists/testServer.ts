import {vi} from 'vitest'
import {json, problem} from '@/client/testAnswers'

// For tests: a server with lists that takes changes to them, to who they
// are shared with, and remembers what it was sent.

export interface Stored {
	id: number
	title: string
	position: number
	parent_project_id: number
	max_permission: number
	is_archived?: boolean
	is_shared?: boolean
	owner?: Person
	hex_color?: string
	is_group?: boolean
}

export interface Person {
	id: number
	username: string
	name?: string
}

export interface Shares {
	people: (Person & {permission: number})[]
	teams: {id: number, name: string, permission: number}[]
}

export interface World {
	lists: Stored[]
	/** The Inbox's id. */
	inbox?: number
	/** Whether a change (never a GET) to this path is refused. */
	refuses?: (path: string, method: string) => boolean
	/** Whether asking for this path fails on the server's side. */
	fails?: (path: string) => boolean
	/** Who each list is shared with, by the list's id. */
	shares?: Record<number, Shares>
	/** Everyone who can be found. */
	everyone?: Person[]
	/** The teams the person is in. */
	teams?: {id: number, name: string}[]
	/** The lists that have tasks, by id: none of them can be made a group. */
	hasTasks?: number[]
}

export function list(id: number, title: string, position: number, parent = 0, may = 2): Stored {
	return {id, title, position, parent_project_id: parent, max_permission: may}
}

/** A group: a collection of lists. */
export function group(id: number, title: string, position: number, may = 2): Stored {
	return {...list(id, title, position, 0, may), is_group: true}
}

/** What the server says of a project: whether it is a group is asked for apart from it. */
function asProject(stored: Stored): Omit<Stored, 'is_group'> {
	const project = {...stored}
	delete project.is_group
	return project
}

function page(items: unknown[]): Response {
	return json({items, page: 1, total_pages: 1})
}

/** Stands in for the server. Returns what was sent to it, GETs left out; `asked` has every address asked for. */
export function server(world: World) {
	const asked: string[] = []
	const sent: {method: string, path: string, body: unknown}[] = []
	const {lists} = world
	const trash: Stored[] = []
	const sharesOf = (id: number): Shares => ((world.shares ??= {})[id] ??= {people: [], teams: []})
	const within = (group: number): Stored[] => lists.filter(each => each.parent_project_id === group).flatMap(each => [each, ...within(each.id)])

	vi.stubGlobal('fetch', vi.fn(async (input: Request) => {
		const url = new URL(input.url)
		const path = url.pathname.replace('/api/v2', '')
		asked.push(path + url.search)
		const text = await input.clone().text()
		const body = (text ? JSON.parse(text) : {}) as Record<string, unknown>
		const parts = path.split('/').filter(Boolean)
		const get = input.method === 'GET'

		if (path === '/user') {
			return json({id: 1, username: 'robin', settings: {default_project_id: world.inbox ?? 1}})
		}
		if (get && world.fails?.(path)) {
			return problem(500, 'Internal server error')
		}
		if (get && path === '/projects') {
			const archived = url.searchParams.get('is_archived') === 'true'
			return page(lists.filter(each => archived || !each.is_archived).map(asProject))
		}
		if (get && path === '/cria/groups') {
			const ids = (url.searchParams.get('project_ids') ?? '').split(',').map(Number)
			return json(lists.filter(each => each.is_group && ids.includes(each.id)).map(each => ({project_id: each.id})))
		}
		if (get && path === '/users') {
			const letters = (url.searchParams.get('q') ?? '').toLowerCase()
			return page((world.everyone ?? []).filter(person => `${person.username} ${person.name ?? ''}`.toLowerCase().includes(letters)))
		}
		if (get && path === '/teams') {
			return page(world.teams ?? [])
		}
		const id = Number(parts[1])
		if (get && parts[0] === 'projects' && parts[2] === 'users') {
			return page(sharesOf(id).people)
		}
		if (get && parts[0] === 'projects' && parts[2] === 'teams') {
			return page(sharesOf(id).teams)
		}
		if (get) {
			return problem(404, 'Not found')
		}

		sent.push({method: input.method, path, body: text ? body : undefined})
		if (world.refuses?.(path, input.method)) {
			return problem(403, 'Forbidden')
		}

		if (parts[0] === 'projects' && parts[2] === 'users') {
			const shares = sharesOf(id)
			const username = parts[3] ?? String(body.username)
			if (input.method === 'POST') {
				const person = (world.everyone ?? []).find(each => each.username === username)
				if (!person) {
					return problem(404, 'The user does not exist.')
				}
				shares.people.push({...person, permission: Number(body.permission)})
			} else if (input.method === 'PUT') {
				shares.people.find(each => each.username === username)!.permission = Number(body.permission)
			} else {
				shares.people = shares.people.filter(each => each.username !== username)
			}
			lists.find(each => each.id === id)!.is_shared = shares.people.length + shares.teams.length > 0
			return input.method === 'DELETE' ? new Response(null, {status: 204}) : json({username, permission: body.permission}, input.method === 'POST' ? 201 : 200)
		}
		if (parts[0] === 'projects' && parts[2] === 'teams') {
			const shares = sharesOf(id)
			const team = Number(parts[3] ?? body.team_id)
			if (input.method === 'POST') {
				shares.teams.push({...(world.teams ?? []).find(each => each.id === team)!, permission: Number(body.permission)})
			} else if (input.method === 'PUT') {
				shares.teams.find(each => each.id === team)!.permission = Number(body.permission)
			} else {
				shares.teams = shares.teams.filter(each => each.id !== team)
			}
			lists.find(each => each.id === id)!.is_shared = shares.people.length + shares.teams.length > 0
			return input.method === 'DELETE' ? new Response(null, {status: 204}) : json({team_id: team, permission: body.permission}, input.method === 'POST' ? 201 : 200)
		}

		if (input.method === 'POST' && path === '/cria/groups') {
			const made = group(Math.max(0, ...lists.map(each => each.id)) + 1, String(body.title), 1000)
			lists.push(made)
			return json(asProject(made), 201)
		}
		if (input.method === 'PUT' && parts[0] === 'projects' && parts[2] === 'group') {
			const made = lists.find(each => each.id === id)!
			if (world.hasTasks?.includes(id)) {
				return problem(409, 'The project has tasks.', 90041)
			}
			made.is_group = true
			return new Response(null, {status: 204})
		}
		if (input.method === 'POST' && path === '/projects') {
			const made: Stored = {
				...list(Math.max(0, ...lists.map(each => each.id)) + 1, String(body.title), 1000, Number(body.parent_project_id ?? 0)),
				hex_color: String(body.hex_color ?? ''),
			}
			lists.push(made)
			return json(asProject(made), 201)
		}
		if (input.method === 'POST' && parts[2] === 'restore') {
			// One thing is in the trash at a time here: it all comes back.
			lists.push(...trash.splice(0))
			return json({})
		}
		if (input.method === 'DELETE' && parts[0] === 'projects') {
			// As the server does: what is inside goes with it.
			const gone = [lists.find(each => each.id === id)!, ...within(id)]
			trash.push(...gone)
			gone.forEach(each => lists.splice(lists.indexOf(each), 1))
			return new Response(null, {status: 204})
		}
		if (input.method === 'PUT' && parts[0] === 'projects') {
			const changed = lists.find(each => each.id === id)!
			Object.assign(changed, body)
			// As the server does: what is inside an archived group is archived with it.
			if (changed.is_archived) {
				within(id).forEach(each => {
					each.is_archived = true
				})
			}
			return json(asProject(changed))
		}
		return problem(404, 'Not found')
	}))
	// Not counted among what was sent, when that is compared.
	Object.defineProperty(sent, 'asked', {value: asked, enumerable: false})
	return sent as typeof sent & {asked: string[]}
}

/** The test page has no modal dialogs of its own: these stand in for the browser's. */
export function standInDialogs(): void {
	HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
		this.setAttribute('open', '')
	}
	HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
		this.removeAttribute('open')
		this.dispatchEvent(new Event('close'))
	}
}
