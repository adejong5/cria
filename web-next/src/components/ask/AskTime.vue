<template>
	<li
		:data-ask-time="at"
		class="flex flex-col gap-2 border-b border-border px-1 py-2"
	>
		<div class="flex min-h-tap flex-wrap items-center justify-between gap-2">
			<span>{{ label }}</span>
			<span
				v-if="kept !== undefined"
				class="text-sm text-muted"
				role="status"
			>
				Added to your inbox.
				<RouterLink
					:to="{name: 'task', params: {id: kept}}"
					class="font-medium text-primary-text underline"
					@click="emit('open', $event)"
				>
					Open
				</RouterLink>
			</span>
			<CButton
				v-else-if="canKeep && !naming"
				:disabled="busy"
				data-ask-keep
				@click="name"
			>
				Keep
			</CButton>
		</div>
		<!-- What the task is called is the person's to say: the model's words are a start. -->
		<form
			v-if="naming"
			class="flex flex-wrap items-center gap-2"
			@submit.prevent="add"
		>
			<input
				ref="field"
				v-model="title"
				type="text"
				class="min-h-tap min-w-0 flex-1 rounded-card border border-border-strong bg-surface px-3 placeholder:text-muted focus-visible:outline-2 focus-visible:outline-primary-text"
				placeholder="What is it?"
				aria-label="What the task is called"
				maxlength="250"
				autocomplete="off"
				enterkeyhint="done"
			>
			<CButton
				look="primary"
				type="submit"
				:busy="busy"
				:disabled="!title.trim()"
			>
				Add task
			</CButton>
			<CButton
				type="button"
				:disabled="busy"
				@click="naming = false"
			>
				Cancel
			</CButton>
		</form>
	</li>
</template>

<script setup lang="ts">
import {nextTick, ref, useTemplateRef, watch} from 'vue'
import {RouterLink} from 'vue-router'
import CButton from '@/components/ui/CButton.vue'

// A time an answer suggests, which can be kept as a task. This is the row
// and the naming of the task: the task is made by whoever shows the row
// (AskPanel), which says so with `kept`.

const props = defineProps<{
	/** Which of the answer's times this is. */
	at: number
	/** The time as it is said: its day, and from when to when. */
	label: string
	/** What the model said the time is for: a start for the task's title. */
	suggested: string
	/** The task that was made for the time, once there is one. */
	kept?: number
	/** A task is being made, for this time or another of the answer. */
	busy: boolean
	/** Whether there is somewhere to keep a time: the person's inbox. */
	canKeep: boolean
}>()

const emit = defineEmits<{
	/** The time is to be kept as a task of this title. */
	add: [title: string]
	/** The task that was made is being opened. */
	open: [event: MouseEvent]
}>()

const field = useTemplateRef<HTMLInputElement>('field')
const naming = ref(false)
const title = ref('')

// The task was made: its name is no longer asked for.
watch(() => props.kept, kept => {
	if (kept !== undefined) {
		naming.value = false
	}
})

/** Starts naming the task that keeps the time. */
async function name(): Promise<void> {
	naming.value = true
	title.value = props.suggested
	await nextTick()
	field.value?.focus()
}

function add(): void {
	const named = title.value.trim()
	if (named && !props.busy) {
		emit('add', named)
	}
}
</script>
