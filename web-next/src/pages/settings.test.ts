// @vitest-environment jsdom
import {readdirSync} from 'node:fs'
import {resolve} from 'node:path'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount, type VueWrapper} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {h} from 'vue'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, settingsSaved, startSession, useSession} from '@/auth/session'
import {fromNow, makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import SettingsPage from '@/pages/SettingsPage.vue'
import {LANGUAGES, languageName} from '@/settings/languages'
import {type StoredAccount, TOTP_CODE} from '@/settings/testAccount'
import {setNow, useNow} from '@/tasks/now'
import {server, taskList, type World} from '@/tasks/testServer'
import {THEME_SETTING, useAccountTheme} from '@/theme/account'
import {defaultTheme} from '@/theme/themes'
import {useTheme} from '@/theme/useTheme'

enableAutoUnmount(afterEach)

const Screen = {render: () => h('p', 'a screen')}
const routes = [
	{path: '/settings', name: 'settings', component: SettingsPage},
	{path: '/settings/notifications', name: 'notification-settings', component: Screen},
	{path: '/settings/calendar', name: 'calendar-settings', component: Screen},
	{path: '/login', name: 'login', component: Screen},
]

/** The page, with the theme kept on the account as the app does (App.vue). */
const Whole = {
	setup() {
		useAccountTheme()
		return () => h(SettingsPage)
	},
}

async function open(world: World) {
	const sent = server(world)
	await startSession()
	await flushPromises()
	const router = createRouter({history: createMemoryHistory(), routes})
	await router.push('/settings')
	const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
	const wrapper = mount(Whole, {
		global: {plugins: [router, [VueQueryPlugin, {queryClient}]]},
		attachTo: document.body,
	})
	await flushPromises()
	return {wrapper, sent}
}

/** It is Wednesday 23 December 2026, noon in UTC. */
const home = (account: StoredAccount = {}, more: Partial<World> = {}): World => ({
	inbox: 1,
	lists: [taskList(1, 'Inbox'), taskList(2, 'Home')],
	tasks: [],
	account: {server: {totp_enabled: true, caldav_enabled: true, email_reminders_enabled: true}, ...account},
	...more,
})

const section = (wrapper: VueWrapper, name: string) => wrapper.find(`[data-section="${name}"]`)

async function choose(wrapper: VueWrapper, selector: string, value: string): Promise<void> {
	await wrapper.find(`${selector} select`).setValue(value)
	await flushPromises()
}

async function fill(wrapper: ReturnType<VueWrapper['find']>, values: string[]): Promise<void> {
	const fields = wrapper.findAll('input')
	for (const [index, value] of values.entries()) {
		await fields[index]?.setValue(value)
	}
	await wrapper.trigger('submit')
	await flushPromises()
}

/** What the last save of the general settings carried. */
const saved = (sent: {method: string, path: string, body: unknown}[]) => sent.filter(each => each.path === '/user/settings/general').at(-1)?.body as Record<string, unknown> | undefined

beforeEach(() => {
	localStorage.clear()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: fromNow(600), sid: 'here'}))
	resetSession()
	setupClient()
	setNow(new Date('2026-12-23T12:00:00Z'))
	useTheme().choose({theme: defaultTheme, mode: 'system'})
	// The pictures' bytes get an address the test DOM can't make.
	vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: vi.fn(() => 'blob:picture'), revokeObjectURL: vi.fn()}))
	localStorage.removeItem('cria.theme')
})

afterEach(() => {
	vi.unstubAllGlobals()
	document.body.innerHTML = ''
})

