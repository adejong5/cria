import {readonly, ref} from 'vue'

/** Which groups are folded shut in the sidebar: kept on this device. */
export const FOLDED_KEY = 'cria.lists.folded'

function parse(stored: string | null): Set<number> {
	try {
		const value: unknown = JSON.parse(stored ?? '[]')
		return new Set(Array.isArray(value) ? value.filter((id): id is number => typeof id === 'number') : [])
	} catch {
		// Not ours, or cut short: nothing is folded.
		return new Set()
	}
}

function read(): Set<number> {
	try {
		return parse(localStorage.getItem(FOLDED_KEY))
	} catch {
		// Storage is off in this browser.
		return new Set()
	}
}

const folded = ref<ReadonlySet<number>>(read())
let listening = false

/** The folded groups, and a way to fold one or open it. Other tabs follow. */
export function useFolded() {
	if (!listening) {
		listening = true
		window.addEventListener('storage', event => {
			if (event.key === FOLDED_KEY) {
				folded.value = parse(event.newValue)
			}
		})
	}

	function setFolded(id: number, shut: boolean): void {
		if (folded.value.has(id) === shut) {
			// As it is: nothing to draw again, nothing to store.
			return
		}
		const next = new Set(folded.value)
		if (shut) {
			next.add(id)
		} else {
			next.delete(id)
		}
		folded.value = next
		try {
			localStorage.setItem(FOLDED_KEY, JSON.stringify([...next]))
		} catch {
			// Kept for this visit only.
		}
	}

	return {folded: readonly(folded), setFolded}
}

/** For tests: as it is read from storage now. */
export function resetFolded(): void {
	folded.value = read()
}
