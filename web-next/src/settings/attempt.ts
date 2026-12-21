import {onScopeDispose, ref, type Ref, watch} from 'vue'
import {sayProblem} from '@/client/problem'

/**
 * For a section of the settings page, what isn't a general setting (those
 * have useSaving): does something and says how it went. `said` is the
 * sentence when it worked, `problem` the one when it didn't.
 */
export function useAttempt() {
	const said = ref('')
	const problem = ref('')

	async function attempt(what: string, fallback: string, work: () => Promise<unknown>): Promise<boolean> {
		said.value = ''
		problem.value = ''
		try {
			await work()
			said.value = what
			return true
		} catch (error) {
			problem.value = sayProblem(error, fallback)
			return false
		}
	}

	return {attempt, said, problem}
}

/**
 * An address an `<img>` can show a picture's bytes at: empty while there
 * are none. The address is given back when the bytes are others, and when
 * whatever shows them goes away.
 */
export function usePictureAddress(bytes: () => Blob | undefined): Ref<string> {
	const address = ref('')
	const release = () => {
		if (address.value) {
			URL.revokeObjectURL(address.value)
			address.value = ''
		}
	}
	watch(bytes, now => {
		release()
		address.value = now ? URL.createObjectURL(now) : ''
	}, {immediate: true})
	onScopeDispose(release)
	return address
}
