<template>
	<CDialog
		v-model:open="open"
		:title="`Delete “${filter?.title ?? ''}”?`"
		:stay="busy"
	>
		<div class="flex flex-col gap-3">
			<p>
				The filter goes. The tasks it shows stay where they are. This can't be undone.
			</p>
			<p
				v-if="problem"
				class="text-sm text-danger"
				role="alert"
			>
				{{ problem }}
			</p>
		</div>

		<template #actions>
			<CButton @click="open = false">
				Cancel
			</CButton>
			<CButton
				look="danger"
				:busy="busy"
				@click="remove"
			>
				Delete
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {ref, watch} from 'vue'
import {sayProblem} from '@/client/problem'
import {type FilterEntry, useFilterChanges} from '@/client/queries/filters'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {useToasts} from '@/components/ui/toasts'

// Deleting a saved filter, after asking.

const props = defineProps<{filter?: FilterEntry}>()
const emit = defineEmits<{deleted: [id: number]}>()
const open = defineModel<boolean>('open', {default: false})

const problem = ref('')
const busy = ref(false)
const {show} = useToasts()
const changes = useFilterChanges()

watch(open, now => {
	if (now) {
		problem.value = ''
	}
})

async function remove(): Promise<void> {
	const filter = props.filter
	if (!filter) {
		return
	}
	problem.value = ''
	busy.value = true
	try {
		await changes.remove(filter.id)
	} catch (error) {
		problem.value = sayProblem(error, 'The filter couldn\'t be deleted. Try again.')
		return
	} finally {
		busy.value = false
	}
	open.value = false
	emit('deleted', filter.id)
	show(`“${filter.title}” is deleted.`)
}
</script>
