import {beforeEach, describe, expect, it, vi} from 'vitest'

const native = vi.hoisted(() => ({
	inApp: true,
	listeners: {} as Record<string, (event: never) => void>,
	launchUrl: undefined as string | undefined,
	opened: [] as string[],
	closed: 0,
	minimized: 0,
	noBrowser: false,
}))

vi.mock('@capacitor/core', () => ({Capacitor: {isNativePlatform: () => native.inApp}}))
vi.mock('@capacitor/app', () => ({App: {
	addListener: (name: string, listener: (event: never) => void) => {
		native.listeners[name] = listener
		return Promise.resolve({remove: () => Promise.resolve()})
	},
	getLaunchUrl: () => Promise.resolve(native.launchUrl === undefined ? undefined : {url: native.launchUrl}),
	minimizeApp: () => {
		native.minimized++
		return Promise.resolve()
	},
}}))
vi.mock('@capacitor/browser', () => ({Browser: {
	open: ({url}: {url: string}) => {
		native.opened.push(url)
		return native.noBrowser ? Promise.reject(new Error('no browser')) : Promise.resolve()
	},
	close: () => {
		native.closed++
		return Promise.resolve()
	},
}}))

import {openOutside, openOutsideWith} from '@/app/outside'
import {goBack, pageOf, setupShell} from '@/app/shell'

function aRouter() {
	const went: string[] = []
	const pushed: string[] = []
	return {
		went,
		pushed,
		replace: (to: unknown) => {
			went.push(String(to))
			return Promise.resolve(undefined)
		},
		push: (to: unknown) => {
			pushed.push(String(to))
			return Promise.resolve(undefined)
		},
	}
}

const opens = (link: string) => (native.listeners.appUrlOpen as (event: {url: string}) => void)({url: link})

beforeEach(() => {
	localStorage.clear()
	native.inApp = true
	native.listeners = {}
	native.launchUrl = undefined
	native.opened = []
	native.closed = 0
	native.minimized = 0
	native.noBrowser = false
	openOutsideWith(() => undefined)
})

describe('a link into the app', () => {
	it('leads to the page that finishes a sign-in, with what it carries', () => {
		expect(pageOf('vikunja-cria://signed-in?code=c0de&state=s')).toBe('/signed-in?code=c0de&state=s')
		expect(pageOf('vikunja-cria://signed-in?error=access_denied&state=s')).toBe('/signed-in?error=access_denied&state=s')
		expect(pageOf('vikunja-cria://signed-in')).toBe('/signed-in')
		expect(pageOf('vikunja-cria://signed-in/?code=c0de')).toBe('/signed-in?code=c0de')
		expect(pageOf('vikunja-cria://signed-in?')).toBe('/signed-in')
		expect(pageOf('vikunja-cria://signed-in?code=c0de#part')).toBe('/signed-in?code=c0de')
	})

	it('leads back from linking a Google account on the server\'s site', () => {
		expect(pageOf('vikunja-cria://google-linked?at=k2j4')).toBe('/google-linked?at=k2j4')
	})

	it('leads nowhere when it is not the app\'s own', () => {
		for (const link of [
			'vikunja-cria://google-linked/today?code=c0de',
			'vikunja-cria://google-linked-elsewhere?code=c0de',
			'vikunja-cria://elsewhere?code=c0de',
			'vikunja-cria://signed-in/today?code=c0de',
			'vikunja-cria://signed-in-elsewhere?code=c0de',
			'vikunja-cria://signed-in.example.com?code=c0de',
			'vikunja-cria://signed-in:8080?code=c0de',
			'vikunja-other://signed-in?code=c0de',
			'https://signed-in/?code=c0de',
			'https://example.com/signed-in?code=c0de',
			'vikunja-cria:signed-in',
			'not a link',
			'',
		]) {
			expect(pageOf(link), link).toBeNull()
		}
	})
})

describe('the back button', () => {
	it('goes back a page, and from the first page out of the app', () => {
		const history = {back: vi.fn()}
		const minimize = vi.fn()
		goBack(true, history, minimize)
		expect(history.back).toHaveBeenCalledTimes(1)
		expect(minimize).not.toHaveBeenCalled()
		goBack(false, history, minimize)
		expect(history.back).toHaveBeenCalledTimes(1)
		expect(minimize).toHaveBeenCalledTimes(1)
	})
})

