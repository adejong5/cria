<template>
	<!--
		The label is the tap target: as large as a finger, around a smaller mark.
		"relative": the checkbox itself is out of sight ("sr-only", which places it by the nearest part that says
		so). Placed by its own label, it is where the label is wherever the label is used, also in a part that
		scrolls and doesn't say so itself: placed by the page, a tap would scroll the page to it (see AppLayout).
	-->
	<label class="group relative inline-flex size-tap shrink-0 cursor-pointer items-center justify-center">
		<input
			v-model="done"
			type="checkbox"
			class="peer sr-only"
			:aria-label="label"
			:disabled="disabled"
		>
		<span
			class="flex size-6 items-center justify-center rounded-full border-2 transition-colors peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary-text peer-disabled:opacity-60"
			:class="[colours[priority].border, done ? colours[priority].fill : 'group-hover:bg-surface-alt']"
		>
			<svg
				v-if="done"
				viewBox="0 0 16 16"
				class="size-3.5 text-surface"
				fill="none"
				stroke="currentColor"
				stroke-width="2.5"
				stroke-linecap="round"
				stroke-linejoin="round"
				aria-hidden="true"
			>
				<path d="M3.5 8.5l3 3 6-7" />
			</svg>
		</span>
	</label>
</template>

<script setup lang="ts">
/**
 * The checkbox of a task: one tap checks it off. Its ring has the colour of
 * the task's priority, P1 (urgent) to P4 (none).
 */
withDefaults(defineProps<{
	/** What is checked off, for a screen reader: "Done: Water the plants". */
	label: string
	priority?: 1 | 2 | 3 | 4
	disabled?: boolean
}>(), {
	priority: 4,
})

const done = defineModel<boolean>({default: false})

const colours = {
	1: {border: 'border-p1', fill: 'bg-p1'},
	2: {border: 'border-p2', fill: 'bg-p2'},
	3: {border: 'border-p3', fill: 'bg-p3'},
	4: {border: 'border-p4', fill: 'bg-p4'},
}
</script>
