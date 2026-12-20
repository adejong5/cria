<template>
	<DeleteDialog
		v-model:open="open"
		:name="filter?.title ?? ''"
		kind="filter"
		:remove="remove"
		@deleted="emit('deleted')"
	>
		<p>
			The filter goes. The tasks it shows stay where they are. This can't be undone.
		</p>
	</DeleteDialog>
</template>

<script setup lang="ts">
import {type FilterEntry, useFilterChanges} from '@/client/queries/filters'
import DeleteDialog from '@/components/ui/DeleteDialog.vue'

// Deleting a saved filter, after asking.

const props = defineProps<{filter?: FilterEntry}>()
const emit = defineEmits<{deleted: []}>()
const open = defineModel<boolean>('open', {default: false})

const changes = useFilterChanges()

async function remove(): Promise<void> {
	if (props.filter) {
		await changes.remove(props.filter.id)
	}
}
</script>
