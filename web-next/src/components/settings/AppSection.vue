<template>
	<SettingsSection
		name="app"
		title="Adding tasks and looks"
		:saved="saved"
		:failed="failed"
	>
		<SelectField
			:reverted="reverted"
			label="Shortcuts when adding a task"
			:model-value="style"
			:options="STYLES"
			:hint="hintOf(style)"
			data-style
			@update:model-value="setStyle($event)"
		/>
		<ThemePicker />
		<p
			v-if="themeNotKept"
			class="text-danger"
			role="alert"
			data-theme-not-kept
		>
			{{ themeNotKept }} It shows on this device until then.
		</p>
		<p
			v-else
			class="text-sm text-muted"
		>
			The theme is kept with your account: it is the same wherever you sign in.
		</p>
	</SettingsSection>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useSession} from '@/auth/session'
import SelectField from '@/components/settings/SelectField.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import ThemePicker from '@/components/ThemePicker.vue'
import {prefixesOf, type Style, styleOf} from '@/quickadd/style'
import {useSaving} from '@/settings/saving'
import {useThemeNotKept} from '@/theme/account'

// How a line in the add bar is read, and the theme. The theme saves itself (theme/account.ts).

const STYLES = [
	{value: 'todoist', label: 'As in Todoist'},
	{value: 'vikunja', label: 'As in Vikunja'},
	{value: 'off', label: 'None'},
] as const

/** The signs of a set, said from the set itself. */
function hintOf(style: Style | 'off'): string {
	const signs = prefixesOf(style)
	return signs
		? `${signs.label}label, ${signs.project}list, ${signs.priority}1 for the priority, ${signs.assignee}person.`
		: 'A line is the task\'s title, as it is written.'
}

/** As the classic app keeps it, which reads the same setting. */
const KEPT: Record<Style | 'off', string> = {todoist: 'todoist', vikunja: 'vikunja', off: 'disabled'}

const {user} = useSession()
const {change, saved, failed, reverted} = useSaving()
const themeNotKept = useThemeNotKept()
const style = computed(() => styleOf(user.value?.settings?.frontend_settings))

function setStyle(to: string): void {
	if (to === 'todoist' || to === 'vikunja' || to === 'off') {
		// Only this key: what else the apps keep there stays as it is.
		void change('The shortcuts are saved.', {frontend_settings: {quick_add_magic_mode: KEPT[to]}})
	}
}
</script>
