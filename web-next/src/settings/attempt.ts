import {ref} from 'vue'
import {sayProblem} from '@/client/problem'

/**
 * For a section of the settings page: does something and says how it
 * went, in the section's one pair of lines. Changes to the general
 * settings go through useSaving, which is built on this. `said` is the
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
