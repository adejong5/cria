import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {createMemoryHistory, createRouter, RouterView} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import ListMenu from '@/components/lists/ListMenu.vue'
import CToasts from '@/components/ui/CToasts.vue'
import {useToasts} from '@/components/ui/toasts'
import {list, server, standInDialogs, type Stored} from '@/lists/testServer'

const page = {render: () => null}

async function menuOf(stored: Stored[], id: number) {
	const sent = server({lists: stored})
	await startSession()
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{path: '/lists', name: 'lists', component: page}, {path: '/lists/:id', name: 'list', component: ListMenu, props: route => ({id: Number(route.params.id)})}],
	})
	await router.push(`/lists/${id}`)
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	// As on the list's page: the menu is gone with the page when it is left.
	const wrapper = mount(RouterView, {global: {plugins: [router, [VueQueryPlugin, {queryClient}]]}, attachTo: document.body})
	await flushPromises()
	return {wrapper, sent, router, queryClient}
}

type Menu = Awaited<ReturnType<typeof menuOf>>['wrapper']

async function entries(wrapper: Menu): Promise<string[]> {
	await wrapper.find('button[aria-haspopup="menu"]').trigger('click')
	return wrapper.findAll('[role="menuitem"]').map(each => each.text())
}

async function choose(wrapper: Menu, entry: string): Promise<void> {
	await entries(wrapper)
	await wrapper.findAll('[role="menuitem"]').find(each => each.text() === entry)!.trigger('click')
	await flushPromises()
}

let mounted: Menu | undefined

beforeEach(() => {
	standInDialogs()
	for (const toast of [...useToasts().toasts.value]) {
		useToasts().dismiss(toast.id)
	}
	localStorage.clear()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
})

afterEach(() => {
	mounted?.unmount()
	mounted = undefined
	vi.unstubAllGlobals()
})

const some = () => [list(1, 'Inbox', 10), list(2, 'Planning', 100), list(3, 'Work', 200), list(4, 'Clients', 100, 3)]

describe('ListMenu', () => {
	it('has what the list of lists has for a list, without the moving and the new list inside', async () => {
		const {wrapper} = await menuOf(some(), 2)
		mounted = wrapper
		expect(wrapper.find('button[aria-haspopup="menu"]').attributes('aria-label')).toBe('More for Planning')
		expect(await entries(wrapper)).toEqual(['Edit…', 'Departments…', 'Share…', 'Delete completed tasks…', 'Archive', 'Delete…'])
	})

	it('gives who may write a list no sharing, archiving or deleting', async () => {
		const {wrapper} = await menuOf([list(1, 'Inbox', 10), list(2, 'Planning', 100, 0, 1)], 2)
		mounted = wrapper
		expect(await entries(wrapper)).toEqual(['Edit…', 'Departments…', 'Delete completed tasks…'])
	})

	it('lets who may only read a shared list see who else does, and nothing else', async () => {
		const {wrapper} = await menuOf([list(1, 'Inbox', 10), {...list(2, 'Planning', 100, 0, 0), is_shared: true}], 2)
		mounted = wrapper
		expect(await entries(wrapper)).toEqual(['Shared with…'])
	})

	it('is not there for a list that is only read and not shared', async () => {
		const {wrapper} = await menuOf([list(1, 'Inbox', 10), list(2, 'Planning', 100, 0, 0)], 2)
		mounted = wrapper
		expect(wrapper.find('button[aria-haspopup="menu"]').exists()).toBe(false)
	})

	it('changes the list from its dialog', async () => {
		const {wrapper, sent} = await menuOf(some(), 2)
		mounted = wrapper
		await choose(wrapper, 'Edit…')
		const dialog = wrapper.find('dialog[open]')
		expect((dialog.find('input').element as HTMLInputElement).value).toBe('Planning')
		await dialog.find('input').setValue('Plans')
		await dialog.find('form').trigger('submit')
		await flushPromises()
		expect(sent[0]).toMatchObject({method: 'PUT', path: '/projects/2', body: {title: 'Plans'}})
		expect(wrapper.find('button[aria-haspopup="menu"]').attributes('aria-label')).toBe('More for Plans')
	})

	it('archives the list, goes on to all the lists, and brings it back with Undo', async () => {
		const {wrapper, sent, router} = await menuOf(some(), 2)
		mounted = wrapper
		const toasts = mount(CToasts, {attachTo: document.body})
		await choose(wrapper, 'Archive')
		expect(sent[0]).toMatchObject({method: 'PUT', path: '/projects/2', body: {is_archived: true}})
		expect(router.currentRoute.value.name).toBe('lists')
		// The menu went with the page: Undo works all the same.
		expect(wrapper.find('button[aria-haspopup="menu"]').exists()).toBe(false)
		expect(toasts.text()).toContain('“Planning” is archived.')
		await toasts.findAll('button').find(each => each.text() === 'Undo')!.trigger('click')
		await flushPromises()
		expect(sent[1]).toMatchObject({method: 'PUT', path: '/projects/2', body: {is_archived: false}})
		toasts.unmount()
	})

	it('takes nobody off another page who went there while the list was being archived', async () => {
		const {wrapper, sent, router} = await menuOf(some(), 2)
		mounted = wrapper
		await entries(wrapper)
		await wrapper.findAll('[role="menuitem"]').find(each => each.text() === 'Archive')!.trigger('click')
		// Gone to another list before the server has answered.
		await router.push('/lists/3')
		await flushPromises()
		expect(sent[0]).toMatchObject({method: 'PUT', path: '/projects/2', body: {is_archived: true}})
		expect(router.currentRoute.value.fullPath).toBe('/lists/3')
	})

	it('stays on the list when the server won\'t archive it, and says so', async () => {
		const {wrapper, router} = await menuOf(some(), 2)
		mounted = wrapper
		const toasts = mount(CToasts, {attachTo: document.body})
		vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({title: 'Forbidden', status: 403, detail: 'This list is not yours to archive.'}), {status: 403, headers: {'Content-Type': 'application/problem+json'}}))))
		await choose(wrapper, 'Archive')
		// The server's own words, when it has some.
		expect(toasts.text()).toContain('This list is not yours to archive.')
		expect(toasts.text()).not.toContain('is archived')
		// And whoever asked is still on the list's page.
		expect(router.currentRoute.value.name).toBe('list')
		toasts.unmount()
	})

	it('deletes a group after saying what goes with it, and goes on to all the lists', async () => {
		const {wrapper, sent, router} = await menuOf(some(), 3)
		mounted = wrapper
		await choose(wrapper, 'Delete…')
		const dialog = wrapper.find('dialog[open]')
		expect(dialog.find('h2').text()).toBe('Delete “Work”?')
		expect(dialog.findAll('li').map(each => each.text())).toEqual(['Clients'])
		await dialog.findAll('button').find(each => each.text() === 'Delete')!.trigger('click')
		await flushPromises()
		expect(sent[0]).toMatchObject({method: 'DELETE', path: '/projects/3'})
		expect(router.currentRoute.value.name).toBe('lists')
	})
	it('offers nothing for a list that is gone from the lists, deleted elsewhere', async () => {
		const stored = some()
		const {wrapper, queryClient} = await menuOf(stored, 2)
		mounted = wrapper
		expect(wrapper.find('button[aria-haspopup="menu"]').exists()).toBe(true)
		stored.splice(stored.findIndex(each => each.id === 2), 1)
		await queryClient.invalidateQueries()
		await flushPromises()
		expect(wrapper.find('button[aria-haspopup="menu"]').exists()).toBe(false)
	})
})
