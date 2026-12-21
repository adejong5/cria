<template>
	<!-- A task's, or one made for a task: its panel. Any other: the event at Google. -->
	<RouterLink
		v-if="entry.task"
		:to="{name: 'task', params: {id: entry.task}}"
		:aria-label="label"
		draggable="false"
	>
		<slot />
	</RouterLink>
	<a
		v-else-if="entry.link"
		:href="entry.link"
		target="_blank"
		rel="noopener noreferrer"
		:aria-label="`${label}, opens in Google Calendar`"
		draggable="false"
	>
		<slot />
	</a>
	<span
		v-else
		:aria-label="label"
		role="img"
	>
		<slot />
	</span>
</template>

<script setup lang="ts">
import {RouterLink} from 'vue-router'
import type {Entry} from '@/calendar/week'

/** What an entry of the week leads to, around however it is drawn. */
defineProps<{
	entry: Entry
	/** The entry as it is read out: its title, when it is, its calendar. */
	label: string
}>()
</script>
