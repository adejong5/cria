<template>
	<aside
		role="dialog"
		aria-label="Task"
		data-task-panel="failed"
		class="fixed inset-0 z-20 flex flex-col gap-3 bg-surface p-4 md:left-auto md:w-[30rem] md:border-l md:border-border md:shadow-xl xl:static xl:z-auto xl:shrink-0 xl:shadow-none"
	>
		<p
			class="text-danger"
			role="alert"
		>
			The task couldn't be opened: a part of Cria didn't load. That happens after an update, or when the connection drops.
		</p>
		<div class="flex flex-wrap gap-2">
			<CButton
				look="primary"
				@click="reload"
			>
				Reload
			</CButton>
			<CButton @click="emit('close')">
				Close
			</CButton>
		</div>
		<a
			:href="`${CLASSIC_PREFIX}/tasks/${id}`"
			class="text-sm text-primary-text underline"
		>Open the task in the classic app</a>
	</aside>
</template>

<script setup lang="ts">
import CButton from '@/components/ui/CButton.vue'
import {CLASSIC_PREFIX} from '@/router/classic'

/**
 * In the task panel's place when the panel's own code couldn't be loaded
 * (it is loaded when a task is first opened): says so, and offers a way on.
 */
defineProps<{id: number}>()
const emit = defineEmits<{close: []}>()

function reload(): void {
	window.location.reload()
}
</script>
