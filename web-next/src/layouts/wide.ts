import {onScopeDispose, readonly, ref} from 'vue'

/** From this width on, the app has its sidebar; below it, the bar at the bottom (Tailwind's `md`). */
export const WIDE = '(min-width: 48rem)'

/**
 * Whether the window is wide enough for the sidebar. What is only in the
 * sidebar is made only then: hidden by its style alone, it would still
 * load its data and run on a phone. With a `width` of its own: whether
 * the window is as wide as that says.
 */
export function useWide(width = WIDE) {
	const query = window.matchMedia?.(width)
	// Where the browser can't say, the style of what is shown decides.
	const wide = ref(query?.matches ?? true)
	const follow = (event: MediaQueryListEvent): void => {
		wide.value = event.matches
	}
	query?.addEventListener('change', follow)
	onScopeDispose(() => query?.removeEventListener('change', follow))
	return readonly(wide)
}
