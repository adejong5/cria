import {computed, ref} from 'vue'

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

/** The widest the sidebar gets in a window that wide: never more than half of it, and never under its least. */
export function widestSidebar(windowWidth: number): number {
	return windowWidth > 0 ? Math.max(SIDEBAR_MIN, Math.min(SIDEBAR_MAX, Math.floor(windowWidth / 2))) : SIDEBAR_MAX
}

/** A width the sidebar can have: a whole number within its limits, with `most` as the upper one. */
export function fitSidebar(width: number, most = SIDEBAR_MAX): number {
	if (!Number.isFinite(width)) {
		return SIDEBAR_DEFAULT
	}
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

// The width that was asked for stays as it is, whatever the window: a
// small window shows less of it, and a window made wide again shows it all.
const wanted = ref(read())
const windowWidth = ref(window.innerWidth)
const most = computed(() => widestSidebar(windowWidth.value))
const width = computed(() => fitSidebar(wanted.value, most.value))
let listening = false

/**
 * The sidebar's width with the widest it can be in this window, and ways
 * to change it. `show` is for while it is dragged: nothing is stored until
 * `keep`. Other tabs follow what is kept.
 */
export function useSidebarWidth() {
	if (!listening) {
		listening = true
		window.addEventListener('storage', event => {
			if (event.key === SIDEBAR_KEY) {
				wanted.value = parse(event.newValue)
			}
		})
		window.addEventListener('resize', () => {
			windowWidth.value = window.innerWidth
		})
	}

	function show(to: number): void {
		// What is asked for by hand is what the window has room for.
		wanted.value = fitSidebar(to, most.value)
	}

	function keep(to: number = width.value): void {
		show(to)
		try {
			if (wanted.value === SIDEBAR_DEFAULT) {
				localStorage.removeItem(SIDEBAR_KEY)
			} else {
				localStorage.setItem(SIDEBAR_KEY, String(wanted.value))
			}
		} catch {
			// Kept for this visit only.
		}
	}

	return {width, most, show, keep, reset: () => keep(SIDEBAR_DEFAULT)}
}

/** For tests: what is stored and how wide the window is, read again. */
export function rereadSidebarWidth(): void {
	wanted.value = read()
	windowWidth.value = window.innerWidth
}
