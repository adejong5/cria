import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import ShareListDialog from '@/components/lists/ShareListDialog.vue'
import {list, server, standInDialogs, type Stored, type World} from '@/lists/testServer'
import type {List} from '@/lists/tree'

enableAutoUnmount(afterEach)

const robin = {id: 1, username: 'robin', name: 'Robin Example'}
const sam = {id: 2, username: 'sam', name: 'Sam Example'}
const kim = {id: 3, username: 'kim'}

function world(mine: Stored, more: Partial<World> = {}): World {
	return {lists: [mine], everyone: [robin, sam, kim], ...more}
}

async function dialog(of: Stored, queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})) {
	await startSession()
	const wrapper = mount(ShareListDialog, {
		props: {list: of as List, open: true},
		global: {plugins: [[VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return wrapper
}

type Dialog = Awaited<ReturnType<typeof dialog>>

/** The people and teams shown, each with what they may do. */
function rows(wrapper: Dialog): string[] {
	return wrapper.findAll('section li').filter(row => !row.find('button.flex').exists()).map(row => {
		const select = row.find('select')
		const right = select.exists() ? (select.element as HTMLSelectElement).selectedOptions[0]?.text.trim() : row.findAll('span')[1]?.text()
		return `${row.find('span').text()}: ${right}`
	})
}

/** Chooses an entry of a select by what it says. */
async function pick(wrapper: Dialog, select: string, entry: string): Promise<void> {
	await wrapper.findAll(`${select} option`).find(each => each.text().trim() === entry)!.setValue()
	await flushPromises()
}

async function search(wrapper: Dialog, letters: string): Promise<void> {
	await wrapper.find('input[type="search"]').setValue(letters)
	await vi.waitFor(() => expect(wrapper.find('ul[aria-label="People found"], p[role="status"]').exists()).toBe(true))
}

beforeEach(() => {
	standInDialogs()
	localStorage.clear()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
})

afterEach(() => vi.unstubAllGlobals())

describe('ShareListDialog', () => {
	const mine = (): Stored => ({...list(4, 'Groceries', 100), owner: robin})

	it('shows the owner, and who the list is shared with and for what', async () => {
		const groceries = mine()
		server(world(groceries, {shares: {4: {people: [{...sam, permission: 1}], teams: [{id: 9, name: 'Household', permission: 0}]}}}))
		const wrapper = await dialog(groceries)

		expect(wrapper.find('h2').text()).toBe('Share “Groceries”')
		expect(rows(wrapper)).toEqual(['Robin Example (robin): Owner', 'Sam Example (sam): Can edit', 'Household: Can view'])
	})

	it('finds a person by a few letters and shares the list with them, to edit unless chosen otherwise', async () => {
		const groceries = mine()
		const sent = server(world(groceries))
		const wrapper = await dialog(groceries)

		await search(wrapper, 'sa')
		const found = wrapper.findAll('ul[aria-label="People found"] button')
		expect(found.map(each => each.find('span').text())).toEqual(['Sam Example (sam)'])
		await found[0]!.trigger('click')
		await flushPromises()

		expect(sent).toEqual([{method: 'POST', path: '/projects/4/users', body: {username: 'sam', permission: 1}}])
		expect(rows(wrapper)).toEqual(['Robin Example (robin): Owner', 'Sam Example (sam): Can edit'])
		expect(wrapper.find('[aria-live="polite"]').text()).toBe('Shared with Sam Example (sam).')
		// Ready for the next person.
		expect((wrapper.find('input[type="search"]').element as HTMLInputElement).value).toBe('')
	})

	it('shares with the right that was chosen', async () => {
		const groceries = mine()
		const sent = server(world(groceries))
		const wrapper = await dialog(groceries)

		await pick(wrapper, 'select[aria-describedby]', 'can view')
		expect(wrapper.text()).toContain('Sees the list and its tasks.')
		await search(wrapper, 'kim')
		await wrapper.find('ul[aria-label="People found"] button').trigger('click')
		await flushPromises()
		expect(sent[0]!.body).toEqual({username: 'kim', permission: 0})
	})

	it('doesn\'t offer the owner, the person themself, or someone who has the list already', async () => {
		const groceries = mine()
		server(world(groceries, {shares: {4: {people: [{...sam, permission: 1}], teams: []}}}))
		const wrapper = await dialog(groceries)

		await search(wrapper, 'example')
		expect(wrapper.find('ul[aria-label="People found"]').exists()).toBe(false)
		expect(wrapper.find('p[role="status"]').text()).toContain('No one found.')
	})

	it('asks the server only from two letters on', async () => {
		const groceries = mine()
		const {asked: addresses} = server(world(groceries))
		const wrapper = await dialog(groceries)
		const asked = () => addresses.filter(address => address.startsWith('/users?')).length

		await wrapper.find('input[type="search"]').setValue('s')
		await new Promise(resolve => setTimeout(resolve, 320))
		expect(asked()).toBe(0)
		await search(wrapper, 'sa')
		expect(asked()).toBe(1)
	})

	it('changes what someone may do, and stops sharing with them', async () => {
		const groceries = mine()
		const sent = server(world(groceries, {shares: {4: {people: [{...sam, permission: 1}], teams: []}}}))
		const wrapper = await dialog(groceries)

		await pick(wrapper, 'select[aria-label="What Sam Example (sam) may do"]', 'Can manage')
		expect(sent[0]).toEqual({method: 'PUT', path: '/projects/4/users/sam', body: {permission: 2}})
		expect(rows(wrapper)).toContain('Sam Example (sam): Can manage')

		await wrapper.find('button[aria-label="Stop sharing with Sam Example (sam)"]').trigger('click')
		await flushPromises()
		expect(sent[1]).toMatchObject({method: 'DELETE', path: '/projects/4/users/sam'})
		expect(rows(wrapper)).toEqual(['Robin Example (robin): Owner'])
		expect(wrapper.find('[aria-live="polite"]').text()).toBe('No longer shared with Sam Example (sam).')
	})

	it('shares with a team the person is in, and offers no team twice', async () => {
		const groceries = mine()
		const sent = server(world(groceries, {teams: [{id: 9, name: 'Household'}, {id: 10, name: 'Work'}]}))
		const wrapper = await dialog(groceries)
		const teams = () => wrapper.findAll('select[id$="-team"] option').map(each => each.text().trim())
		expect(teams()).toEqual(['Choose a team', 'Household', 'Work'])

		await pick(wrapper, 'select[id$="-team"]', 'Household')
		await wrapper.findAll('button').find(each => each.text() === 'Share')!.trigger('click')
		await flushPromises()

		expect(sent).toEqual([{method: 'POST', path: '/projects/4/teams', body: {team_id: 9, permission: 1}}])
		expect(rows(wrapper)).toEqual(['Robin Example (robin): Owner', 'Household: Can edit'])
		expect(teams()).toEqual(['Choose a team', 'Work'])

		await wrapper.find('button[aria-label="Stop sharing with the team Household"]').trigger('click')
		await flushPromises()
		expect(sent[1]).toMatchObject({method: 'DELETE', path: '/projects/4/teams/9'})
	})

	it('keeps the team that was chosen when sharing with it is refused, and the search when a team is shared', async () => {
		const groceries = mine()
		const there = world(groceries, {teams: [{id: 9, name: 'Household'}], refuses: () => true})
		server(there)
		const wrapper = await dialog(groceries)
		const share = () => wrapper.findAll('button').find(each => each.text() === 'Share')!.trigger('click')
		const chosen = () => (wrapper.find('select[id$="-team"]').element as HTMLSelectElement).selectedOptions[0]?.text.trim()

		await wrapper.find('input[type="search"]').setValue('k')
		await pick(wrapper, 'select[id$="-team"]', 'Household')
		await share()
		await flushPromises()
		expect(wrapper.find('[role="alert"]').text()).toBe('Forbidden')
		expect(chosen()).toBe('Household')

		there.refuses = () => false
		await share()
		await flushPromises()
		expect(rows(wrapper)).toContain('Household: Can edit')
		// What was typed to find a person is still there.
		expect((wrapper.find('input[type="search"]').element as HTMLInputElement).value).toBe('k')
	})

	it('asks for the lists again when someone is added or taken away, not when what they may do changes', async () => {
		const groceries = mine()
		server(world(groceries, {shares: {4: {people: [{...sam, permission: 1}], teams: []}}}))
		// The lists as the tree holds them: marked to be asked for again, or not.
		const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
		queryClient.setQueryData(['lists'], [groceries])
		const marked = () => queryClient.getQueryState(['lists'])?.isInvalidated
		const wrapper = await dialog(groceries, queryClient)

		await pick(wrapper, 'select[aria-label="What Sam Example (sam) may do"]', 'Can view')
		expect(marked()).toBe(false)
		await wrapper.find('button[aria-label="Stop sharing with Sam Example (sam)"]').trigger('click')
		await flushPromises()
		expect(marked()).toBe(true)
	})

	it('says so, and keeps what is shown, when the server refuses', async () => {
		const groceries = mine()
		server(world(groceries, {shares: {4: {people: [{...sam, permission: 1}], teams: []}}, refuses: () => true}))
		const wrapper = await dialog(groceries)

		await wrapper.find('button[aria-label="Stop sharing with Sam Example (sam)"]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[role="alert"]').text()).toBe('Forbidden')
		expect(rows(wrapper)).toEqual(['Robin Example (robin): Owner', 'Sam Example (sam): Can edit'])
	})

	it('says so when people can\'t be searched for, or the teams can\'t be loaded', async () => {
		const groceries = mine()
		server(world(groceries, {teams: [{id: 9, name: 'Household'}], fails: path => path === '/users' || path === '/teams'}))
		const wrapper = await dialog(groceries)
		await wrapper.find('input[type="search"]').setValue('sam')
		await vi.waitFor(() => expect(wrapper.findAll('[role="alert"]').map(each => each.text())).toEqual([
			'The server has a problem. Try again in a moment.',
			'The server has a problem. Try again in a moment.',
		]))
		expect(wrapper.find('p[role="status"]').exists()).toBe(false)
		expect(wrapper.find('select[id$="-team"]').exists()).toBe(false)
	})

	it('only shows who has the list to someone who can\'t manage it', async () => {
		const theirs: Stored = {...list(4, 'Groceries', 100, 0, 1), owner: sam, is_shared: true}
		// The server keeps a team's name from someone who isn't in it.
		server(world(theirs, {shares: {4: {people: [{...robin, permission: 1}, {...kim, permission: 0}], teams: [{id: 9, name: '', permission: 2}]}}}))
		const wrapper = await dialog(theirs)

		expect(wrapper.find('h2').text()).toBe('Who “Groceries” is shared with')
		expect(rows(wrapper)).toEqual(['Sam Example (sam): Owner', 'Robin Example (robin): Can edit', 'kim: Can view', 'A team you aren\'t in: Can manage'])
		expect(wrapper.find('select').exists()).toBe(false)
		expect(wrapper.find('input').exists()).toBe(false)
		expect(wrapper.text()).toContain('Only someone who can manage this list changes who it is shared with.')
	})

	it('asks for nothing while it is shut', async () => {
		const groceries = mine()
		const {asked} = server(world(groceries))
		await startSession()
		mount(ShareListDialog, {
			props: {list: groceries as List, open: false},
			global: {plugins: [[VueQueryPlugin, {queryClient: new QueryClient()}]]},
		})
		await flushPromises()
		expect(asked.filter(address => address.startsWith('/projects/'))).toEqual([])
	})
})
