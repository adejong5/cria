<script setup lang="ts">
import {computed} from 'vue'
import {milestones, type MilestoneId} from '../milestones'

// Shows whether the feature a page describes works today or is still planned,
// and which milestone it lands in. Status colours never use the gold accent.
const props = defineProps<{
	milestone?: MilestoneId
}>()

const label = computed(() => {
	if (!props.milestone) {
		return 'Works today'
	}
	const name = milestones[props.milestone]
	if (!name) {
		// Markdown isn't type checked, so catch a typo'd or renamed id at build time.
		throw new Error(`<Status milestone="${props.milestone}"> is not one of: ${Object.keys(milestones).join(', ')}`)
	}
	return `Planned · ${name}`
})
</script>

<template>
	<p class="cria-status" :class="milestone ? 'is-planned' : 'is-ready'">
		<span class="cria-status__dot" aria-hidden="true" />
		{{ label }}
	</p>
</template>
