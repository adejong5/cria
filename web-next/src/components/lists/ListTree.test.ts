import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import ListTree from '@/components/lists/ListTree.vue'
import CToasts from '@/components/ui/CToasts.vue'
import {useToasts} from '@/components/ui/toasts'
import {FOLDED_KEY, resetFolded} from '@/lists/folded'
import {list, server, standInDialogs, type Stored} from '@/lists/testServer'

const page = {render: () => null}

async function tree(queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})) {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{path: '/lists', name: 'lists', component: page}, {path: '/lists/:id', name: 'list', component: page}],
	})
	await router.push('/lists')
	const wrapper = mount(ListTree, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return wrapper
}

type Tree = Awaited<ReturnType<typeof tree>>

/** The rows as shown: indented by two spaces for each group they are in. */
function shown(wrapper: Tree): string[] {
	return wrapper.findAll('li[data-list]').map(row => '  '.repeat(Math.round(parseFloat((row.element as HTMLElement).style.paddingLeft) / 0.875)) + row.find('a').text())
}

async function choose(wrapper: Tree, title: string, entry: string): Promise<void> {
	const row = wrapper.findAll('li[data-list]').find(each => each.find('a').text() === title)!
	await row.find('button[aria-haspopup="menu"]').trigger('click')
	await row.findAll('[role="menuitem"]').find(each => each.text() === entry)!.trigger('click')
	await flushPromises()
}

let mounted: Tree | undefined

beforeEach(async () => {
	standInDialogs()
	// Toasts outlive the test that showed them.
	for (const toast of [...useToasts().toasts.value]) {
		useToasts().dismiss(toast.id)
	}
	localStorage.clear()
	resetFolded()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
})

afterEach(() => {
	mounted?.unmount()
	mounted = undefined
	vi.unstubAllGlobals()
})

const some = () => [
	list(-2, 'My Open Tasks', 0), list(1, 'Inbox', 10),
	list(2, 'Planning', 100), list(3, 'Work', 200), list(4, 'Clients', 100, 3), list(5, 'Admin', 200, 3), list(6, 'Groceries', 300),
]