describe('date, time and language', () => {
	it('saves a time zone and nothing else, and "today" moves at once', async () => {
		// Noon in UTC on the 23rd is already the 24th in Kiritimati.
		const world = home({zones: ['Pacific/Kiritimati', 'UTC'], frontend: {color_schema: 'dark'}}, {style: 'vikunja'})
		const {wrapper, sent} = await open(world)
		const {today} = useNow()
		expect(today.value).toBe('2026-12-23')
		await choose(wrapper, '[data-timezone]', 'Pacific/Kiritimati')
		expect(today.value).toBe('2026-12-24')
		// Only what changed is sent: what else is on the account stays as it is.
		expect(sent).toEqual([{method: 'PATCH', path: '/user/settings/general', body: {timezone: 'Pacific/Kiritimati'}}])
		expect(useSession().user.value?.settings?.frontend_settings).toEqual({quick_add_magic_mode: 'vikunja', color_schema: 'dark'})
		expect(section(wrapper, 'general').find('[data-saved]').text()).toBe('The time zone is saved.')
	})

	it('saves the first day of the week, the language and the inbox', async () => {
		const {wrapper, sent} = await open(home())
		await choose(wrapper, '[data-week-start]', '0')
		expect(saved(sent)?.week_start).toBe(0)
		await choose(wrapper, '[data-language]', 'de-DE')
		expect(saved(sent)?.language).toBe('de-DE')
		await choose(wrapper, '[data-inbox]', '2')
		expect(saved(sent)?.default_project_id).toBe(2)
		expect(useSession().user.value?.settings).toMatchObject({week_start: 0, language: 'de-DE', default_project_id: 2})
	})

	it('has every setting in effect after the app is opened again', async () => {
		const world = home()
		const first = await open(world)
		await choose(first.wrapper, '[data-week-start]', '6')
		await choose(first.wrapper, '[data-language]', 'fr-FR')
		await first.wrapper.find('[data-overdue] input').setValue(true)
		await flushPromises()
		await fill(first.wrapper.find('[data-name-form]'), ['Robin Example'])
		first.wrapper.unmount()
		resetSession()

		const {wrapper} = await open(world)
		expect((wrapper.find('[data-week-start] select').element as HTMLSelectElement).value).toBe('6')
		expect((wrapper.find('[data-language] select').element as HTMLSelectElement).value).toBe('fr-FR')
		expect((wrapper.find('[data-overdue] input').element as HTMLInputElement).checked).toBe(true)
		expect((wrapper.find('[data-name-form] input').element as HTMLInputElement).value).toBe('Robin Example')
	})

	it('says so when a setting isn\'t saved, and it is not in effect', async () => {
		const {wrapper} = await open(home({}, {refuses: () => true}))
		await choose(wrapper, '[data-week-start]', '0')
		expect(section(wrapper, 'general').find('[role="alert"]').text()).toBe('Forbidden')
		expect(useSession().user.value?.settings?.week_start).toBe(1)
		expect((wrapper.find('[data-week-start] select').element as HTMLSelectElement).value).toBe('1')
	})

	it('saves two quick changes one after the other', async () => {
		let release = () => {}
		const held = new Promise<void>(resolve => {
			release = resolve
		})
		let first = true
		const world = home({}, {holdsChange: () => {
			const hold = first ? held : undefined
			first = false
			return hold
		}})
		const {wrapper, sent} = await open(world)
		await wrapper.find('[data-week-start] select').setValue('0')
		await wrapper.find('[data-language] select').setValue('de-DE')
		await flushPromises()
		// The second waits for the first, which the server hasn't answered: it isn't sent yet.
		expect(sent.asked.filter(path => path === '/user/settings/general')).toHaveLength(1)
		release()
		await flushPromises()
		const saves = sent.filter(each => each.path === '/user/settings/general').map(each => each.body as Record<string, unknown>)
		expect(saves).toEqual([{week_start: 0}, {language: 'de-DE'}])
		expect(useSession().user.value?.settings).toMatchObject({week_start: 0, language: 'de-DE'})
	})

	it('doesn\'t give one person\'s saved settings to whoever signed in meanwhile', async () => {
		await open(home())
		// A save that began for someone else lands: it is not this person's.
		settingsSaved(2, settings => ({...settings, week_start: 0}))
		expect(useSession().user.value?.settings?.week_start).toBe(1)
		settingsSaved(1, settings => ({...settings, week_start: 0}))
		expect(useSession().user.value?.settings?.week_start).toBe(0)
	})

	it('takes "nothing changed" from the server as saved', async () => {
		const {wrapper} = await open(home({unchanged: true}))
		await choose(wrapper, '[data-week-start]', '0')
		expect(section(wrapper, 'general').find('[data-saved]').text()).toBe('The first day of the week is saved.')
		expect(section(wrapper, 'general').find('[role="alert"]').exists()).toBe(false)
	})

	it('shows the time that was before when a new one isn\'t saved', async () => {
		const {wrapper} = await open(home({settings: {overdue_tasks_reminders_enabled: true}}, {refuses: () => true}))
		await wrapper.find('[data-overdue-time]').setValue('07:30')
		await flushPromises()
		expect((wrapper.find('[data-overdue-time]').element as HTMLInputElement).value).toBe('09:00')
		await wrapper.find('[data-picture-from] select').setValue('marble')
		await flushPromises()
		expect((wrapper.find('[data-picture-from] select').element as HTMLSelectElement).value).toBe('initials')
	})

	it('offers the languages the server has', () => {
		const files = readdirSync(resolve(__dirname, '../../../pkg/i18n/lang')).map(file => file.replace(/\.json$/, '')).sort()
		expect([...LANGUAGES].sort()).toEqual(files)
		expect(languageName('de-DE')).toContain('Deutsch')
		expect(languageName('en')).toBe('English')
	})
})

