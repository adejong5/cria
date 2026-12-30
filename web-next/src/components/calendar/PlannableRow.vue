<template>
	<TaskRow
		:row="row"
		:today="today"
		:may-check="mayPlan"
		:draggable="mayPlan"
		:class="held ? 'opacity-50' : ''"
		@dragstart="onDragStart"
		@dragend="onDragEnd"
	>
		<template
			v-if="mayPlan"
			#end
		>
			<CButton
				look="plain"
				class="shrink-0"
				:aria-label="`Plan ${row.task.title}`"
				data-plan
				@click="emit('plan')"
			>
				Plan
			</CButton>
		</template>
	</TaskRow>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import TaskRow from '@/components/tasks/TaskRow.vue'
import CButton from '@/components/ui/CButton.vue'
import type {Day} from '@/tasks/days'
import type {Row} from '@/tasks/rows'

/**
 * A task beside the week that can be given a time in it: by dragging it
 * there, or with its button, which is the way with a keyboard and on a
 * phone. What else a TaskRow takes is passed on to it.
 */
const props = defineProps<{
	row: Row
	today: Day
	/** Whether the person may change the task. */
	mayPlan: boolean
}>()
const emit = defineEmits<{
	/** It is being dragged. */
	pick: []
	/** It no longer is, wherever it was let go. */
	release: []
	plan: []
}>()

const held = ref(false)

function onDragStart(event: DragEvent): void {
	if (!props.mayPlan) {
		return
	}
	held.value = true
	// Some browsers drag nothing that has no data. Not as text: a field it is let go over would take it.
	event.dataTransfer?.setData('application/x-cria-task', String(props.row.task.id))
	if (event.dataTransfer) {
		event.dataTransfer.effectAllowed = 'move'
	}
	emit('pick')
}

function onDragEnd(): void {
	held.value = false
	emit('release')
}
</script>
