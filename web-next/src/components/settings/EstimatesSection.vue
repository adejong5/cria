<template>
	<SettingsSection
		v-if="settings.data.value?.enabled"
		name="estimates"
		title="How long tasks take"
		:saved="said"
		:failed="problem"
	>
		<CheckField
			label="Estimate how long my tasks take"
			hint="Cria's AI guesses a length for each open task you make, from its title, notes, list and labels, when nobody is using it. Planning a task starts from that length, and you can always pick another. Turned off, the tasks you make are no longer given to the AI for this, and their estimates are deleted."
			:model-value="settings.data.value.wanted"
			:reverted="reverted"
			data-estimates-wanted
			@update:model-value="save"
		/>
	</SettingsSection>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {useAi} from '@/client/queries/ai'
import {useEstimateSettings, useSaveEstimateSettings} from '@/client/queries/estimates'
import CheckField from '@/components/settings/CheckField.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import {useAttempt} from '@/settings/attempt'

// Whether the tasks a person makes are estimated. Only where the server
// estimates tasks at all, which it says; a server without a language
// model isn't asked.

const {ready} = useAi()
const settings = useEstimateSettings(ready)
const saving = useSaveEstimateSettings()
const {attempt, said, problem} = useAttempt()
const reverted = ref(0)

async function save(wanted: boolean): Promise<void> {
	const done = await attempt(
		wanted ? 'Your tasks will be estimated.' : 'Your tasks are no longer estimated.',
		'That couldn\'t be saved. Try again.',
		() => saving.mutateAsync(wanted),
	)
	if (!done) {
		reverted.value++
	}
}
</script>
