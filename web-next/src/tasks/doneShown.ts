import {storedFlag} from '@/storedFlag'

// Whether lists show their finished tasks below the open ones. One choice
// for every list, kept in this browser.

export const DONE_SHOWN_KEY = 'cria.tasks.doneShown'

const doneShown = storedFlag(DONE_SHOWN_KEY)

export function useDoneShown() {
	return {shown: doneShown.value, set: doneShown.set}
}

// In a store what is checked off is in sight unless it is hidden: a slip
// is put right there. One choice for every store, kept in this browser.

export const CHECKED_OFF_HIDDEN_KEY = 'cria.tasks.checkedOffHidden'

const checkedOffHidden = storedFlag(CHECKED_OFF_HIDDEN_KEY)

export function useCheckedOffHidden() {
	return {hidden: checkedOffHidden.value, set: checkedOffHidden.set}
}

/** For tests: as they are read from storage now. */
export function resetStoredFlags(): void {
	doneShown.reset()
	checkedOffHidden.reset()
}
