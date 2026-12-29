<template>
	<CDialog
		v-model:open="open"
		:title="`Delete the completed tasks of “${list?.title ?? ''}”?`"
		:stay="busy"
	>
		<div
			class="flex flex-col gap-3"
			aria-live="polite"
		>
			<p v-if="count === undefined && !problem">
				Counting the completed tasks…
			</p>
			<p v-else-if="count === 0">
				This list has no completed tasks.
			</p>
			<template v-else-if="count !== undefined">
				<p data-completed-count>
					<strong>{{ tasks(count) }}</strong> {{ count === 1 ? 'is' : 'are' }} about to be deleted. The open tasks stay.
				</p>
				<p class="text-muted">
					{{ count === 1 ? 'It goes' : 'They go' }} to the trash, and can be brought back for 30 days.
				</p>
				<p
					v-if="busy"
					data-completed-progress
				>
					Deleted {{ whole(deleted) }} of {{ whole(count) }}…
				</p>
			</template>
			<p
				v-if="problem"
				class="text-sm text-danger"
				role="alert"
			>
				{{ problem }}
			</p>
		</div>

		<template #actions>
			<CButton
				:disabled="busy"
				@click="open = false"
			>
				{{ count ? 'Cancel' : 'Close' }}
			</CButton>
			<CButton
				v-if="count"
				look="danger"
				:busy="busy"
				data-completed-delete
				@click="remove"
			>
				Delete {{ tasks(count) }}
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {ref, watch} from 'vue'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {useToasts} from '@/components/ui/toasts'
import {sayProblem} from '@/client/problem'
import {countCompleted, useDeleteCompleted} from '@/client/queries/completed'
import type {List} from '@/lists/tree'

// Deleting all of a list's completed tasks at once. It says how many that
// is before anything is deleted, and how far it is while it deletes: a
// list can have thousands, which the server takes a hundred at a time.

const props = defineProps<{list?: List}>()
const open = defineModel<boolean>('open', {default: false})

/** How many completed tasks the list has. Not known until the server has said. */
const count = ref<number>()
const deleted = ref(0)
const busy = ref(false)
const problem = ref('')
const {show} = useToasts()
const deleteCompleted = useDeleteCompleted()

const whole = (n: number): string => n.toLocaleString('en-US')
const tasks = (n: number): string => `${whole(n)} completed ${n === 1 ? 'task' : 'tasks'}`

/** Counts the list's completed tasks. What went wrong with it comes after `said`, which is what is already to say. */
async function recount(said = ''): Promise<void> {
	const id = props.list?.id
	count.value = undefined
	if (id === undefined) {
		return
	}
	try {
		const now = await countCompleted(id)
		// Another list was opened meanwhile: this answer is of the last one.
		if (props.list?.id === id) {
			count.value = now
		}
	} catch (error) {
		if (props.list?.id === id) {
			problem.value = `${said} ${sayProblem(error, 'The completed tasks couldn\'t be counted. Try again.')}`.trim()
		}
	}
}

// Counted each time it is opened: tasks are completed all the time.
watch(open, now => {
	if (now) {
		problem.value = ''
		deleted.value = 0
		void recount()
	}
}, {immediate: true})

async function remove(): Promise<void> {
	const list = props.list
	if (!list || busy.value) {
		return
	}
	problem.value = ''
	deleted.value = 0
	busy.value = true
	try {
		const {deleted: gone, left} = await deleteCompleted(list.id, sofar => { deleted.value = sofar })
		if (left > 0) {
			// Some were changed while it ran, and a round came back empty: not done, and it says so.
			problem.value = `${gone ? `${tasks(gone)} ${gone === 1 ? 'was' : 'were'} deleted.` : 'Nothing was deleted.'} Some tasks changed meanwhile, and completed tasks are still there.`
			await recount(problem.value)
			return
		}
		open.value = false
		show(`${tasks(gone)} of “${list.title ?? ''}” ${gone === 1 ? 'is' : 'are'} in the trash.`)
	} catch (error) {
		// What was deleted before it failed stays deleted: the count says what is left.
		const before = deleted.value
		problem.value = `${sayProblem(error, 'The tasks couldn\'t all be deleted.')} ${before ? `${tasks(before)} ${before === 1 ? 'was' : 'were'} deleted before that.` : 'Nothing was deleted.'}`
		await recount(problem.value)
	} finally {
		busy.value = false
	}
}
</script>
