<template>
	<button
		:type="type"
		:disabled="disabled || busy"
		:aria-busy="busy || undefined"
		class="inline-flex min-h-tap cursor-pointer items-center justify-center gap-2 rounded-control px-4 text-base font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-60"
		:class="looks[look]"
	>
		<span
			v-if="busy"
			class="size-4 animate-spin rounded-full border-2 border-current border-r-transparent"
			aria-hidden="true"
		/>
		<slot />
	</button>
</template>

<script setup lang="ts">
/**
 * A button. `primary` is for the one thing to do next on a screen; the rest
 * are `quiet` or `plain`.
 */
withDefaults(defineProps<{
	look?: 'primary' | 'quiet' | 'plain' | 'danger'
	type?: 'button' | 'submit'
	disabled?: boolean
	/** Working on it: shows a spinner and takes no more clicks. */
	busy?: boolean
}>(), {
	look: 'quiet',
	type: 'button',
})

const looks = {
	primary: 'bg-primary text-on-primary hover:brightness-110',
	quiet: 'border border-border-strong bg-surface text-text hover:bg-surface-alt',
	plain: 'text-primary-text hover:bg-primary-soft',
	danger: 'bg-danger text-on-danger hover:brightness-110',
}
</script>
