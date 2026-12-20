<template>
	<DeleteDialog
		v-model:open="open"
		:name="label?.title ?? ''"
		kind="label"
		:remove="remove"
		@deleted="emit('deleted')"
	>
		<p data-label-use>
			{{ goes }}
		</p>
		<p class="text-muted">
			The tasks themselves stay. This can't be undone.
		</p>
	</DeleteDialog>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {type KnownLabel, useLabelChanges, useLabelUse} from '@/client/queries/labels'
import DeleteDialog from '@/components/ui/DeleteDialog.vue'

// Deleting a label: says how many tasks it comes off, and asks.

const props = defineProps<{label?: KnownLabel}>()
const emit = defineEmits<{deleted: []}>()
const open = defineModel<boolean>('open', {default: false})

const changes = useLabelChanges()
const use = useLabelUse(() => props.label?.id, open)

const goes = computed(() => {
	const count = use.data.value
	if (count === undefined) {
		// Not known (yet, or it couldn't be asked): said without a number.
		return use.isError.value ? 'It comes off every task it is on.' : 'Counting the tasks it is on…'
	}
	if (count === 0) {
		return 'It is on no task.'
	}
	return `It comes off the ${count === 1 ? 'one task' : `${count} tasks`} it is on, finished ones too.`
})

async function remove(): Promise<void> {
	if (props.label) {
		await changes.remove(props.label.id)
	}
}
</script>