describe('reminders by email', () => {
	it('turns the daily summary on and sets its time', async () => {
		const {wrapper, sent} = await open(home())
		expect(wrapper.find('[data-overdue-time]').exists()).toBe(false)
		await wrapper.find('[data-overdue] input').setValue(true)
		await flushPromises()
		expect(saved(sent)?.overdue_tasks_reminders_enabled).toBe(true)
		await wrapper.find('[data-overdue-time]').setValue('07:30')
		await flushPromises()
		expect(saved(sent)).toEqual({overdue_tasks_reminders_time: '07:30'})
		await wrapper.find('[data-email-reminders] input').setValue(true)
		await flushPromises()
		expect(saved(sent)?.email_reminders_enabled).toBe(true)
		expect(wrapper.find('[data-no-mail]').exists()).toBe(false)
	})

	it('says so when the server sends no email reminders', async () => {
		const {wrapper} = await open(home({server: {email_reminders_enabled: false}}))
		expect(wrapper.find('[data-no-mail]').exists()).toBe(true)
	})
})

describe('hours kept free of tasks', () => {
	const hours = (sent: {method: string, path: string, body: unknown}[]) => sent.filter(each => each.path === '/ai/schedule/hours').map(each => each.body)

	it('are there only where the server finds times', async () => {
		const asked = vi.spyOn(globalThis, 'fetch')
		const {wrapper} = await open(home())
		expect(wrapper.find('[data-hours]').exists()).toBe(false)
		// And not asked for either.
		expect(asked.mock.calls.some(([input]) => String(input instanceof Request ? input.url : input).includes('/ai/schedule/hours'))).toBe(false)
		asked.mockRestore()
		const ready = await open(home({}, {ai: {ready: true}}))
		expect((ready.wrapper.find('[data-hours="sleep_from"]').element as HTMLInputElement).value).toBe('22:00')
		expect((ready.wrapper.find('[data-hours="sleep_to"]').element as HTMLInputElement).value).toBe('07:00')
		expect(ready.wrapper.findAll('[data-hours-day]').filter(each => (each.element as HTMLInputElement).checked)).toHaveLength(0)
	})

	it('are saved as they are changed, in the time zone the person is in', async () => {
		const {wrapper, sent} = await open(home({}, {ai: {ready: true}}))
		await wrapper.find('[data-hours="sleep_from"]').setValue('23:30')
		await flushPromises()
		await wrapper.find('[data-hours-day="1"]').setValue(true)
		await flushPromises()
		await wrapper.find('[data-hours-day="5"]').setValue(true)
		await flushPromises()
		await wrapper.find('[data-hours-day="1"]').setValue(false)
		await flushPromises()
		const zone = (hours(sent)[0] as {timezone: string}).timezone
		expect(zone).not.toBe('')
		expect(hours(sent)).toEqual([
			{sleep_from: 1410, sleep_to: 420, work_from: 540, work_to: 1020, work_days: [], timezone: zone, shared_with: []},
			{sleep_from: 1410, sleep_to: 420, work_from: 540, work_to: 1020, work_days: [1], timezone: zone, shared_with: []},
			{sleep_from: 1410, sleep_to: 420, work_from: 540, work_to: 1020, work_days: [1, 5], timezone: zone, shared_with: []},
			{sleep_from: 1410, sleep_to: 420, work_from: 540, work_to: 1020, work_days: [5], timezone: zone, shared_with: []},
		])
		expect(wrapper.text()).toContain('Your hours are saved.')
	})

	it('keep a change that is made while another is being saved', async () => {
		let letGo = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		let held = false
		const {wrapper, sent} = await open(home({}, {ai: {ready: true}, holdsChange: path => {
			if (path !== '/ai/schedule/hours' || held) {
				return undefined
			}
			held = true
			return waits
		}}))
		await wrapper.find('[data-hours-day="1"]').setValue(true)
		await wrapper.find('[data-hours-day="5"]').setValue(true)
		letGo()
		await flushPromises()
		expect(hours(sent).map(each => (each as {work_days: number[]}).work_days)).toEqual([[1], [1, 5]])
		expect(wrapper.findAll('[data-hours-day]').filter(each => (each.element as HTMLInputElement).checked)).toHaveLength(2)
	})

	it('keep a later change showing when the one before it wasn\'t saved', async () => {
		let letGo: () => void = () => {}
		const waits = new Promise<void>(resolve => {
			letGo = resolve
		})
		let changes = 0
		const {wrapper, sent} = await open(home({}, {
			ai: {ready: true},
			holdsChange: path => path === '/ai/schedule/hours' && changes === 0 ? waits : undefined,
			// The first change only.
			refuses: (path, method) => path === '/ai/schedule/hours' && method === 'PUT' && ++changes === 1,
		}))
		await wrapper.find('[data-hours-day="1"]').setValue(true)
		await wrapper.find('[data-hours-day="5"]').setValue(true)
		letGo()
		await flushPromises()
		// The later one is all of the hours as they showed, and was saved.
		expect(hours(sent).map(each => (each as {work_days: number[]}).work_days)).toEqual([[1], [1, 5]])
		expect(wrapper.findAll('[data-hours-day]').filter(each => (each.element as HTMLInputElement).checked)).toHaveLength(2)
	})

	it('stay in the time zone they were saved in, until the person says otherwise', async () => {
		const {wrapper, sent} = await open(home({}, {ai: {ready: true, hours: {timezone: 'Pacific/Kiritimati'}}}))
		expect(wrapper.find('[data-hours-zone]').text()).toContain('These hours are in Pacific/Kiritimati time.')
		await wrapper.find('[data-hours-day="1"]').setValue(true)
		await flushPromises()
		expect((hours(sent)[0] as {timezone: string}).timezone).toBe('Pacific/Kiritimati')
		await wrapper.find('[data-hours-zone] button').trigger('click')
		await flushPromises()
		const here = (hours(sent)[1] as {timezone: string}).timezone
		expect(here).not.toBe('Pacific/Kiritimati')
		expect(wrapper.find('[data-hours-zone]').text()).toBe(`These hours are in ${here} time.`)
	})

	it('say so when they couldn\'t be loaded, and can be asked for again', async () => {
		let down = true
		const {wrapper} = await open(home({}, {ai: {ready: true}, refuses: (path, method) => down && path === '/ai/schedule/hours' && method === 'GET'}))
		expect(wrapper.find('[data-hours]').exists()).toBe(false)
		expect(wrapper.find('[data-hours-failed]').exists()).toBe(true)
		down = false
		await wrapper.find('[data-hours-failed] button').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-hours-failed]').exists()).toBe(false)
		expect((wrapper.find('[data-hours="sleep_from"]').element as HTMLInputElement).value).toBe('22:00')
	})

	it('names the people who may see when the person is free', async () => {
		const {wrapper, sent} = await open(home({}, {ai: {ready: true}}))
		const shared = wrapper.find('[data-hours-shared]')
		expect((shared.element as HTMLInputElement).value).toBe('')
		await shared.setValue(' sam, @robin  sam;')
		await flushPromises()
		expect((hours(sent)[0] as {shared_with: string[]}).shared_with).toEqual(['sam', 'robin'])
		// As the server has them.
		expect((shared.element as HTMLInputElement).value).toBe('robin, sam')

		// Emptied: nobody.
		await shared.setValue(' ')
		await flushPromises()
		expect((hours(sent)[1] as {shared_with: string[]}).shared_with).toEqual([])
		expect((shared.element as HTMLInputElement).value).toBe('')
	})

	it('show what was there again when a change isn\'t saved, or is no time', async () => {
		const {wrapper, sent} = await open(home({}, {ai: {ready: true}, refuses: (path, method) => path === '/ai/schedule/hours' && method === 'PUT'}))
		const field = wrapper.find('[data-hours="work_to"]')
		await field.setValue('18:00')
		await flushPromises()
		expect((field.element as HTMLInputElement).value).toBe('17:00')
		expect(wrapper.text()).toContain('Try again')
		await field.setValue('')
		await flushPromises()
		expect((field.element as HTMLInputElement).value).toBe('17:00')
		expect(hours(sent)).toHaveLength(1)
	})
})