describe('ListTree', () => {
	it('shows lists inside their groups, without the Inbox and what isn\'t a list', async () => {
		server({lists: some()})
		await startSession()
		mounted = await tree()
		await vi.waitFor(() => expect(shown(mounted!)).toEqual(['Planning', 'Work', '  Clients', '  Admin', 'Groceries']))
	})

	it('folds a group, and remembers it', async () => {
		server({lists: some()})
		await startSession()
		mounted = await tree()
		const fold = mounted.find('button[aria-label="Fold Work"]')
		expect(fold.attributes('aria-expanded')).toBe('true')

		await fold.trigger('click')
		expect(shown(mounted)).toEqual(['Planning', 'Work', 'Groceries'])
		expect(mounted.find('button[aria-label="Open Work"]').attributes('aria-expanded')).toBe('false')
		expect(JSON.parse(localStorage.getItem(FOLDED_KEY)!)).toEqual([3])

		// Only a group has something to fold.
		expect(mounted.find('button[aria-label="Fold Planning"]').exists()).toBe(false)
	})

	it('moves a list from its menu, shows it at once, and tells the server', async () => {
		const sent = server({lists: some()})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Planning', 'Move down')
		expect(shown(mounted)).toEqual(['Work', '  Clients', '  Admin', 'Planning', 'Groceries'])
		expect(sent).toEqual([{method: 'PUT', path: '/projects/2', body: expect.objectContaining({title: 'Planning', position: 250})}])
		expect(sent[0]!.body).not.toHaveProperty('parent_project_id')
		expect(mounted.find('[aria-live="polite"]').text()).toBe('Planning moved down.')
		// The keyboard stays with the row that moved.
		expect(document.activeElement?.getAttribute('aria-label')).toBe('More for Planning')

		await choose(mounted, 'Groceries', 'Move into “Planning”')
		expect(shown(mounted)).toEqual(['Work', '  Clients', '  Admin', 'Planning', '  Groceries'])
		expect(sent[1]).toMatchObject({path: '/projects/6', body: {parent_project_id: 2}})
	})

	it('tells a screen reader of the same move made twice', async () => {
		server({lists: [list(2, 'One', 100), list(3, 'Two', 200), list(4, 'Three', 300)]})
		await startSession()
		mounted = await tree()
		const live = mounted.find('[aria-live="polite"]')

		await choose(mounted, 'One', 'Move down')
		expect(live.text()).toBe('One moved down.')

		// The same words again: the place is emptied first, which is what gets them read out.
		const read: string[] = []
		const watching = new MutationObserver(() => read.push(live.text()))
		watching.observe(live.element, {childList: true, characterData: true, subtree: true})
		await choose(mounted, 'One', 'Move down')
		watching.disconnect()
		expect(read).toEqual(['', 'One moved down.'])
	})

	it('keeps the keyboard on a list that moves inside a group', async () => {
		server({lists: some()})
		await startSession()
		mounted = await tree()
		const button = (title: string) => mounted!.findAll('li[data-list]').find(each => each.find('a').text() === title)!.find('button[aria-haspopup="menu"]').element

		await choose(mounted, 'Clients', 'Move down')
		expect(shown(mounted)).toEqual(['Planning', 'Work', '  Admin', '  Clients', 'Groceries'])
		expect(document.activeElement).toBe(button('Clients'))

		// Into the list above: the same row from the top, one deeper.
		await choose(mounted, 'Clients', 'Move into “Admin”')
		expect(shown(mounted)).toEqual(['Planning', 'Work', '  Admin', '    Clients', 'Groceries'])
		expect(document.activeElement).toBe(button('Clients'))
	})

	it('leaves a shared list in its owner\'s group when it is put in another order', async () => {
		// "Shared" is in group 99, which this person can't see.
		const sent = server({lists: [list(2, 'Mine', 100), list(3, 'Shared', 200, 99)]})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Shared', 'Move up')
		expect(shown(mounted)).toEqual(['Shared', 'Mine'])
		expect(sent[0]).toMatchObject({path: '/projects/3', body: {position: 50}})
		// Its group isn't sent at all: the server keeps the one it has.
		expect(sent[0]!.body).not.toHaveProperty('parent_project_id')
	})

	it('puts a list at the end of the group chosen for it in the dialog', async () => {
		const sent = server({lists: some()})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Planning', 'Edit…')
		await mounted.findAll('dialog select option').find(each => each.text().trim() === 'Work')!.setValue()
		await mounted.find('dialog form').trigger('submit')
		await flushPromises()
		expect(sent[0]).toMatchObject({path: '/projects/2', body: {parent_project_id: 3}})
		expect((sent[0]!.body as Stored).position).toBeGreaterThan(200)
		expect(shown(mounted)).toEqual(['Work', '  Clients', '  Admin', '  Planning', 'Groceries'])
	})

	it('keeps the keyboard in the tree it was in, when the page has two', async () => {
		server({lists: some()})
		await startSession()
		// As on the Lists screen: the sidebar's tree comes first on the page.
		const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
		const sidebar = await tree(queryClient)
		mounted = await tree(queryClient)

		await choose(mounted, 'Planning', 'Move down')
		const here = mounted.findAll('li[data-list]').find(each => each.find('a').text() === 'Planning')!
		expect(document.activeElement).toBe(here.find('button[aria-haspopup="menu"]').element)
		sidebar.unmount()
	})

	it('lets only someone with the say over a list choose its group', async () => {
		server({lists: [list(2, 'Mine', 100), list(3, 'Mine to write', 200, 0, 1)]})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Mine to write', 'Edit…')
		expect(mounted.find('dialog select').exists()).toBe(false)

		await mounted.find('dialog button[aria-label="Close"]').trigger('click')
		await choose(mounted, 'Mine', 'Edit…')
		expect(mounted.find('dialog select').exists()).toBe(true)
	})

	it('offers only the moves there are', async () => {
		server({lists: some()})
		await startSession()
		mounted = await tree()
		const row = mounted.findAll('li[data-list]').find(each => each.find('a').text() === 'Clients')!
		await row.find('button[aria-haspopup="menu"]').trigger('click')
		expect(row.findAll('[role="menuitem"]').map(each => each.text())).toEqual(['Edit…', 'New list inside…', 'Departments…', 'Move down', 'Move out of its group', 'Share…', 'Delete completed tasks…', 'Archive', 'Delete…'])
	})

	it('gives someone who may only read a list nothing to do with it', async () => {
		server({lists: [list(2, 'Shared with me', 100, 0, 0), list(3, 'Mine to write', 200, 0, 1)]})
		await startSession()
		mounted = await tree()
		const rows = mounted.findAll('li[data-list]')
		expect(rows[0]!.find('button[aria-haspopup="menu"]').exists()).toBe(false)
		expect(rows[0]!.attributes('draggable')).toBe('false')

		await rows[1]!.find('button[aria-haspopup="menu"]').trigger('click')
		expect(rows[1]!.findAll('[role="menuitem"]').map(each => each.text())).toEqual(['Edit…', 'New list inside…', 'Departments…', 'Delete completed tasks…'])
	})

	it('offers no move into a group the person doesn\'t have the say over', async () => {
		// "Theirs" is shared for writing, which isn't enough to move a list into it; "Mine" is below it.
		server({lists: [list(2, 'Theirs', 100, 0, 1), list(3, 'Mine', 200), list(4, 'Inside theirs', 100, 2, 2)]})
		await startSession()
		mounted = await tree()

		const mine = mounted.findAll('li[data-list]').find(each => each.find('a').text() === 'Mine')!
		await mine.find('button[aria-haspopup="menu"]').trigger('click')
		expect(mine.findAll('[role="menuitem"]').map(each => each.text())).toEqual(['Edit…', 'New list inside…', 'Departments…', 'Move up', 'Share…', 'Delete completed tasks…', 'Archive', 'Delete…'])

		// Out of a group is to the top, which is anyone's.
		const inside = mounted.findAll('li[data-list]').find(each => each.find('a').text() === 'Inside theirs')!
		await inside.find('button[aria-haspopup="menu"]').trigger('click')
		expect(inside.findAll('[role="menuitem"]').map(each => each.text())).toContain('Move out of its group')
	})

	it('lets a list move up and down inside a group that is only shared for writing', async () => {
		const sent = server({lists: [list(2, 'Theirs', 100, 0, 1), list(3, 'First', 100, 2), list(4, 'Second', 200, 2)]})
		await startSession()
		mounted = await tree()

		const row = mounted.findAll('li[data-list]').find(each => each.find('a').text() === 'Second')!
		await row.find('button[aria-haspopup="menu"]').trigger('click')
		expect(row.findAll('[role="menuitem"]').map(each => each.text())).toEqual(['Edit…', 'New list inside…', 'Departments…', 'Move up', 'Move into “First”', 'Move out of its group', 'Share…', 'Delete completed tasks…', 'Archive', 'Delete…'])
		await row.find('button[aria-haspopup="menu"]').trigger('click')

		await choose(mounted, 'Second', 'Move up')
		expect(shown(mounted)).toEqual(['Theirs', '  Second', '  First'])
		// In another order only: the group isn't sent, and the server keeps it.
		expect(sent[0]!.body).not.toHaveProperty('parent_project_id')
	})

	it('sends a list\'s group only when it changes', async () => {
		const sent = server({lists: some()})
		await startSession()
		mounted = await tree()

		// A new name, written from what this tab last saw: a move made elsewhere meanwhile stays.
		await choose(mounted, 'Clients', 'Edit…')
		await mounted.find('dialog input').setValue('Customers')
		await mounted.find('dialog form').trigger('submit')
		await flushPromises()
		expect(sent[0]).toMatchObject({path: '/projects/4', body: {title: 'Customers', position: 100}})
		expect(sent[0]!.body).not.toHaveProperty('parent_project_id')

		await choose(mounted, 'Work', 'Archive')
		expect(sent[1]!.body).not.toHaveProperty('parent_project_id')

		await choose(mounted, 'Groceries', 'Move into “Planning”')
		expect(sent[2]).toMatchObject({path: '/projects/6', body: {parent_project_id: 2}})
	})

	it('lets a new list go into a group that is only shared for writing, but not an old one', async () => {
		server({lists: [list(2, 'Theirs', 100, 0, 1), list(3, 'Mine', 200)]})
		await startSession()
		mounted = await tree()
		const groups = () => mounted!.findAll('dialog select option').map(each => each.text().trim())

		await choose(mounted, 'Mine', 'Edit…')
		expect(groups()).toEqual(['None'])
		await mounted.find('dialog button[aria-label="Close"]').trigger('click')

		await choose(mounted, 'Theirs', 'New list inside…')
		expect(groups()).toEqual(['None', 'Theirs', 'Mine'])
	})

	it('tells of each failed move, and keeps a later one that worked', async () => {
		// The server refuses to move Planning, and takes the move of Groceries.
		server({lists: some(), refuses: path => path === '/projects/2'})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Planning', 'Move down')
		await choose(mounted, 'Groceries', 'Move up')
		await vi.waitFor(() => expect(shown(mounted!)).toEqual(['Planning', 'Groceries', 'Work', '  Clients', '  Admin']))
	})

	it('takes the lists inside an archived group away with it, at once', async () => {
		server({lists: some()})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Work', 'Archive')
		expect(shown(mounted)).toEqual(['Planning', 'Groceries'])
	})

	it('puts a moved list back when the server refuses', async () => {
		const lists = some()
		server({lists})
		await startSession()
		mounted = await tree()
		vi.stubGlobal('fetch', vi.fn(async (input: Request) => input.method === 'PUT'
			? new Response(JSON.stringify({status: 403, detail: 'Forbidden'}), {status: 403, headers: {'Content-Type': 'application/problem+json'}})
			: new Response(JSON.stringify({items: lists, page: 1, total_pages: 1}), {status: 200, headers: {'Content-Type': 'application/json'}})))

		await choose(mounted, 'Planning', 'Move down')
		await vi.waitFor(() => expect(shown(mounted!)).toEqual(['Planning', 'Work', '  Clients', '  Admin', 'Groceries']))
	})

	it('marks a shared list, and lets whoever sees it see who else does', async () => {
		server({lists: [{...list(2, 'Mine', 100), is_shared: true}, list(3, 'Private', 200), {...list(4, 'Theirs', 300, 0, 0), is_shared: true}]})
		await startSession()
		mounted = await tree()
		const row = (title: string) => mounted!.findAll('li[data-list]').find(each => each.find('a').text() === title)!

		expect(row('Mine').find('svg[aria-label="Shared"]').exists()).toBe(true)
		expect(row('Private').find('svg[aria-label="Shared"]').exists()).toBe(false)

		// Shared for reading only: nothing to do with it but to see who has it.
		await row('Theirs').find('button[aria-haspopup="menu"]').trigger('click')
		expect(row('Theirs').findAll('[role="menuitem"]').map(each => each.text())).toEqual(['Shared with…'])

		await choose(mounted, 'Mine', 'Share…')
		expect(mounted.find('dialog[open] h2').text()).toBe('Share “Mine”')
	})

	it('makes a new list and goes to it', async () => {
		const sent = server({lists: some()})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Work', 'New list inside…')
		await mounted.find('dialog[open] input').setValue('  Invoices ')
		await mounted.find('dialog[open] form').trigger('submit')
		await flushPromises()

		expect(sent).toEqual([{method: 'POST', path: '/projects', body: expect.objectContaining({title: 'Invoices', parent_project_id: 3})}])
		expect(shown(mounted)).toEqual(['Planning', 'Work', '  Clients', '  Admin', '  Invoices', 'Groceries'])
		expect(mounted.vm.$router.currentRoute.value.fullPath).toBe('/lists/7')
	})

	it('deletes a group with what is inside it, and brings it all back with Undo', async () => {
		const sent = server({lists: some()})
		await startSession()
		mounted = await tree()
		const toasts = mount(CToasts, {attachTo: document.body})

		await choose(mounted, 'Work', 'Delete…')
		const dialog = mounted.find('dialog[open]')
		expect(dialog.find('h2').text()).toBe('Delete “Work”?')
		expect(dialog.findAll('li').map(each => each.text())).toEqual(['Clients', 'Admin'])
		await dialog.findAll('button').find(each => each.text() === 'Delete')!.trigger('click')
		await flushPromises()
		expect(sent[0]).toMatchObject({method: 'DELETE', path: '/projects/3'})
		expect(shown(mounted)).toEqual(['Planning', 'Groceries'])
		expect(toasts.text()).toContain('“Work” is in the trash.')

		await toasts.findAll('button').find(each => each.text() === 'Undo')!.trigger('click')
		await flushPromises()
		expect(sent[1]).toMatchObject({method: 'POST', path: '/projects/3/restore'})
		await vi.waitFor(() => expect(shown(mounted!)).toEqual(['Planning', 'Work', '  Clients', '  Admin', 'Groceries']))
		toasts.unmount()
	})

	it('says so when an undone delete can\'t be brought back', async () => {
		server({lists: some(), refuses: path => path.endsWith('/restore')})
		await startSession()
		mounted = await tree()
		const toasts = mount(CToasts, {attachTo: document.body})

		await choose(mounted, 'Planning', 'Delete…')
		await mounted.find('dialog[open]').findAll('button').find(each => each.text() === 'Delete')!.trigger('click')
		await flushPromises()
		await toasts.findAll('button').find(each => each.text() === 'Undo')!.trigger('click')
		await flushPromises()
		expect(toasts.text()).toContain('Forbidden')
		toasts.unmount()
	})

	it('tells a screen reader that a refused move was taken back, not that it was made', async () => {
		server({lists: some(), refuses: path => path === '/projects/2'})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Planning', 'Move down')
		await flushPromises()
		expect(mounted.find('[aria-live="polite"]').text()).toBe('Planning couldn\'t be moved, and is back where it was.')
	})

	it('names the group of a shared list as one that isn\'t shared, and leaves it there', async () => {
		// "Shared" is in group 99, which this person can't see.
		const sent = server({lists: [list(2, 'Mine', 100), list(3, 'Shared', 200, 99)]})
		await startSession()
		mounted = await tree()

		await choose(mounted, 'Shared', 'Edit…')
		const select = mounted.find('dialog[open] select')
		expect((select.element as HTMLSelectElement).selectedOptions[0]?.text.trim()).toBe('A group that isn\'t shared with you')
		await mounted.find('dialog[open] input').setValue('Shared, renamed')
		await mounted.find('dialog[open] form').trigger('submit')
		await flushPromises()
		expect(sent[0]).toMatchObject({path: '/projects/3', body: {title: 'Shared, renamed'}})
		expect(sent[0]!.body).not.toHaveProperty('parent_project_id')
	})

	it('says so when the lists can\'t be loaded', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({status: 500, detail: 'boom'}), {status: 500, headers: {'Content-Type': 'application/problem+json'}})))
		mounted = await tree()
		await vi.waitFor(() => expect(mounted!.find('[role="alert"]').text()).toBe('The server has a problem. Try again in a moment.'))
	})
})
