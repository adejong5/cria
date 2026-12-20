<template>
	<CDialog
		v-model:open="open"
		:title="`Delete “${label?.title ?? ''}”?`"
		:stay="busy"
	>
		<div class="flex flex-col gap-3">
			<!-- What goes with it is said before it goes. -->
			<p data-label-use>
				{{ goes }}
			</p>
			<p class="text-muted">
				The tasks themselves stay. This can't be undone.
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
import {computed, ref, watch} from 'vue'
import {sayProblem} from '@/client/problem'
import {type KnownLabel, useLabelChanges, useLabelUse} from '@/client/queries/labels'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {useToasts} from '@/components/ui/toasts'

// Deleting a label: says how many tasks it comes off, and asks.

const props = defineProps<{label?: KnownLabel}>()
const emit = defineEmits<{deleted: [id: number]}>()
const open = defineModel<boolean>('open', {default: false})

const problem = ref('')
const busy = ref(false)
const {show} = useToasts()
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

watch(open, now => {
	if (now) {
		problem.value = ''
	}
})

async function remove(): Promise<void> {
	const label = props.label
	if (!label) {
		return
	}
	problem.value = ''
	busy.value = true
	try {
		await changes.remove(label.id)
	} catch (error) {
		problem.value = sayProblem(error, 'The label couldn\'t be deleted. Try again.')
		return
	} finally {
		busy.value = false
	}
	open.value = false
	emit('deleted', label.id)
	show(`“${label.title}” is deleted.`)
}
</script>
