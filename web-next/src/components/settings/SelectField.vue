<template>
	<div class="flex flex-col gap-1">
		<label
			:for="id"
			class="text-sm font-medium"
		>{{ label }}</label>
		<select
			:id="id"
			class="min-h-tap max-w-full rounded-control border border-border-strong bg-surface px-3 text-base text-text"
			:value="shown"
			:disabled="disabled"
			:aria-describedby="hint ? id + '-hint' : undefined"
			@change="chosen(($event.target as HTMLSelectElement).value)"
		>
			<option
				v-for="option in options"
				:key="option.value"
				:value="option.value"
			>
				{{ option.label }}
			</option>
		</select>
		<p
			v-if="hint"
			:id="id + '-hint'"
			class="text-sm text-muted"
		>
			{{ hint }}
		</p>
	</div>
</template>

<script setup lang="ts">
import {ref, useId, watch} from 'vue'

/**
 * One choice of several, with its label. The values are text. What is
 * chosen shows at once; when it wasn't taken (`reverted` counts up), the
 * value before shows again.
 */
const props = defineProps<{
	label: string
	modelValue: string
	options: readonly {value: string, label: string}[]
	hint?: string
	disabled?: boolean
	reverted?: number
}>()

const emit = defineEmits<{'update:modelValue': [value: string]}>()

const shown = ref(props.modelValue)
watch(() => [props.modelValue, props.reverted], () => {
	shown.value = props.modelValue
})

function chosen(value: string): void {
	shown.value = value
	emit('update:modelValue', value)
}

const id = useId()
</script>
