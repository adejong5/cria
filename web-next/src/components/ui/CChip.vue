<template>
	<span
		class="inline-flex min-h-7 items-center gap-1 rounded-full px-2.5 text-sm"
		:class="tones[tone]"
	>
		<slot />
		<button
			v-if="removeLabel"
			type="button"
			class="relative -mr-1.5 inline-flex size-6 cursor-pointer items-center justify-center rounded-full after:absolute after:left-1/2 after:top-1/2 after:size-tap after:-translate-x-1/2 after:-translate-y-1/2 after:content-[''] hover:bg-surface"
			:aria-label="removeLabel"
			@click="emit('remove')"
		>
			<svg
				viewBox="0 0 16 16"
				class="size-3"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				aria-hidden="true"
			>
				<path d="M4 4l8 8M12 4l-8 8" />
			</svg>
		</button>
	</span>
</template>

<script setup lang="ts">
/**
 * A small label: a date, a list, a person. With `removeLabel` it has a
 * button to take it away, named for a screen reader ("Remove the date").
 */
withDefaults(defineProps<{
	tone?: 'plain' | 'primary' | 'accent'
	removeLabel?: string
}>(), {
	tone: 'plain',
})

const emit = defineEmits<{remove: []}>()

const tones = {
	plain: 'bg-surface-alt text-text',
	primary: 'bg-primary-soft text-primary-text',
	accent: 'bg-accent-soft text-accent-text',
}
</script>
