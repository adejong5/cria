import {ref} from 'vue'
import {type SettingsChange, useSaveSettings} from '@/client/queries/settings'
import {useAttempt} from '@/settings/attempt'

/**
 * For a section of the settings page: saves a change to the general
 * settings, and says how it went, in the section's one pair of lines
 * (useAttempt; a section with other changes too hands its own in).
 * `saved` names what was saved last, `failed` is the sentence when it
 * wasn't, and `reverted` is for the fields (SelectField, CheckField).
 */
export function useSaving(lines = useAttempt()) {
	const save = useSaveSettings()
	/** Counts the changes that weren't taken: a field that showed one shows what was before again. */
	const reverted = ref(0)

	async function change(what: string, to: SettingsChange): Promise<boolean> {
		const taken = await lines.attempt(what, 'That couldn\'t be saved. Try again.', () => save.mutateAsync(to))
		if (!taken) {
			reverted.value++
		}
		return taken
	}

	return {change, saved: lines.said, failed: lines.problem, reverted, saving: save.isPending}
}
