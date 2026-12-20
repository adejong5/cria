<template>
	<!-- Only in a store: a list that has departments. -->
	<div
		v-if="departments.data.value?.length"
		class="flex min-w-0 flex-col gap-1"
	>
		<label
			:for="id"
			class="text-sm font-medium"
		>Department</label>
		<select
			:id="id"
			class="min-h-tap min-w-0 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
			:value="shown"
			:disabled="within.isPending.value"
			:aria-describedby="within.isError.value ? id + '-problem' : undefined"
			data-field="department"
			@change="move(Number(($event.target as HTMLSelectElement).value))"
		>
			<option :value="NO_DEPARTMENT">
				None
			</option>
			<option
				v-for="each in departments.data.value"
				:key="each.id"
				:value="each.id"
			>
				{{ each.title }}
			</option>
		</select>
		<!-- One can be chosen all the same: that says which it is in from then on. -->
		<p
			v-if="within.isError.value"
			:id="id + '-problem'"
			class="text-sm text-danger"
			role="alert"
		>
			{{ sayProblem(within.error.value, 'The department couldn\'t be loaded.') }}
		</p>
	</div>
</template>

<script setup lang="ts">
import {computed, useId} from 'vue'
import {sayProblem} from '@/client/problem'
import {NO_DEPARTMENT, useDepartments, usePutInDepartment, useTaskDepartment} from '@/client/queries/departments'
import {useToasts} from '@/components/ui/toasts'

/**
 * Where in the store a task is got: its department, one of its list's.
 * Choosing one is remembered for the task's name: the next task of that
 * name goes there by itself.
 */
const props = defineProps<{
	task: number
	list: number
}>()

const id = useId()
const toasts = useToasts()
const departments = useDepartments(() => props.list)
const within = useTaskDepartment(() => props.task, computed(() => Boolean(departments.data.value?.length)))
const put = usePutInDepartment()
// One that isn't among the list's departments (it was just deleted) counts as none.
const shown = computed(() => departments.data.value?.some(each => each.id === within.data.value) ? within.data.value : NO_DEPARTMENT)

async function move(to: number): Promise<void> {
	try {
		await put(props.task, props.list, to)
	} catch (error) {
		toasts.show(sayProblem(error, 'The department couldn\'t be saved.'), {problem: true})
	}
}
</script>
