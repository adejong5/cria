import {ref} from 'vue'
import type {UserGeneralSettingsWritable} from '@/client/generated/types.gen'
import {sayProblem} from '@/client/problem'
import {useSaveSettings} from '@/client/queries/settings'

/**
 * For a section of the settings page: saves a change to the general
 * settings, and says how it went. `saved` names what was saved last, for
 * the line that says so; `failed` is the sentence when it wasn't, and
 * `reverted` is for the fields (SelectField, CheckField).
 */
export function useSaving() {
	const save = useSaveSettings()
	const saved = ref('')
	const failed = ref('')
	/** Counts the changes that weren't taken: a field that showed one shows what was before again. */
	const reverted = ref(0)

	async function change(what: string, to: UserGeneralSettingsWritable): Promise<boolean> {
		saved.value = ''
		failed.value = ''
		try {
			await save.mutateAsync(to)
			saved.value = what
			return true
		} catch (error) {
			failed.value = sayProblem(error, 'That couldn\'t be saved. Try again.')
			reverted.value++
			return false
		}
	}

	return {change, saved, failed, reverted, saving: save.isPending}
}
