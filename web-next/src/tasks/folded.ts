import {ref} from 'vue'

// The tasks whose subtasks are folded away in lists. Kept in this
// browser, for every list alike: a task is folded wherever it shows.

export const FOLDED_KEY = 'cria.tasks.folded'
// More than anyone folds: the oldest are let go.
const MOST = 500

function read(): Set<number> {
	try {
		const kept: unknown = JSON.parse(localStorage.getItem(FOLDED_KEY) ?? '[]')
		return new Set(Array.isArray(kept) ? kept.filter((each): each is number => Number.isInteger(each)) : [])
	} catch {
		return new Set()
	}
}

const folded = ref(read())

export function useFolded() {
	function set(task: number, to: boolean): void {
		// As it is already: nothing is nested again, and nothing written.
		if (folded.value.has(task) === to) {
			return
		}
		const now = new Set(folded.value)
		now.delete(task)
		if (to) {
			now.add(task)
		}
		folded.value = new Set([...now].slice(-MOST))
		try {
			if (folded.value.size) {
				localStorage.setItem(FOLDED_KEY, JSON.stringify([...folded.value]))
			} else {
				localStorage.removeItem(FOLDED_KEY)
			}
		} catch {
			// Kept for this visit only.
		}
	}
	return {folded, set}
}

/** For tests: as it is read from storage now. */
export function resetFolded(): void {
	folded.value = read()
}