describe('how long tasks take', () => {
	const box = (wrapper: VueWrapper) => wrapper.find<HTMLInputElement>('[data-section="estimates"] input[type="checkbox"]')

	it('is there only where the server estimates tasks', async () => {
		expect(box((await open(home())).wrapper).exists()).toBe(false)
		expect(box((await open(home({}, {ai: {ready: true}}))).wrapper).exists()).toBe(false)
		const {wrapper} = await open(home({}, {ai: {ready: true, estimates: {}}}))
		expect(box(wrapper).element.checked).toBe(true)
	})

	it('saves that the person wants none, and says so', async () => {
		const world = home({}, {ai: {ready: true, estimates: {}}})
		const {wrapper, sent} = await open(world)
		await box(wrapper).setValue(false)
		await flushPromises()
		expect(sent.filter(each => each.path === '/ai/estimates').map(each => each.body)).toEqual([{wanted: false}])
		expect(section(wrapper, 'estimates').find('[data-saved]').text()).toBe('Your tasks are no longer estimated.')
		expect(world.ai!.estimatesWanted).toBe(false)
		await box(wrapper).setValue(true)
		await flushPromises()
		expect(section(wrapper, 'estimates').find('[data-saved]').text()).toBe('Your tasks will be estimated.')
	})

	it('shows as before when the server refuses', async () => {
		const {wrapper} = await open(home({}, {ai: {ready: true, estimates: {}}, refuses: path => path === '/ai/estimates'}))
		await box(wrapper).setValue(false)
		await flushPromises()
		expect(box(wrapper).element.checked).toBe(true)
		expect(section(wrapper, 'estimates').find('[role="alert"]').exists()).toBe(true)
	})
})

