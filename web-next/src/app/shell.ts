import {App} from '@capacitor/app'
import {Browser} from '@capacitor/browser'
import {Capacitor} from '@capacitor/core'
import type {Router} from 'vue-router'
import {LINKED_LINK} from '@/app/linking'
import {openOutsideWith} from '@/app/outside'
import {type Opened, openedBy} from '@/app/push'
import {APP_LINK} from '@/app/signIn'
import {keep, kept} from '@/app/storage'

/**
 * What the Android app does that a page in a browser can't: open the
 * server's site in a browser on top of the app, be opened by the link that
 * a sign-in comes back with, that leads back from linking a Google account
 * or that a tapped notification carries, and answer the device's back
 * button. Loaded
 * by the app build alone, and at work only inside the app: the same build
 * run in a browser (development, the end-to-end tests) has none of it.
 */

/**
 * The app's own links: each leads to the page of its name. The app's
 * manifest names them too. Each kind remembers the last one followed under
 * a key of its own (see `follow`).
 */
const OWN_LINKS = [
	{link: APP_LINK, followed: 'cria.followed'},
	{link: LINKED_LINK, followed: 'cria.came-back'},
]

/** Which of the app's own links an address begins as. */
const ownOf = (link: string) => OWN_LINKS.find(each => link.startsWith(each.link))

/**
 * The page of the app that a link into the app leads to, with what the
 * link carries. Null for a link that is not the app's own.
 */
export function pageOf(link: string): string | null {
	// Read as text, not as a URL: a browser older than the app's newest
	// finds no host in an address with a scheme of the app's own, and the
	// app runs in whatever browser the phone has.
	const own = ownOf(link)?.link
	if (own === undefined) {
		return null
	}
	const page = own.slice(own.indexOf('://') + 3)
	// What follows the page: nothing, or what the link carries. Anything
	// else is another address that only begins the same way.
	let rest = link.slice(own.length)
	if (rest.startsWith('/')) {
		rest = rest.slice(1)
	}
	const fragment = rest.indexOf('#')
	if (fragment !== -1) {
		rest = rest.slice(0, fragment)
	}
	return rest === '' || rest.startsWith('?') ? `/${page}${rest === '?' ? '' : rest}` : null
}

/**
 * What the device's back button does: back a page, and from the first page
 * out of the app, which stays as it is. Capacitor leaves the button to
 * whoever listens for it.
 */
export function goBack(canGoBack: boolean, history: Pick<History, 'back'>, minimize: () => unknown): void {
	if (canGoBack) {
		history.back()
	} else {
		minimize()
	}
}

/** The link of the last notification that was tapped: as each of the app's own links, followed once. */
const OPENED_KEY = 'cria.opened'

/** Sets the app's shell up. Once, when the app starts. */
export async function setupShell(
	router: Pick<Router, 'replace' | 'push'>,
	leave: (address: string) => void = address => window.location.assign(address),
	notes: {
		/** Whether what opened the app is a notification of its own (AppPush.own). */
		own: (opened: Opened) => Promise<boolean>,
		/** A notification of the app's own was followed. */
		followed: (opened: Opened) => void,
	} = {own: () => Promise.resolve(false), followed: () => undefined},
): Promise<void> {
	if (!Capacitor.isNativePlatform()) {
		return
	}

	// The server's site opens in a browser tab on top of the app, with the
	// person's own browser behind it: its sign-ins and its password manager.
	openOutsideWith(address => {
		Browser.open({url: address}).catch((error: unknown) => {
			// No browser tab to be had. Android then opens an address that is
			// not the app's own in the person's browser, which does as well.
			console.error('The browser tab could not be opened', error)
			leave(address)
		})
	})

	// One link is followed once. Android hands over the link the app was
	// started with again: a second time while it runs, and each time it
	// rebuilds the app from the list of recent apps after closing it. So
	// the last one followed is kept on the device. Its code was spent when
	// it was followed, and is of no use to anyone.
	const follow = (link: string) => {
		// A notification was tapped, a sign-in comes back, or the person
		// does from linking a Google account. Each kind remembers its own
		// last link: another kind in between doesn't make the link of a
		// sign-in look new.
		const opened = openedBy(link)
		if (opened !== null) {
			if (link === kept(OPENED_KEY)) {
				return
			}
			keep(OPENED_KEY, link)
			// Followed only when it is a notification of the app's own:
			// any app on the phone can open this one with such a link.
			void notes.own(opened).then(own => {
				if (!own) {
					return
				}
				// On top of where the person was: back leads there again.
				void router.push(opened.path)
				notes.followed(opened)
			}).catch(() => undefined)
			return
		}
		const own = ownOf(link)
		const page = pageOf(link)
		if (own === undefined || page === null || link === kept(own.followed)) {
			return
		}
		keep(own.followed, link)
		// The browser it happened in has done its part.
		void Browser.close().catch(() => undefined)
		void router.replace(page)
	}

	await App.addListener('appUrlOpen', ({url}) => follow(url))
	await App.addListener('backButton', ({canGoBack}) => goBack(canGoBack, window.history, () => void App.minimizeApp()))
	// Closed while the browser was open, the app is started by the link.
	follow((await App.getLaunchUrl())?.url ?? '')
}
