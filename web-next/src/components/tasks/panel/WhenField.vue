<template>
	<fieldset class="flex flex-col gap-1">
		<legend class="mb-1 text-sm font-medium">
			{{ label }}
		</legend>
		<div class="flex flex-wrap items-center gap-2">
			<input
				type="date"
				class="min-h-tap min-w-0 flex-1 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
				:aria-label="`${label}: day`"
				:value="modelValue.day"
				data-when="day"
				@change="setDay(($event.target as HTMLInputElement).value)"
			>
			<input
				v-if="timed"
				type="time"
				class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text disabled:opacity-60"
				:aria-label="`${label}: time`"
				:value="clockOf(modelValue.minutes)"
				:disabled="!modelValue.day"
				data-when="time"
				@change="setTime(($event.target as HTMLInputElement).value)"
			>
			<button
				v-if="modelValue.day"
				type="button"
				class="inline-flex size-tap cursor-pointer items-center justify-center rounded-control text-muted hover:bg-surface-alt"
				:aria-label="`Remove ${label.toLowerCase()}`"
				data-when="clear"
				@click="emit('update:modelValue', NO_WHEN)"
			>
				<CloseIcon class="size-4" />
			</button>
		</div>
		<p
			v-if="hint"
			class="text-sm text-muted"
		>
			{{ hint }}
		</p>
	</fieldset>
</template>

<script setup lang="ts">
import CloseIcon from '@/components/ui/CloseIcon.vue'
import {isDay} from '@/tasks/days'
import {clockOf, minutesOf, NO_WHEN, type When} from '@/tasks/edit'

/**
 * A date of a task: a day, and beside it a time where one can be given.
 * A time field left empty is no time: the task is due on the day.
 */
const props = defineProps<{
	label: string
	modelValue: When
	/** Whether a time can be given. */
	timed?: boolean
	hint?: string
}>()

const emit = defineEmits<{'update:modelValue': [when: When]}>()

function setDay(text: string): void {
	if (text === '') {
		emit('update:modelValue', NO_WHEN)
	} else if (isDay(text)) {
		emit('update:modelValue', {day: text, minutes: props.modelValue.minutes})
	}
}

function setTime(text: string): void {
	if (props.modelValue.day) {
		emit('update:modelValue', {day: props.modelValue.day, minutes: minutesOf(text)})
	}
}
</script>
