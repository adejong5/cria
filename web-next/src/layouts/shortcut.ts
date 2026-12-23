import {onBeforeUnmount, onMounted} from 'vue'

/**
 * A key that does something from anywhere in the app, but not from a
 * place that is typed in, nor from under a dialog. `can` says whether it
 * does anything right now.
 */
export function useShortcut(key: string, run: () => void, can: () => boolean = () => true): void {
	function onKey(event: KeyboardEvent): void {
		// A browser that fills a field in sends a key press without a key.
		if (event.key?.toLowerCase() !== key || event.ctrlKey || event.metaKey || event.altKey || event.defaultPrevented || !can()) {
			return
		}
		const at = event.target instanceof Element ? event.target : null
		if (at?.closest('input, textarea, select, [contenteditable=""], [contenteditable="true"], dialog[open]')) {
			return
		}
		event.preventDefault()
		run()
	}

	onMounted(() => document.addEventListener('keydown', onKey))
	onBeforeUnmount(() => document.removeEventListener('keydown', onKey))
}
