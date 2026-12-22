import {type Ref, ref} from 'vue'

/** A yes or no that is kept in this browser under a key: yes is stored, no is the key's absence. */
export function storedFlag(key: string): {value: Ref<boolean>, set: (to: boolean) => void, reset: () => void} {
	function read(): boolean {
		try {
			return localStorage.getItem(key) === 'yes'
		} catch {
			return false
		}
	}
	const value = ref(read())
	function set(to: boolean): void {
		value.value = to
		try {
			if (to) {
				localStorage.setItem(key, 'yes')
			} else {
				localStorage.removeItem(key)
			}
		} catch {
			// Kept for this visit only.
		}
	}
	return {value, set, reset: () => { value.value = read() }}
}
