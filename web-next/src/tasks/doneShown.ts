import {ref} from 'vue'

// Whether lists show their finished tasks below the open ones. One choice
// for every list, kept in this browser.

export const DONE_SHOWN_KEY = 'cria.tasks.doneShown'

function read(): boolean {
	try {
		return localStorage.getItem(DONE_SHOWN_KEY) === 'yes'
	} catch {
		return false
	}
}

const shown = ref(read())

export function useDoneShown() {
	function set(to: boolean): void {
		shown.value = to
		try {
			if (to) {
				localStorage.setItem(DONE_SHOWN_KEY, 'yes')
			} else {
				localStorage.removeItem(DONE_SHOWN_KEY)
			}
		} catch {
			// Kept for this visit only.
		}
	}
	return {shown, set}
}

/** For tests: as it is read from storage now. */
export function resetDoneShown(): void {
	shown.value = read()
}
