import {readonly, ref} from 'vue'

/** How wide the sidebar is, in pixels: kept on this device. */
export const SIDEBAR_KEY = 'cria.sidebar.width'
/** The width it has until someone drags it. */
export const SIDEBAR_DEFAULT = 240
/** Its buttons need this much. */
export const SIDEBAR_MIN = 200
/** Past this, a list's name gains nothing. */
export const SIDEBAR_MAX = 480
/** One press of an arrow key. */
export const SIDEBAR_STEP = 16

/** A width the sidebar can have: a whole number within its limits, and never more than half the window. */
export function fitSidebar(width: number, windowWidth = window.innerWidth): number {
	if (!Number.isFinite(width)) {
		return SIDEBAR_DEFAULT
	}
	const most = windowWidth > 0 ? Math.max(SIDEBAR_MIN, Math.min(SIDEBAR_MAX, Math.floor(windowWidth / 2))) : SIDEBAR_MAX
	return Math.round(Math.min(most, Math.max(SIDEBAR_MIN, width)))
}

function parse(stored: string | null): number {
	// Not ours, or nothing: the width it starts with.
	return stored === null || stored.trim() === '' ? SIDEBAR_DEFAULT : fitSidebar(Number(stored))
}

function read(): number {
	try {
		return parse(localStorage.getItem(SIDEBAR_KEY))
	} catch {
		// Storage is off in this browser.
		return SIDEBAR_DEFAULT
	}
}

const width = ref(read())
let listening = false

/**
 * The sidebar's width, and ways to change it. `show` is for while it is
 * dragged: nothing is stored until `keep`. Other tabs follow what is kept.
 */
export function useSidebarWidth() {
	if (!listening) {
		listening = true
		window.addEventListener('storage', event => {
			if (event.key === SIDEBAR_KEY) {
				width.value = parse(event.newValue)
			}
		})
	}

	function show(to: number): void {
		width.value = fitSidebar(to)
	}

	function keep(to: number = width.value): void {
		show(to)
		try {
			if (width.value === SIDEBAR_DEFAULT) {
				localStorage.removeItem(SIDEBAR_KEY)
			} else {
				localStorage.setItem(SIDEBAR_KEY, String(width.value))
			}
		} catch {
			// Kept for this visit only.
		}
	}

	return {width: readonly(width), show, keep, reset: () => keep(SIDEBAR_DEFAULT)}
}

/** For tests: what is stored, read again. */
export function rereadSidebarWidth(): void {
	width.value = read()
}
