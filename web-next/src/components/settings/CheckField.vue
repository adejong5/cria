<template>
	<label class="flex min-h-tap cursor-pointer items-center gap-3 py-1">
		<input
			type="checkbox"
			class="size-5 shrink-0 accent-primary"
			:checked="shown"
			:disabled="disabled"
			@change="chosen(($event.target as HTMLInputElement).checked)"
		>
		<span class="flex min-w-0 flex-col">
			<span class="break-words">{{ label }}</span>
			<span
				v-if="hint"
				class="text-sm text-muted"
			>{{ hint }}</span>
		</span>
	</label>
</template>

<script setup lang="ts">
import {ref, watch} from 'vue'

/**
 * Something that is on or off, with its label. A change shows at once;
 * when it wasn't taken (`reverted` counts up), it shows as before again.
 */
const props = defineProps<{
	label: string
	modelValue: boolean
	hint?: string
	disabled?: boolean
	reverted?: number
}>()

const emit = defineEmits<{'update:modelValue': [value: boolean]}>()

const shown = ref(props.modelValue)
watch(() => [props.modelValue, props.reverted], () => {
	shown.value = props.modelValue
})

function chosen(value: boolean): void {
	shown.value = value
	emit('update:modelValue', value)
}
</script>
