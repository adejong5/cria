<template>
	<CDialog
		v-model:open="open"
		:title="`Delete “${node?.list.title ?? ''}”?`"
		:stay="busy"
	>
		<div class="flex flex-col gap-3">
			<p>
				{{ goes }}
			</p>
			<ul
				v-if="within.length"
				class="list-disc pl-5 text-muted"
			>
				<li
					v-for="list in within.slice(0, SHOWN)"
					:key="list.id"
				>
					{{ list.title }}
				</li>
				<li v-if="within.length > SHOWN">
					and {{ within.length - SHOWN }} more
				</li>
			</ul>
			<p class="text-muted">
				It all goes to the trash, and can be brought back for 30 days.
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
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {useToasts} from '@/components/ui/toasts'
import {sayProblem} from '@/client/problem'
import {useDeleteList, useRestoreList} from '@/client/queries/lists'
import {inside, isGroup, type ListNode} from '@/lists/tree'

// Deleting a list or a group: says what goes with it, and offers to undo it.

const props = defineProps<{node?: ListNode}>()
const emit = defineEmits<{deleted: [id: number]}>()
const open = defineModel<boolean>('open', {default: false})

/** How many of the lists inside are named before "and N more". */
const SHOWN = 6

const problem = ref('')
const {show} = useToasts()
const deletion = useDeleteList()
const restore = useRestoreList()
const busy = computed(() => deletion.isPending.value)

const within = computed(() => props.node ? inside(props.node) : [])

const goes = computed(() => {
	const count = within.value.length
	const lists = count === 1 ? 'list' : `${count} lists`
	if (props.node && isGroup(props.node)) {
		return count === 0 ? 'The group goes. There are no lists in it.' : `The group goes, with the ${lists} inside it and every task in them:`
	}
	// A list with lists inside it is from before groups were told apart.
	return count === 0 ? 'The list goes, with every task in it.' : `The list goes, with every task in it, and the ${lists} inside it with theirs:`
})

watch(open, now => {
	if (now) {
		problem.value = ''
	}
})

async function remove(): Promise<void> {
	const node = props.node
	if (!node) {
		return
	}
	problem.value = ''
	try {
		await deletion.mutateAsync(node.list.id)
	} catch (error) {
		problem.value = sayProblem(error, 'It couldn\'t be deleted. Try again.')
		return
	}
	open.value = false
	emit('deleted', node.list.id)
	show(`“${node.list.title ?? ''}” is in the trash.`, {
		action: {
			label: 'Undo',
			// Waited for here: the toast outlives this dialog, and what is
			// handed to `mutate` is no longer called once the dialog is gone.
			run: async () => {
				try {
					await restore.mutateAsync(node.list.id)
				} catch (error) {
					show(sayProblem(error, 'It couldn\'t be brought back.'), {problem: true})
				}
			},
		},
	})
}
</script>
