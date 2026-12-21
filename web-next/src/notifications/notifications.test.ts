// @vitest-environment jsdom
import {afterEach, describe, expect, it, vi} from 'vitest'
import {browserLabel, endpointHere, keyBytes, permission, pushSupport, setWantedBy, subscribeHere, unsubscribeHere, wantedBy, workerAddress} from '@/notifications/device'
import {removeDevice, standInDevice} from '@/notifications/testDevice'
import {isUnread, kindsOf, sayNotification} from '@/notifications/text'
import {STAND_IN_VAPID_KEY} from '@/tasks/testServer'

afterEach(() => {
	vi.unstubAllGlobals()
	removeDevice()
	localStorage.clear()
})

const robin = {id: 1, username: 'robin', name: 'Robin'}
const kim = {id: 2, username: 'kim', name: ''}
const task = {id: 12, title: 'Water the plants'}
const at = {id: 5, created: '2026-12-23T09:00:00Z', read_at: '0001-01-01T00:00:00Z'}

describe('what a notification says', () => {
	it.each([
		['task.reminder', {task}, 'Reminder: Water the plants', 12],
		['task.undone.overdue', {task}, 'Overdue: Water the plants', 12],
		['task.undone.overdue', {}, 'You have overdue tasks', undefined],
		['task.comment', {doer: kim, task, comment: {comment: '<p>Done <strong>today</strong></p>'}}, 'kim commented on Water the plants', 12],
		['task.comment', {doer: kim, task, mentioned: true, comment: {comment: ''}}, 'kim mentioned you in a comment on Water the plants', 12],
		['task.mentioned', {doer: kim, task}, 'kim mentioned you in Water the plants', 12],
		['task.assigned', {doer: kim, task, assignee: robin}, 'kim assigned Water the plants to you', 12],
		['task.assigned', {doer: robin, task, assignee: kim}, 'Robin assigned Water the plants to kim', 12],
		['task.created', {doer: kim, task}, 'kim added Water the plants', 12],
		['task.deleted', {doer: kim, task}, 'kim deleted Water the plants', undefined],
		['team.member.added', {doer: kim, member: robin, team: {name: 'Garden'}}, 'kim added you to the team Garden', undefined],
		['api_token.expiring.day', {api_token: {title: 'Backup script'}}, 'Your API token “Backup script” stops working in a day', undefined],
		['api_token.expiring.week', {}, 'Your API token stops working in a week', undefined],
		['data.export.ready', {}, 'Your data export is ready to download in the classic app', undefined],
		['something.new', {}, 'something.new', undefined],
	] as const)('%s', (name, notification, text, opens) => {
		const said = sayNotification({...at, name, notification}, 1)
		expect(said.text).toBe(text)
		expect(said.task).toBe(opens)
		expect(said.unread).toBe(true)
		expect(said.at?.toISOString()).toBe('2026-12-23T09:00:00.000Z')
	})

	it('leads to the list a new list is', () => {
		expect(sayNotification({...at, name: 'project.created', notification: {doer: kim, project: {id: 4, title: 'Garden'}}}, 1)).toMatchObject({text: 'kim made the list Garden', list: 4})
	})

	it('has a comment\'s words, without its markup', () => {
		const said = sayNotification({...at, name: 'task.comment', notification: {doer: kim, task, comment: {comment: '<p>Done <strong>today</strong></p><img src=x onerror="alert(1)"><p>and &amp; tomorrow</p>'}}}, 1)
		expect(said.more).toBe('Done today and & tomorrow')
	})

	it('gets by with what is missing', () => {
		expect(sayNotification({name: 'task.assigned', notification: null}, 1)).toMatchObject({id: 0, text: 'Someone assigned a task to Someone', at: null, unread: true})
	})

	it('is read once it says when', () => {
		expect(isUnread({read_at: '2026-12-23T10:00:00Z'})).toBe(false)
		expect(isUnread({read_at: '0001-01-01T00:00:00Z'})).toBe(true)
		expect(isUnread({})).toBe(true)
	})

	it('names the kinds it knows, in its own order, and the others by the server\'s name', () => {
		expect(kindsOf({'zeta.new': true, 'task.comment': false, 'task.reminder': true, 'alpha.new': false}).map(kind => [kind.name, kind.on])).toEqual([
			['Reminders', true],
			['Comments', false],
			['alpha.new', false],
			['zeta.new', true],
		])
	})
})

describe('push in this browser', () => {
	it('is not there without https, or in a browser that has none', () => {
		expect(pushSupport()).toBe('insecure')
		vi.stubGlobal('isSecureContext', true)
		expect(pushSupport()).toBe('unsupported')
		expect(permission()).toBe('denied')
		standInDevice()
		expect(pushSupport()).toBe('ok')
		expect(permission()).toBe('default')
	})

	it('tells the worker where the API is only when it is somewhere else', () => {
		expect(workerAddress('', 'https://cria.example.com')).toBe('/sw.js')
		expect(workerAddress('https://cria.example.com/', 'https://cria.example.com')).toBe('/sw.js')
		expect(workerAddress('https://api.example.com/', 'https://cria.example.com')).toBe('/sw.js?api=https%3A%2F%2Fapi.example.com')
	})

	it('reads a key written as base64url', () => {
		expect([...keyBytes('-_8A')]).toEqual([251, 255, 0])
		expect([...keyBytes('AQI')]).toEqual([1, 2])
	})

	it('subscribes once with a key, and again with another', async () => {
		const device = standInDevice({permission: 'granted'})
		expect(await endpointHere()).toBeNull()
		const first = await subscribeHere(STAND_IN_VAPID_KEY)
		expect(first).toEqual({endpoint: 'https://push.example.com/send/1', keys: {p256dh: 'p256dh-of-the-browser', auth: 'auth-of-the-browser'}})
		expect(device.registered).toEqual(['/sw.js'])
		expect(await subscribeHere(STAND_IN_VAPID_KEY)).toEqual(first)
		expect(device.made).toBe(1)
		expect((await subscribeHere('BAnotherKeyOfTheServerAA')).endpoint).toBe('https://push.example.com/send/2')
		expect(await endpointHere()).toBe('https://push.example.com/send/2')
		await unsubscribeHere()
		expect(device.subscription).toBeNull()
		await unsubscribeHere()
	})

	it.each([
		['Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0', 'Firefox on Linux'],
		['Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0', 'Edge on Windows'],
		['Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36', 'Chrome on Android'],
		['Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1', 'Safari on iOS'],
		['Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15', 'Safari on macOS'],
		['something else', 'A browser'],
	])('names %s', (agent, label) => {
		expect(browserLabel(agent)).toBe(label)
	})

	it('remembers who turned notifications on here', () => {
		expect(wantedBy()).toBeNull()
		setWantedBy(4)
		expect(wantedBy()).toBe(4)
		setWantedBy(null)
		expect(wantedBy()).toBeNull()
	})
})