describe('adding tasks and looks', () => {
	it('saves the shortcuts where the classic app reads them, and keeps what else is kept there', async () => {
		const {wrapper, sent} = await open(home({frontend: {color_schema: 'dark'}}))
		expect((wrapper.find('[data-style] select').element as HTMLSelectElement).value).toBe('todoist')
		expect(wrapper.find('[data-style]').text()).toContain('@label, #list')
		await choose(wrapper, '[data-style]', 'off')
		expect(saved(sent)).toEqual({frontend_settings: {quick_add_magic_mode: 'disabled'}})
		await choose(wrapper, '[data-style]', 'vikunja')
		expect(saved(sent)).toEqual({frontend_settings: {quick_add_magic_mode: 'vikunja'}})
		expect(useSession().user.value?.settings?.frontend_settings).toEqual({color_schema: 'dark', quick_add_magic_mode: 'vikunja'})
		expect(wrapper.find('[data-style]').text()).toContain('*label, +list')
	})

	it('keeps a chosen theme with the account', async () => {
		const {wrapper, sent} = await open(home({frontend: {color_schema: 'dark'}}))
		const dark = wrapper.findAll('input[type="radio"]').find(input => input.attributes('value') === 'dark')
		await dark?.setValue(true)
		await flushPromises()
		expect(saved(sent)).toEqual({frontend_settings: {[THEME_SETTING]: {theme: defaultTheme, mode: 'dark'}}})
		expect(useSession().user.value?.settings?.frontend_settings).toEqual({color_schema: 'dark', [THEME_SETTING]: {theme: defaultTheme, mode: 'dark'}})
		expect(useTheme().choice.value.mode).toBe('dark')
	})

	it('shows the account\'s theme on a device that had another, without saving anything', async () => {
		useTheme().choose({mode: 'light'})
		const {sent} = await open(home({frontend: {[THEME_SETTING]: {theme: 'heather', mode: 'dark'}}}))
		expect(useTheme().choice.value.theme).toBe('heather')
		expect(useTheme().choice.value.mode).toBe('dark')
		expect(sent).toEqual([])
	})

	it('keeps a second quick choice when the first one lands, and a choice that didn\'t save', async () => {
		const {wrapper, sent} = await open(home())
		const radio = (value: string) => wrapper.findAll('input[type="radio"]').find(input => input.attributes('value') === value)
		await radio('heather')?.setValue(true)
		await radio('dark')?.setValue(true)
		await flushPromises()
		expect(useTheme().choice.value).toEqual({theme: 'heather', mode: 'dark'})
		expect(saved(sent)?.frontend_settings).toEqual({[THEME_SETTING]: {theme: 'heather', mode: 'dark'}})
		// Another setting saved after doesn't bring an older theme back.
		await radio('light')?.setValue(true)
		await choose(wrapper, '[data-week-start]', '0')
		expect(useTheme().choice.value.mode).toBe('light')
	})

	it('saves a choice that is what this tab thinks the account has: it may be another by now', async () => {
		const {wrapper, sent} = await open(home({frontend: {[THEME_SETTING]: {theme: defaultTheme, mode: 'dark'}}}))
		expect(sent).toEqual([])
		await wrapper.findAll('input[type="radio"]').find(input => input.attributes('value') === 'light')?.setValue(true)
		await wrapper.findAll('input[type="radio"]').find(input => input.attributes('value') === 'dark')?.setValue(true)
		await flushPromises()
		expect(sent.map(each => (each.body as {frontend_settings: Record<string, {mode: string}>}).frontend_settings[THEME_SETTING]?.mode)).toEqual(['light', 'dark'])
	})

	it('says so when a chosen theme isn\'t kept with the account, and shows it all the same', async () => {
		const {wrapper} = await open(home({}, {refuses: () => true}))
		await wrapper.findAll('input[type="radio"]').find(input => input.attributes('value') === 'dark')?.setValue(true)
		await flushPromises()
		expect(wrapper.find('[data-theme-not-kept]').text()).toBe('Forbidden It shows on this device until then.')
		expect(useTheme().choice.value.mode).toBe('dark')
	})

	it('doesn\'t save a theme that another tab chose', async () => {
		const {sent} = await open(home())
		window.dispatchEvent(new StorageEvent('storage', {key: 'cria.theme', newValue: JSON.stringify({theme: 'heather', mode: 'dark'})}))
		await flushPromises()
		expect(sent).toEqual([])
	})

	it('leaves the device\'s theme when the account has none, and saves nothing by itself', async () => {
		useTheme().choose({mode: 'dark'})
		const {sent} = await open(home())
		expect(useTheme().choice.value.mode).toBe('dark')
		expect(sent).toEqual([])
	})
})

