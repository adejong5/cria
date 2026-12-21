<template>
	<SettingsSection
		name="general"
		title="Date, time and language"
		:saved="saved"
		:failed="failed"
	>
		<SelectField
			:reverted="reverted"
			label="Time zone"
			:model-value="settings?.timezone ?? ''"
			:options="zones"
			hint="Which day is today, and when a reminder is due, go by this."
			data-timezone
			@update:model-value="change('The time zone is saved.', {timezone: $event})"
		/>
		<SelectField
			:reverted="reverted"
			label="The week starts on"
			:model-value="String(settings?.week_start ?? 0)"
			:options="WEEKDAYS"
			data-week-start
			@update:model-value="change('The first day of the week is saved.', {week_start: Number($event)})"
		/>
		<SelectField
			:reverted="reverted"
			label="Language of emails and notifications"
			:model-value="settings?.language || 'en'"
			:options="languageOptions"
			hint="The app itself is in English."
			data-language
			@update:model-value="change('The language is saved.', {language: $event})"
		/>
		<SelectField
			v-if="listOptions.length > 0"
			:reverted="reverted"
			label="Inbox"
			:model-value="String(settings?.default_project_id ?? 0)"
			:options="listOptions"
			hint="The list a new task goes to when it is given no other."
			data-inbox
			@update:model-value="change('The inbox is saved.', {default_project_id: Number($event)})"
		/>
	</SettingsSection>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useSession} from '@/auth/session'
import {takesTasks, useLists} from '@/client/queries/lists'
import {useTimezones} from '@/client/queries/settings'
import SelectField from '@/components/settings/SelectField.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import {languages} from '@/settings/languages'
import {useSaving} from '@/settings/saving'

// What the dates and times in the app go by. Each choice is saved as it is made.

const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'].map((label, day) => ({value: String(day), label}))

const {user} = useSession()
const settings = computed(() => user.value?.settings)
const {change, saved, failed, reverted} = useSaving()

const known = useTimezones()
/** The server's zones; the one in use is among them whatever the server lists. */
const zones = computed(() => [...new Set([settings.value?.timezone ?? '', ...(known.data.value ?? [])])]
	.filter(zone => zone !== '')
	.sort()
	.map(zone => ({value: zone, label: zone.replaceAll('_', ' ')})))

const languageOptions = languages().map(each => ({value: each.code, label: each.name}))

const lists = useLists()
/** The lists a task can be added to; the one in use is among them whatever it is. */
const listOptions = computed(() => (lists.data.value ?? [])
	.filter(list => list.id === settings.value?.default_project_id || takesTasks(list))
	.map(list => ({value: String(list.id), label: list.title ?? ''})))
</script>
