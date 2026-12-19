<template>
	<p
		v-if="says"
		class="text-sm text-muted"
		data-event
	>
		{{ says }}
		<a
			v-if="link"
			:href="link"
			target="_blank"
			rel="noopener noreferrer"
			class="text-primary-text underline"
		>Open the event</a>
	</p>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useSession} from '@/auth/session'
import {useTaskEvent} from '@/client/queries/task'

/**
 * What became of a task's event in Google Calendar, in a line under its
 * due date. Only a task with a time has an event: for another, nothing is
 * asked and nothing is said.
 */
const props = defineProps<{
	id: number
	/** Whether the task is due at a time. */
	timed: boolean
	/** When the task last changed: the event is watched for a while after that. */
	changed: string | undefined
}>()

const {user} = useSession()
const event = useTaskEvent(() => props.id, () => props.timed, () => props.changed)

const says = computed(() => {
	const own = event.data.value?.user_id === user.value?.id
	// What was held of the event of a task that has no time any more says nothing.
	switch (props.timed ? event.data.value?.state : undefined) {
		case 'synced':
			return own ? 'In your Google Calendar.' : 'In the Google Calendar of whoever made the task.'
		case 'pending':
			return 'Being written to Google Calendar…'
		case 'failed':
			return 'It couldn\'t be written to Google Calendar. Cria keeps trying.'
		case 'unlinked':
			return 'Not in Google Calendar: your Google account isn\'t linked.'
		default:
			return ''
	}
})

// Only an address that can be nothing but a page.
const link = computed(() => {
	const address = props.timed ? event.data.value?.link ?? '' : ''
	return address.startsWith('https://') ? address : ''
})
</script>
