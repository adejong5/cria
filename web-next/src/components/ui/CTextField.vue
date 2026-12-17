<template>
	<div class="flex flex-col gap-1">
		<label
			:for="id"
			class="text-sm font-medium"
		>{{ label }}</label>
		<input
			:id="id"
			v-model="value"
			:type="type"
			:autocomplete="autocomplete"
			:required="required"
			:disabled="disabled"
			:aria-invalid="error ? 'true' : undefined"
			:aria-describedby="describedBy"
			class="min-h-tap rounded-control border bg-surface px-3 text-base text-text placeholder:text-muted disabled:opacity-60"
			:class="error ? 'border-danger' : 'border-border-strong'"
		>
		<p
			v-if="error"
			:id="id + '-error'"
			class="text-sm text-danger"
		>
			{{ error }}
		</p>
		<p
			v-else-if="hint"
			:id="id + '-hint'"
			class="text-sm text-muted"
		>
			{{ hint }}
		</p>
	</div>
</template>

<script setup lang="ts">
import {computed, useId} from 'vue'

/** A line of text with its label. An error takes the hint's place. */
const props = withDefaults(defineProps<{
	label: string
	type?: 'text' | 'password' | 'email' | 'search' | 'url' | 'tel'
	hint?: string
	error?: string
	autocomplete?: string
	required?: boolean
	disabled?: boolean
}>(), {
	type: 'text',
})

const value = defineModel<string>({default: ''})

const id = useId()
const describedBy = computed(() => props.error ? id + '-error' : props.hint ? id + '-hint' : undefined)
</script>
