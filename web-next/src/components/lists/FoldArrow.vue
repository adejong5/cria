<template>
	<svg
		viewBox="0 0 16 16"
		class="size-3.5 transition-transform"
		:class="folded ? '' : 'rotate-90'"
		fill="none"
		stroke="currentColor"
		stroke-width="2"
		stroke-linecap="round"
		stroke-linejoin="round"
		aria-hidden="true"
	>
		<path d="M6 3l5 5-5 5" />
	</svg>
</template>

<script setup lang="ts">
// The arrow of something that folds: it points down while that is open.
defineProps<{folded: boolean}>()
</script>
