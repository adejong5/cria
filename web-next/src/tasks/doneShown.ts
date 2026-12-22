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

// In a store what is checked off is in sight unless it is hidden: a slip
// is put right there. One choice for every store, kept in this browser.

export const CHECKED_OFF_HIDDEN_KEY = 'cria.tasks.checkedOffHidden'

function readHidden(): boolean {
	try {
		return localStorage.getItem(CHECKED_OFF_HIDDEN_KEY) === 'yes'
	} catch {
		return false
	}
}

const hidden = ref(readHidden())

export function useCheckedOffHidden() {
	function set(to: boolean): void {
		hidden.value = to
		try {
			if (to) {
				localStorage.setItem(CHECKED_OFF_HIDDEN_KEY, 'yes')
			} else {
				localStorage.removeItem(CHECKED_OFF_HIDDEN_KEY)
			}
		} catch {
			// Kept for this visit only.
		}
	}
	return {hidden, set}
}

/** For tests: as it is read from storage now. */
export function resetDoneShown(): void {
	shown.value = read()
	hidden.value = readHidden()
}
