<template>
	<aside
		role="dialog"
		aria-label="Task"
		data-task-panel="failed"
		:class="PANEL_FRAME"
	>
		<!-- The account couldn't be loaded: the panel reads the person's time zone, so it waits for it. -->
		<PersonGate
			v-if="why === 'account'"
			needed
		/>
		<div
			v-else
			class="flex flex-col items-start gap-3 px-5 py-8"
		>
			<p
				class="text-danger"
				role="alert"
			>
				The task couldn't be opened: a part of Cria didn't load. That happens after an update, or when the connection drops.
			</p>
			<CButton
				look="primary"
				@click="reload"
			>
				Reload
			</CButton>
		</div>
		<div class="flex flex-col items-start gap-3 px-5">
			<CButton @click="emit('close')">
				Close
			</CButton>
			<a
				:href="`${CLASSIC_PREFIX}/tasks/${id}`"
				class="text-sm text-primary-text underline"
			>Open the task in the classic app</a>
		</div>
	</aside>
</template>

<script setup lang="ts">
import PersonGate from '@/components/PersonGate.vue'
import {PANEL_FRAME} from '@/components/tasks/panelFrame'
import CButton from '@/components/ui/CButton.vue'
import {CLASSIC_PREFIX} from '@/router/classic'

/**
 * In the task panel's place when it can't be shown: its own code couldn't
 * be loaded (it is loaded when a task is first opened), or the person's
 * account couldn't. Says so, and offers a way on.
 */
defineProps<{
	id: number
	why: 'code' | 'account'
}>()
const emit = defineEmits<{close: []}>()

function reload(): void {
	window.location.reload()
}
</script>