describe('the app\'s shell', () => {
	it('does nothing where the build runs in a browser', async () => {
		native.inApp = false
		const router = aRouter()
		const kept = vi.fn()
		openOutsideWith(kept)
		await setupShell(router)
		expect(native.listeners).toEqual({})
		openOutside('https://cria.example.com/login')
		expect(kept).toHaveBeenCalledWith('https://cria.example.com/login')
		expect(native.opened).toEqual([])
	})

	it('opens the server\'s site in a browser on top of the app', async () => {
		await setupShell(aRouter())
		openOutside('https://cria.example.com/oauth/authorize?state=s')
		expect(native.opened).toEqual(['https://cria.example.com/oauth/authorize?state=s'])
	})

	it('does not follow the link it was started with again, after Android closed the app and rebuilt it', async () => {
		native.launchUrl = 'vikunja-cria://signed-in?code=c&state=s'
		const first = aRouter()
		await setupShell(first)
		expect(first.went).toEqual(['/signed-in?code=c&state=s'])

		// A new start: nothing in memory, the same link handed over.
		const rebuilt = aRouter()
		await setupShell(rebuilt)
		expect(rebuilt.went).toEqual([])

		// The next sign-in comes back with another link.
		native.launchUrl = 'vikunja-cria://signed-in?code=d&state=t'
		const next = aRouter()
		await setupShell(next)
		expect(next.went).toEqual(['/signed-in?code=d&state=t'])
	})

	it('leaves for the address when no browser tab can be opened', async () => {
		native.noBrowser = true
		const left: string[] = []
		const logged = vi.spyOn(console, 'error').mockImplementation(() => undefined)
		await setupShell(aRouter(), address => left.push(address))
		openOutside('https://cria.example.com/oauth/authorize?state=s')
		await vi.waitFor(() => expect(left).toEqual(['https://cria.example.com/oauth/authorize?state=s']))
		expect(logged).toHaveBeenCalled()
		logged.mockRestore()
	})

	it('follows the link a sign-in comes back with, once, and closes the browser', async () => {
		const router = aRouter()
		await setupShell(router)
		opens('vikunja-cria://signed-in?code=c0de&state=s')
		expect(router.went).toEqual(['/signed-in?code=c0de&state=s'])
		expect(native.closed).toBe(1)
		// The same link handed over again is the same answer: not taken twice.
		opens('vikunja-cria://signed-in?code=c0de&state=s')
		expect(router.went).toHaveLength(1)
		// The next sign-in comes back with another.
		opens('vikunja-cria://signed-in?code=next&state=t')
		expect(router.went).toEqual(['/signed-in?code=c0de&state=s', '/signed-in?code=next&state=t'])
	})

	it('follows no link that is not the app\'s own', async () => {
		const router = aRouter()
		await setupShell(router)
		opens('vikunja-cria://elsewhere?code=c0de')
		opens('https://example.com/signed-in?code=c0de')
		expect(router.went).toEqual([])
		expect(native.closed).toBe(0)
	})

	it('follows the link the app was started with', async () => {
		native.launchUrl = 'vikunja-cria://signed-in?code=c0de&state=s'
		const router = aRouter()
		await setupShell(router)
		expect(router.went).toEqual(['/signed-in?code=c0de&state=s'])
		// Android hands the same link over as an event too.
		opens('vikunja-cria://signed-in?code=c0de&state=s')
		expect(router.went).toHaveLength(1)
	})

	it('answers the back button', async () => {
		await setupShell(aRouter())
		const back = vi.spyOn(window.history, 'back').mockImplementation(() => undefined)
		const pressed = native.listeners.backButton as (event: {canGoBack: boolean}) => void
		pressed({canGoBack: true})
		expect(back).toHaveBeenCalledTimes(1)
		expect(native.minimized).toBe(0)
		pressed({canGoBack: false})
		expect(native.minimized).toBe(1)
		back.mockRestore()
	})

	/** A phone whose notifications' links carry the key `ours`. */
	const notes = (followed: (opened: unknown) => void = () => undefined) => ({
		own: (opened: {key?: string}) => Promise.resolve(opened.key === 'ours'),
		followed,
	})
	/** Lets what was asked of the native part come back. */
	const settled = () => new Promise(resolve => setTimeout(resolve))

	it('shows what a tapped notification is about, on top of the page that was open', async () => {
		const router = aRouter()
		const opened: unknown[] = []
		await setupShell(router, undefined, notes(each => opened.push(each)))

		opens('vikunja-cria://open?path=%2Ftasks%2F7&key=ours&notification=31&at=1')
		await settled()
		expect(router.pushed).toEqual(['/tasks/7'])
		expect(router.went).toEqual([])
		expect(opened).toEqual([{path: '/tasks/7', notification: 31, key: 'ours'}])
		// The browser tab of a sign-in is not what it came from.
		expect(native.closed).toBe(0)

		// Handed over again, it is not followed twice; another tap is another link.
		opens('vikunja-cria://open?path=%2Ftasks%2F7&key=ours&notification=31&at=1')
		await settled()
		expect(router.pushed).toHaveLength(1)
		opens('vikunja-cria://open?path=%2Ftasks%2F7&key=ours&notification=31&at=2')
		await settled()
		expect(router.pushed).toHaveLength(2)
	})

	it('follows no such link that is not a notification\'s of the app: any app can send one', async () => {
		const router = aRouter()
		const opened: unknown[] = []
		await setupShell(router, undefined, notes(each => opened.push(each)))
		opens('vikunja-cria://open?path=%2Ftasks%2F7&notification=31&at=1')
		opens('vikunja-cria://open?path=%2Ftasks%2F7&key=a-guess&notification=31&at=2')
		await settled()
		expect(router.pushed).toEqual([])
		expect(opened).toEqual([])

		// Nor without anyone to ask whose it is.
		const alone = aRouter()
		await setupShell(alone)
		opens('vikunja-cria://open?path=%2Ftasks%2F7&key=ours&at=3')
		await settled()
		expect(alone.pushed).toEqual([])
	})

	it('does not take a sign-in\'s link for a new one after a notification was tapped', async () => {
		const router = aRouter()
		await setupShell(router, undefined, notes())
		const signedIn = 'vikunja-cria://signed-in?code=c0de&state=s'
		opens(signedIn)
		const went = router.went.length
		opens('vikunja-cria://open?path=%2Ftasks%2F7&key=ours&at=1')
		// Android hands the link the app was started with over again.
		opens(signedIn)
		await settled()
		expect(router.went).toHaveLength(went)
		expect(router.pushed).toEqual(['/tasks/7'])
	})

	it('does not take a sign-in\'s link for a new one after coming back from linking a Google account', async () => {
		const router = aRouter()
		native.launchUrl = 'vikunja-cria://signed-in?code=c0de&state=s'
		await setupShell(router)
		opens('vikunja-cria://google-linked?at=1')
		expect(router.went).toEqual(['/signed-in?code=c0de&state=s', '/google-linked?at=1'])

		// Rebuilt from the list of recent apps: Android hands the first link over again.
		const rebuilt = aRouter()
		await setupShell(rebuilt)
		expect(rebuilt.went).toEqual([])
		// Each way back is followed once, and the next one again.
		opens('vikunja-cria://google-linked?at=1')
		opens('vikunja-cria://google-linked?at=2')
		expect(rebuilt.went).toEqual(['/google-linked?at=2'])
	})

	it('follows no link of a notification that leads anywhere but where a notification can', async () => {
		const router = aRouter()
		await setupShell(router, undefined, notes())
		opens('vikunja-cria://open?path=%2F%2Fexample.com&key=ours&at=1')
		// A page that acts on what its address carries: signing an app in.
		opens('vikunja-cria://open?path=%2Foauth%2Fauthorize%3Fclient_id%3Dx%26redirect_uri%3Dvikunja-evil%3A%2F%2Fcb&key=ours&at=2')
		opens('vikunja-cria://open?path=%2Fconfirm-email%3Ftoken%3Dt&key=ours&at=3')
		await settled()
		expect(router.pushed).toEqual([])
		expect(router.went).toEqual([])
	})

	it('is started by a tapped notification', async () => {
		native.launchUrl = 'vikunja-cria://open?path=%2Fnotifications&key=ours&at=3'
		const router = aRouter()
		await setupShell(router, undefined, notes())
		await settled()
		expect(router.pushed).toEqual(['/notifications'])
	})


})
