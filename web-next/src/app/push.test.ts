import {describe, expect, it, vi} from 'vitest'
import {appPush, type Asked, CODE_WAIT, type NativePush, openedBy, type PushState} from '@/app/push'

const OFF: PushState = {available: true, project: 'cria-example', permission: 'prompt', on: false, endpoint: null}
const ON: PushState = {available: true, project: 'cria-example', permission: 'granted', on: true, endpoint: 'hash-of-the-token'}

/** A phone's native part: answers `pushOn` with what the test gives, and its state with `states` in turn (the last one stays). */
function phone(answer: Partial<PushState> & {asked?: Asked}, states: PushState[] = []) {
	let hear: ((news: unknown) => void) | undefined
	const remove = vi.fn(async () => undefined)
	const native = {
		pushState: vi.fn(async () => states.length > 1 ? states.shift() as PushState : states[0] ?? OFF),
		pushOn: vi.fn(async () => ({...OFF, permission: 'granted' as const, ...answer})),
		pushOff: vi.fn(async () => ({...OFF, permission: 'granted' as const})),
		pushClear: vi.fn(async () => undefined),
		pushTapped: vi.fn(async ({key}: {key: string}) => ({ours: key === 'the-apps-key'})),
		addListener: vi.fn(async (_: 'news', listener: (news: unknown) => void) => {
			hear = listener
			return {remove}
		}),
	} satisfies NativePush
	return {native, remove, say: (news: unknown) => hear?.(news)}
}

const noWait = async () => undefined

describe('turning notifications on in the app', () => {
	it('is on when the server has the app\'s token already', async () => {
		const {native} = phone({...ON, asked: 'on'})
		const push = appPush(native, OFF, noWait)
		await expect(push.turnOn('cria-example')).resolves.toBe('on')
		expect(push.state()).toEqual(ON)
	})

	it('waits for the native part to say that the server\'s code was sent back', async () => {
		const {native, say, remove} = phone({asked: 'code-sent'}, [{...OFF, permission: 'granted'}, ON])
		// Never over by itself: only the native part's word ends the wait.
		let stopped: AbortSignal | undefined
		const push = appPush(native, OFF, (_, signal) => {
			stopped = signal
			return new Promise(() => undefined)
		})
		const turned = push.turnOn('cria-example')
		await vi.waitFor(() => expect(native.pushState).toHaveBeenCalledTimes(1))
		// Other news is not it.
		say({type: 'cria.changed'})
		await Promise.resolve()
		expect(native.pushState).toHaveBeenCalledTimes(1)
		say({type: 'cria.subscribed'})
		await expect(turned).resolves.toBe('on')
		expect(push.state().endpoint).toBe('hash-of-the-token')
		await vi.waitFor(() => expect(remove).toHaveBeenCalledTimes(1))
		// The wait's timer is told that nobody waits for it any more.
		expect(stopped?.aborted).toBe(true)
	})

	it('is not left half on when the native part can\'t be listened to', async () => {
		const {native} = phone({asked: 'code-sent'})
		native.addListener.mockRejectedValueOnce(new Error('no bridge'))
		const push = appPush(native, OFF, noWait)
		await expect(push.turnOn('cria-example')).rejects.toThrow('didn\'t reach this phone')
		expect(native.pushOff).toHaveBeenCalledTimes(1)
		expect(push.state().on).toBe(false)
	})

	it('is on at once when the code was sent back before anyone listened', async () => {
		const {native} = phone({asked: 'code-sent'}, [ON])
		const push = appPush(native, OFF, () => new Promise(() => undefined))
		await expect(push.turnOn('cria-example')).resolves.toBe('on')
	})

	it('says so when the code never comes, and leaves nothing half on', async () => {
		const {native} = phone({asked: 'code-sent'}, [{...OFF, permission: 'granted'}])
		const waited: number[] = []
		const push = appPush(native, OFF, async ms => void waited.push(ms))
		await expect(push.turnOn('cria-example')).rejects.toThrow('didn\'t reach this phone')
		expect(waited).toEqual([CODE_WAIT])
		// A code that comes late finds a phone that doesn't want it.
		expect(native.pushOff).toHaveBeenCalledTimes(1)
		expect(push.state().on).toBe(false)
	})

	it('tells a no from a question that wasn\'t answered', async () => {
		await expect(appPush(phone({permission: 'denied'}).native, OFF, noWait).turnOn('cria-example')).resolves.toBe('denied')
		await expect(appPush(phone({permission: 'prompt'}).native, OFF, noWait).turnOn('cria-example')).resolves.toBe('unanswered')
	})

	it('asks nothing of a server that pushes through another project, or none', async () => {
		const {native} = phone({...ON, asked: 'on'})
		await expect(appPush(native, OFF, noWait).turnOn('another-project')).rejects.toThrow('isn\'t set up')
		await expect(appPush(native, OFF, noWait).turnOn('')).rejects.toThrow('isn\'t set up')
		await expect(appPush(native, {...OFF, available: false, project: null}, noWait).turnOn('')).rejects.toThrow('isn\'t set up')
		expect(native.pushOn).not.toHaveBeenCalled()
	})

	it.each<[Asked | undefined, string]>([
		['not-set-up', 'isn\'t set up'],
		['signed-out', 'signed out'],
		['failed', 'couldn\'t be turned on'],
		[undefined, 'couldn\'t be turned on'],
	])('says what went wrong when the server answered %s', async (asked, words) => {
		await expect(appPush(phone({asked}).native, OFF, noWait).turnOn('cria-example')).rejects.toThrow(words)
	})
})

