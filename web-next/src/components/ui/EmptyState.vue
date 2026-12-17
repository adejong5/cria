<template>
	<section class="mx-auto flex max-w-md flex-col items-center gap-3 px-6 py-14 text-center">
		<div
			class="flex size-14 items-center justify-center rounded-full"
			:class="win ? 'bg-accent-soft text-accent-text' : 'bg-surface-alt text-muted'"
			aria-hidden="true"
		>
			<slot name="icon">
				<svg
					viewBox="0 0 24 24"
					class="size-7"
					fill="none"
					stroke="currentColor"
					stroke-width="1.8"
					stroke-linecap="round"
					stroke-linejoin="round"
				>
					<path :d="win ? 'M5 12.5l4.5 4.5L19 7.5' : 'M4 13l3-8h10l3 8v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-5zm0 0h5a3 3 0 0 0 6 0h5'" />
				</svg>
			</slot>
		</div>
		<h2 class="text-lg font-semibold">
			{{ title }}
		</h2>
		<p
			v-if="$slots.default"
			class="text-muted"
		>
			<slot />
		</p>
		<slot name="action" />
	</section>
</template>

<script setup lang="ts">
/**
 * What a screen shows when it has nothing to list: a friendly line, and the
 * one thing to do next. `win` is for an emptiness that was earned (everything
 * for today is done) and wears the accent colour.
 */
defineProps<{
	title: string
	win?: boolean
}>()
</script>
