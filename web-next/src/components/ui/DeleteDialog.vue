<template>
	<CDialog
		v-model:open="open"
		:title="`Delete “${name}”?`"
		:stay="busy"
	>
		<div class="flex flex-col gap-3">
			<!-- What goes with it, said before it goes. -->
			<slot />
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
				@click="go"
			>
				Delete
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {ref, watch} from 'vue'
import {sayProblem} from '@/client/problem'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {useToasts} from '@/components/ui/toasts'

/**
 * Asks before something is deleted for good, deletes it, and says so. A
 * refusal is said in the dialog, which stays open.
 */
const props = defineProps<{
	/** What the thing is called. */
	name: string
	/** The kind of thing, for "The label couldn't be deleted." */
	kind: string
	/** Deletes it. */
	remove: () => Promise<void>
}>()
const emit = defineEmits<{deleted: []}>()
const open = defineModel<boolean>('open', {default: false})

const problem = ref('')
const busy = ref(false)
const {show} = useToasts()

watch(open, now => {
	if (now) {
		problem.value = ''
	}
})

async function go(): Promise<void> {
	// As it is called now: it may be gone from where the name is read once it is deleted.
	const name = props.name
	problem.value = ''
	busy.value = true
	try {
		await props.remove()
	} catch (error) {
		problem.value = sayProblem(error, `The ${props.kind} couldn't be deleted. Try again.`)
		return
	} finally {
		busy.value = false
	}
	open.value = false
	emit('deleted')
	show(`“${name}” is deleted.`)
}
</script>
