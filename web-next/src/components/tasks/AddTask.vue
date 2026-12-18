<template>
	<form
		class="flex flex-col gap-1"
		@submit.prevent="submit"
	>
		<div class="flex items-center gap-2">
			<input
				:id="id"
				v-model="title"
				type="text"
				class="min-h-tap min-w-0 flex-1 rounded-card border border-border-strong bg-surface px-3 placeholder:text-muted focus-visible:outline-2 focus-visible:outline-primary-text"
				:placeholder="label"
				:aria-label="label"
				:aria-describedby="problem ? id + '-problem' : undefined"
				maxlength="250"
				autocomplete="off"
				enterkeyhint="done"
			>
			<CButton
				look="primary"
				type="submit"
				:busy="busy"
				:disabled="!title.trim()"
			>
				Add
			</CButton>
		</div>
		<p
			v-if="problem"
			:id="id + '-problem'"
			class="text-sm text-danger"
			role="alert"
		>
			{{ problem }}
		</p>
	</form>
</template>

<script setup lang="ts">
import {ref, useId} from 'vue'
import {sayProblem} from '@/client/problem'
import CButton from '@/components/ui/CButton.vue'

/**
 * The line that adds a task: a title, Enter. What was typed stays when the
 * server doesn't take it.
 */
const props = defineProps<{
	/** What the line is for: "Add a task to Groceries". */
	label: string
	add: (title: string) => Promise<unknown>
}>()

const id = useId()
const title = ref('')
const busy = ref(false)
const problem = ref('')

async function submit(): Promise<void> {
	const wanted = title.value.trim()
	if (!wanted || busy.value) {
		return
	}
	busy.value = true
	problem.value = ''
	try {
		await props.add(wanted)
		title.value = ''
	} catch (error) {
		problem.value = sayProblem(error, 'The task couldn\'t be added.')
	} finally {
		busy.value = false
	}
}
</script>
