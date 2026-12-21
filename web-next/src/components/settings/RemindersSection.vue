<template>
	<SettingsSection
		name="reminders"
		title="Reminders by email"
		:saved="saved"
		:failed="failed"
	>
		<p
			v-if="!mails"
			class="text-sm text-muted"
			data-no-mail
		>
			This server doesn't send email reminders. These settings are kept, and are in effect once it does.
		</p>
		<CheckField
			:reverted="reverted"
			label="A summary of overdue tasks, every day"
			:model-value="settings?.overdue_tasks_reminders_enabled ?? false"
			data-overdue
			@update:model-value="change($event ? 'The daily summary is on.' : 'The daily summary is off.', {overdue_tasks_reminders_enabled: $event})"
		/>
		<div
			v-if="settings?.overdue_tasks_reminders_enabled"
			class="flex flex-col gap-1"
		>
			<label
				:for="id + '-time'"
				class="text-sm font-medium"
			>Sent at</label>
			<input
				:id="id + '-time'"
				type="time"
				class="min-h-tap self-start rounded-control border border-border-strong bg-surface px-3 text-base text-text"
				:value="settings?.overdue_tasks_reminders_time ?? '09:00'"
				data-overdue-time
				@change="setTime($event.target as HTMLInputElement)"
			>
			<p class="text-sm text-muted">
				In your time zone. The push for overdue tasks comes at the same time; it is turned on and off with the other notifications.
			</p>
		</div>
		<CheckField
			:reverted="reverted"
			label="An email when a task's reminder is due"
			:model-value="settings?.email_reminders_enabled ?? false"
			data-email-reminders
			@update:model-value="change($event ? 'Email reminders are on.' : 'Email reminders are off.', {email_reminders_enabled: $event})"
		/>
	</SettingsSection>
</template>

<script setup lang="ts">
import {computed, useId} from 'vue'
import {useSession} from '@/auth/session'
import {useServerInfo} from '@/client/queries/info'
import CheckField from '@/components/settings/CheckField.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import {useSaving} from '@/settings/saving'

// What the server sends by email, and when. Each choice is saved as it is made.

const id = useId()
const {user} = useSession()
const settings = computed(() => user.value?.settings)
const {change, saved, failed, reverted} = useSaving()

const info = useServerInfo()
/** Unknown counts as yes: the note is only for a server that says it sends none. */
const mails = computed(() => info.data.value?.email_reminders_enabled !== false)

async function setTime(field: HTMLInputElement): Promise<void> {
	// A cleared field is not a time, and one that wasn't saved is not in effect: the one before shows again.
	if (!/^\d\d:\d\d$/.test(field.value) || !await change('The time is saved.', {overdue_tasks_reminders_time: field.value})) {
		field.value = settings.value?.overdue_tasks_reminders_time ?? '09:00'
	}
}
</script>