describe('the profile', () => {
	it('saves the name', async () => {
		const {wrapper, sent} = await open(home({name: 'Robin'}))
		const form = wrapper.find('[data-name-form]')
		expect(form.find('button').attributes('disabled')).toBeDefined()
		await fill(form, ['  Robin Example '])
		expect(saved(sent)?.name).toBe('Robin Example')
		expect(useSession().name.value).toBe('Robin Example')
		expect(section(wrapper, 'profile').find('[data-saved]').text()).toBe('The name is saved.')
	})

	it('shows the picture and changes where it comes from', async () => {
		const {wrapper, sent} = await open(home())
		expect(wrapper.find('[data-picture]').attributes('src')).toBe('blob:picture')
		await choose(wrapper, '[data-picture-from]', 'marble')
		expect(sent.at(-1)).toEqual({method: 'PUT', path: '/user/settings/avatar/provider', body: {avatar_provider: 'marble'}})
		expect((wrapper.find('[data-picture-from] select').element as HTMLSelectElement).value).toBe('marble')
		// Uploading one's own goes through the browser's form data, which the two test DOMs don't share: the e2e tests have it.
	})

	it('changes the email address, which waits to be confirmed, and gives that up again', async () => {
		const {wrapper, sent} = await open(home())
		expect(wrapper.find('[data-email]').text()).toBe('robin@example.com')
		await fill(wrapper.find('[data-email-form]'), ['new@example.com', 'wrong'])
		expect(section(wrapper, 'profile').find('[role="alert"]').text()).toBe('Wrong username or password.')
		await fill(wrapper.find('[data-email-form]'), ['new@example.com', 'secret12'])
		expect(sent.at(-1)).toEqual({method: 'PUT', path: '/user/settings/email', body: {new_email: 'new@example.com', password: 'secret12'}})
		expect(wrapper.find('[data-pending-email]').text()).toContain('new@example.com')
		await wrapper.find('[data-pending-email] button').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-pending-email]').exists()).toBe(false)
	})
})