describe('keeping notifications on', () => {
	it('tells the server the token again, and asks the person nothing', async () => {
		const {native} = phone({...ON, asked: 'on'})
		const push = appPush(native, {...OFF, permission: 'granted'}, noWait)
		await push.keepOn('cria-example')
		expect(native.pushOn).toHaveBeenCalledTimes(1)
		expect(push.state().on).toBe(true)
	})

	it('does nothing where the person would be asked, or the server is another project\'s', async () => {
		const {native} = phone({...ON, asked: 'on'})
		await appPush(native, OFF, noWait).keepOn('cria-example')
		await appPush(native, {...OFF, permission: 'denied'}, noWait).keepOn('cria-example')
		await appPush(native, {...OFF, permission: 'granted'}, noWait).keepOn('another-project')
		expect(native.pushOn).not.toHaveBeenCalled()
	})
})

describe('the rest of the app\'s pushes', () => {
	it('turns off and clears', async () => {
		const {native} = phone({})
		const push = appPush(native, ON, noWait)
		await push.turnOff()
		expect(push.state().on).toBe(false)
		await push.clear()
		expect(native.pushClear).toHaveBeenCalledTimes(1)
	})

	it('hears the native part until told to stop', async () => {
		const {native, remove, say} = phone({})
		const heard: unknown[] = []
		const stop = appPush(native, OFF, noWait).listen(news => heard.push(news))
		await Promise.resolve()
		say({type: 'cria.changed', task: 7})
		expect(heard).toEqual([{type: 'cria.changed', task: 7}])
		stop()
		await vi.waitFor(() => expect(remove).toHaveBeenCalledTimes(1))
	})
})

describe('the link of a tapped notification', () => {
	it('gives the path and the notification', () => {
		expect(openedBy('vikunja-cria://open?path=%2Ftasks%2F7&notification=31&at=1700000000000')).toEqual({path: '/tasks/7', notification: 31})
		expect(openedBy('vikunja-cria://open?path=%2Fnotifications&at=1')).toEqual({path: '/notifications'})
		expect(openedBy('vikunja-cria://open?path=%2Fsettings%2Fnotifications')).toEqual({path: '/settings/notifications'})
		expect(openedBy('vikunja-cria://open?path=%2Ftasks%2F7&notification=abc')).toEqual({path: '/tasks/7'})
		expect(openedBy('vikunja-cria://open?path=%2Ftasks%2F7&key=k3y&notification=31&at=1')).toEqual({path: '/tasks/7', notification: 31, key: 'k3y'})
	})

	it('is the app\'s own only with the key the native part made', async () => {
		const {native} = phone({})
		const push = appPush(native, OFF, noWait)
		expect(await push.own({path: '/tasks/7', notification: 31, key: 'the-apps-key'})).toBe(true)
		expect(await push.own({path: '/tasks/7', notification: 31, key: 'a-guess'})).toBe(false)
		// Without a key the native part is not asked at all.
		expect(await push.own({path: '/tasks/7', notification: 31})).toBe(false)
		expect(native.pushTapped).toHaveBeenCalledTimes(2)
		native.pushTapped.mockRejectedValueOnce(new Error('no'))
		expect(await push.own({path: '/tasks/7', key: 'the-apps-key'})).toBe(false)
	})

	it('reads no other link, and none that leads out of the app', () => {
		for (const link of [
			'',
			'vikunja-cria://signed-in?code=c0de',
			'vikunja-cria://open',
			'vikunja-cria://open?notification=31',
			'vikunja-cria://open?path=https%3A%2F%2Fexample.com',
			// Pages of the app a notification never leads to, and anything after the path.
			'vikunja-cria://open?path=%2F',
			'vikunja-cria://open?path=%2Foauth%2Fauthorize%3Fclient_id%3Dx%26redirect_uri%3Dvikunja-evil%3A%2F%2Fcb',
			'vikunja-cria://open?path=%2Fconfirm-email%3Ftoken%3Dt',
			'vikunja-cria://open?path=%2Ftasks%2F7%3Fx%3D1',
			'vikunja-cria://open?path=%2Ftasks%2F7%23x',
			'vikunja-cria://open?path=%2Ftasks%2F7%2F..%2F..%2Foauth%2Fauthorize',
			'vikunja-cria://open?path=%2Ftasks%2F0',
			'vikunja-cria://open?path=%2Fsettings',
			'vikunja-cria://open?path=%2F%2Fexample.com',
			'vikunja-cria://open?path=%2F%5Cexample.com',
			'vikunja-cria://open?path=tasks%2F7',
			'vikunja-cria://opener?path=%2Ftasks%2F7',
			'https://example.com/open?path=%2Ftasks%2F7',
		]) {
			expect(openedBy(link), link).toBeNull()
		}
	})
})
