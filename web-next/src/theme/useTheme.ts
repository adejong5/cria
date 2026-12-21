import {computed, readonly, ref, watch} from 'vue'
import {defaultTheme, isThemeId, type Mode, type Palette, themeOf, type ThemeId, variableOf} from '@/theme/themes'

/** Light, dark, or whichever the device is set to. */
export type ModeChoice = Mode | 'system'

export interface ThemeChoice {
	theme: ThemeId
	mode: ModeChoice
}

/**
 * Where the choice is kept on this device. index.html reads it too, for the
 * first paint: keep the key and the shape the same there.
 */
export const STORAGE_KEY = 'cria.theme'

export function isModeChoice(value: unknown): value is ModeChoice {
	return value === 'light' || value === 'dark' || value === 'system'
}

/** A stored choice as it should be read: anything unknown is the default. */
export function parseChoice(stored: string | null): ThemeChoice {
	const choice: ThemeChoice = {theme: defaultTheme, mode: 'system'}
	if (stored === null) {
		return choice
	}
	try {
		const value: unknown = JSON.parse(stored)
		if (typeof value === 'object' && value !== null) {
			const {theme, mode} = value as Record<string, unknown>
			if (isThemeId(theme)) {
				choice.theme = theme
			}
			if (isModeChoice(mode)) {
				choice.mode = mode
			}
		}
	} catch {
		// Not ours, or cut short: the default.
	}
	return choice
}

/** Puts a palette on the page, as CSS variables on the root element. */
export function applyPalette(palette: Palette, mode: Mode, root: HTMLElement = document.documentElement): void {
	for (const [token, colour] of Object.entries(palette)) {
		root.style.setProperty(variableOf(token as keyof Palette), colour)
	}
	// Form controls and scrollbars of the browser follow.
	root.style.colorScheme = mode
	// In place of the first paint's colour (index.html).
	root.style.background = palette.bg
	root.dataset.mode = mode
}

function read(): ThemeChoice {
	try {
		return parseChoice(localStorage.getItem(STORAGE_KEY))
	} catch {
		// Storage is off in this browser.
		return parseChoice(null)
	}
}

const choice = ref<ThemeChoice>(read())
const systemDark = ref(false)
let started = false

const mode = computed<Mode>(() => choice.value.mode === 'system' ? (systemDark.value ? 'dark' : 'light') : choice.value.mode)

function apply(): void {
	const palette = themeOf(choice.value.theme)[mode.value]
	applyPalette(palette, mode.value)
	// The browser's own bars, on a phone.
	document.querySelector('meta[name="theme-color"]')?.setAttribute('content', palette.bg)
}

/** Shows the chosen theme and follows the device's light or dark. Once, before the app is mounted. */
export function startTheme(): void {
	if (started) {
		return
	}
	started = true
	const query = window.matchMedia?.('(prefers-color-scheme: dark)')
	systemDark.value = query?.matches ?? false
	query?.addEventListener('change', event => {
		systemDark.value = event.matches
	})
	// The choice made in another tab.
	window.addEventListener('storage', event => {
		if (event.key === STORAGE_KEY) {
			choice.value = parseChoice(event.newValue)
		}
	})
	// The one place the page is painted: now, and whenever the theme or
	// the mode in use is another. At once, not a moment later.
	watch([() => choice.value.theme, mode], apply, {immediate: true, flush: 'sync'})
}

/** Counts the choices made in this tab: one that another tab made, and this one follows, isn't among them. */
const chosenHere = ref(0)

/** The theme in use, and a way to choose another. */
export function useTheme() {
	/** Shows a theme and keeps it on the device, without it being the person's choice here: the one their account has. */
	function show(next: Partial<ThemeChoice>): void {
		choice.value = {...choice.value, ...next}
		try {
			localStorage.setItem(STORAGE_KEY, JSON.stringify(choice.value))
		} catch {
			// Kept for this visit only.
		}
	}

	function choose(next: Partial<ThemeChoice>): void {
		show(next)
		chosenHere.value++
	}

	return {choice: readonly(choice), mode, choose, show, chosenHere: readonly(chosenHere)}
}