describe('signing in', () => {
	it('refuses a password that is too short before asking the server', async () => {
		const {wrapper, sent} = await open(home())
		await fill(wrapper.find('[data-password-form]'), ['secret12', 'short'])
		expect(wrapper.find('[data-password-form]').text()).toContain('at least 8 characters')
		expect(sent).toEqual([])
	})

	it('says so when the current password is wrong, and stays signed in', async () => {
		const {wrapper} = await open(home())
		await fill(wrapper.find('[data-password-form]'), ['wrong', 'a-new-password'])
		expect(section(wrapper, 'security').find('[role="alert"]').text()).toBe('Wrong username or password.')
		expect(useSession().signedIn.value).toBe(true)
	})

	it('changes the password, after which the sign-in is over', async () => {
		const {wrapper, sent} = await open(home())
		await fill(wrapper.find('[data-password-form]'), ['secret12', 'a-new-password'])
		expect(sent.at(-1)).toEqual({method: 'POST', path: '/user/password', body: {old_password: 'secret12', new_password: 'a-new-password'}})
		expect(useSession().signedIn.value).toBe(false)
		// The sign-in page says why they are there.
		expect(useSession().ending.value).toBe('password-set')
	})

	it('sets two-factor codes up in two steps, after which the sign-in is over', async () => {
		const {wrapper, sent} = await open(home())
		expect(wrapper.find('[data-totp-not-on]').exists()).toBe(true)
		await fill(wrapper.find('[data-totp-begin-form]'), ['secret12'])
		expect(wrapper.find('[data-totp-secret]').text()).toBe('JBSWY3DPEHPK3PXP')
		expect(wrapper.find('[data-totp-picture]').attributes('src')).toBe('blob:picture')
		// The password given for the first step is still there.
		const form = wrapper.find('[data-totp-confirm-form]')
		await form.findAll('input')[1]?.setValue('000000')
		await form.trigger('submit')
		await flushPromises()
		expect(section(wrapper, 'security').find('[role="alert"]').text()).toBe('Invalid totp passcode.')
		await form.findAll('input')[1]?.setValue(TOTP_CODE)
		await form.trigger('submit')
		await flushPromises()
		expect(sent.at(-1)).toEqual({method: 'POST', path: '/user/settings/totp/enable', body: {passcode: TOTP_CODE, password: 'secret12'}})
		expect(useSession().signedIn.value).toBe(false)
	})

	it('turns two-factor codes off', async () => {
		const {wrapper, sent} = await open(home({totp: {enabled: true}}))
		expect(wrapper.find('[data-totp-on]').exists()).toBe(true)
		await fill(wrapper.find('[data-totp-off-form]'), ['secret12', TOTP_CODE])
		expect(sent.at(-1)).toEqual({method: 'POST', path: '/user/settings/totp/disable', body: {password: 'secret12', totp_passcode: TOTP_CODE}})
		expect(wrapper.find('[data-totp-not-on]').exists()).toBe(true)
		expect(useSession().signedIn.value).toBe(true)
	})

	it('leaves two-factor codes out where the server has none', async () => {
		const {wrapper, sent} = await open(home({server: {totp_enabled: false}}))
		expect(wrapper.find('[data-totp]').exists()).toBe(false)
		expect(sent.asked).not.toContain('/user/settings/totp')
	})

	it('says where the password is looked after for someone who signs in elsewhere', async () => {
		const {wrapper, sent} = await open(home({local: false, authProvider: 'Example ID'}))
		expect(wrapper.find('[data-not-local]').text()).toContain('Example ID')
		expect(wrapper.find('[data-password-form]').exists()).toBe(false)
		expect(wrapper.find('[data-email-form]').exists()).toBe(false)
		expect(sent.asked).not.toContain('/user/settings/totp')
	})

	it('lists the signed-in devices and signs another one out', async () => {
		const {wrapper, sent} = await open(home({sessions: [
			{id: 'here', device_info: 'Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0', last_active: '2026-12-23T11:30:00Z'},
			{id: 'phone', device_info: 'Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 Chrome/140.0 Mobile Safari/537.36', last_active: '2026-12-22T08:00:00Z'},
			{id: 'script', device_info: 'HomeAutomation/2026.12'},
		]}))
		const devices = wrapper.findAll('[data-device]')
		expect(devices.map(device => device.text().replace(/\s+/g, ' '))).toEqual([
			'Firefox on Linux (this one)Last used Today, 11:30 AM',
			'Chrome on AndroidLast used Yesterday, 8:00 AM Sign out there',
			'HomeAutomation/2026.12Last used Today, 9:00 AM Sign out there',
		])
		await wrapper.find('[data-device="phone"] [data-end]').trigger('click')
		await flushPromises()
		expect(sent).toEqual([{method: 'DELETE', path: '/user/sessions/phone', body: undefined}])
		expect(wrapper.findAll('[data-device]')).toHaveLength(2)
		expect(section(wrapper, 'security').find('[data-saved]').text()).toBe('Chrome on Android is signed out.')
	})
})

describe('other apps', () => {
	it('makes a calendar token, shown once, and deletes one', async () => {
		const {wrapper, sent} = await open(home({caldav: [{id: 4, created: '2026-12-22T08:00:00Z'}]}))
		expect(wrapper.find('[data-caldav]').text()).toContain('/dav/principals/robin/')
		expect(wrapper.find('[data-caldav-token="4"]').text()).toContain('Made Yesterday, 8:00 AM')
		await wrapper.find('[data-caldav-create]').trigger('click')
		await flushPromises()
		expect(wrapper.find('[data-caldav-made] code').text()).toBe('caldav-token-in-clear')
		expect(wrapper.findAll('[data-caldav-token]')).toHaveLength(2)
		await wrapper.find('[data-caldav-token="4"] [data-remove]').trigger('click')
		await flushPromises()
		expect(sent.at(-1)).toEqual({method: 'DELETE', path: '/user/settings/token/caldav/4', body: undefined})
		expect(wrapper.findAll('[data-caldav-token]')).toHaveLength(1)
	})

	it('starts the token form anew after Cancel', async () => {
		const {wrapper} = await open(home())
		await wrapper.find('[data-api-add]').trigger('click')
		await flushPromises()
		const form = wrapper.find('[data-api-form]')
		await form.find('input').setValue('A script')
		await form.trigger('submit')
		await flushPromises()
		expect(form.find('[role="alert"]').exists()).toBe(true)
		await form.findAll('button').find(button => button.text() === 'Cancel')?.trigger('click')
		await wrapper.find('[data-api-add]').trigger('click')
		await flushPromises()
		const again = wrapper.find('[data-api-form]')
		expect((again.find('input').element as HTMLInputElement).value).toBe('')
		expect(again.find('[role="alert"]').exists()).toBe(false)
	})

	it('allows a token everything in its areas when asked to', async () => {
		const {wrapper, sent} = await open(home())
		await wrapper.find('[data-api-add]').trigger('click')
		await flushPromises()
		const form = wrapper.find('[data-api-form]')
		await form.find('input').setValue('A script')
		await form.find('[data-may] select').setValue('all')
		await form.find('[data-area="tasks"] input').setValue(true)
		await form.trigger('submit')
		await flushPromises()
		expect((sent.at(-1)?.body as {permissions: unknown}).permissions).toEqual({tasks: ['read_all', 'create']})
	})

	it('says so when the calendar tokens can\'t be loaded', async () => {
		const {wrapper} = await open(home({caldavFails: true}))
		expect(wrapper.find('[data-caldav-failed]').text()).toContain('The server has a problem.')
	})

	it('leaves calendar tokens out where the server has no CalDAV', async () => {
		const {wrapper, sent} = await open(home({server: {caldav_enabled: false}}))
		expect(wrapper.find('[data-caldav]').exists()).toBe(false)
		expect(sent.asked).not.toContain('/user/settings/token/caldav?page=1')
	})

	it('makes an API token for the areas chosen, shown once, and deletes one', async () => {
		const {wrapper, sent} = await open(home({tokens: [{id: 7, title: 'Old script', expires_at: '2026-12-01T00:00:00Z', permissions: {labels: ['read_all']}}]}))
		expect(wrapper.find('[data-api-token="7"]').text().replace(/\s+/g, ' ')).toBe('Old scriptLabels · Expired Delete')
		await wrapper.find('[data-api-add]').trigger('click')
		await flushPromises()
		const form = wrapper.find('[data-api-form]')
		await form.find('input').setValue('Home automation')
		await form.trigger('submit')
		await flushPromises()
		expect(form.find('[role="alert"]').text()).toBe('Choose at least one thing the token may work with.')
		// Read only, unless more is asked for: an area with nothing to read is said.
		await form.find('[data-area="tasks"] input').setValue(true)
		await form.find('[data-area="migration"] input').setValue(true)
		await form.trigger('submit')
		await flushPromises()
		expect(form.find('[role="alert"]').text()).toContain('There is nothing to read in: Migration.')
		await form.find('[data-area="migration"] input').setValue(false)
		await form.trigger('submit')
		await flushPromises()
		expect(sent.at(-1)).toEqual({method: 'POST', path: '/tokens', body: {
			title: 'Home automation',
			// 90 days from the 23rd of December, to the end of that day.
			expires_at: '2027-03-24T00:00:00.000Z',
			permissions: {tasks: ['read_all']},
		}})
		expect(wrapper.find('[data-api-made] code').text()).toBe('tk_api-token-in-clear')
		expect(wrapper.find('[data-api-form]').exists()).toBe(false)
		expect(wrapper.findAll('[data-api-token]')).toHaveLength(2)

		await wrapper.find('[data-api-token="7"] [data-remove]').trigger('click')
		await flushPromises()
		expect(sent.at(-1)).toEqual({method: 'DELETE', path: '/tokens/7', body: undefined})
		expect(wrapper.findAll('[data-api-token]')).toHaveLength(1)
	})
})

describe('the settings page', () => {
	it('leads to the notification and Google Calendar settings', async () => {
		const {wrapper} = await open(home())
		const links = wrapper.find('nav[aria-label="More settings"]').findAll('a')
		expect(links.map(link => link.attributes('href'))).toEqual(['/settings/notifications', '/settings/calendar'])
	})
})
