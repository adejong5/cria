<template>
	<!-- Only when it was never told: asking again that fails (poor signal in a shop) leaves what is held. -->
	<p
		v-if="placed.isLoadingError.value"
		class="text-danger"
		role="alert"
	>
		{{ sayProblem(placed.error.value, 'The departments of the items couldn\'t be loaded.') }}
	</p>
	<!-- Without knowing which item is in which department, the items aren't shown as if they were in none. -->
	<p
		v-else-if="placed.isPending.value"
		class="text-muted"
		role="status"
	>
		Loading…
	</p>
	<div
		v-else
		class="flex flex-col gap-4"
	>
		<section
			v-for="group in groups"
			:key="group.id"
			:aria-labelledby="`${id}-${group.id}`"
			:data-department="group.id"
		>
			<h2
				:id="`${id}-${group.id}`"
				class="flex items-baseline gap-2 border-b border-border-strong px-1 pb-1 font-semibold"
			>
				{{ group.title }}
				<span class="text-sm font-normal text-muted">{{ group.rows.length }}</span>
			</h2>
			<ul class="flex flex-col">
				<TaskRow
					v-for="row in group.rows"
					:key="row.task.id"
					:row="row"
					:today="today"
					:may-check="mayWrite"
					large
					@check="emit('check', row, $event)"
				>
					<template
						v-if="mayWrite"
						#end
					>
						<!-- One gesture moves an item, and the store remembers where its name goes. -->
						<DepartmentSelect
							:item="row.task.title ?? ''"
							:within="group"
							:departments="departments"
							@move="move(row, $event)"
						/>
					</template>
				</TaskRow>
			</ul>
		</section>
		<p
			class="sr-only"
			aria-live="polite"
		>
			{{ said }}
		</p>
	</div>
</template>

<script setup lang="ts">
import {computed, ref, useId, watch} from 'vue'
import {useQueryClient} from '@tanstack/vue-query'
import {sayProblem} from '@/client/problem'
import {type Department, NO_DEPARTMENT, NONE, usePlaced, usePutInDepartment} from '@/client/queries/departments'
import {placedKey} from '@/client/queries/keys'
import DepartmentSelect from '@/components/departments/DepartmentSelect.vue'
import TaskRow from '@/components/tasks/TaskRow.vue'
import {useToasts} from '@/components/ui/toasts'
import type {Row} from '@/tasks/rows'

/**
 * The open items of a store, in the order it is walked: under their
 * departments, in the departments' order, and the items in no department
 * last. A department with nothing to get isn't shown. Each row says its
 * department and moves to another by choosing it there.
 */
const props = defineProps<{
	list: number
	/** The open items, in the order they have within a department. */
	rows: readonly Row[]
	departments: readonly Department[]
	today: string
	mayWrite: boolean
	/** Whether the items are being asked for: when they have come, which is in which is asked for again. */
	asking: boolean
}>()
const emit = defineEmits<{check: [row: Row, done: boolean]}>()

const id = useId()
const queries = useQueryClient()
const toasts = useToasts()
const placed = usePlaced(() => props.list)
const put = usePutInDepartment()
const said = ref('')

// Which item is in which department is one question for the whole list,
// not one for each item. It is asked again when the items were, and one
// is among them that wasn't when it was last answered: an item that was
// added elsewhere, or unchecked. One added here is written in by what
// adds it (placeNew), and checking one off changes nothing about the rest.
let answeredFor = new Set<number>()
watch(() => placed.dataUpdatedAt.value, () => {
	answeredFor = new Set(props.rows.map(row => row.task.id))
}, {immediate: true})
watch(() => props.asking, (now, was) => {
	if (was && !now && props.rows.some(row => !answeredFor.has(row.task.id) && !placed.data.value?.has(row.task.id))) {
		void queries.invalidateQueries({queryKey: placedKey(props.list), exact: true})
	}
})

const groups = computed(() => {
	// Each item is put with its department once, and the departments are then laid out in their order.
	const within = new Map<number, Row[]>(props.departments.map(each => [each.id, []]))
	const none: Row[] = []
	for (const row of props.rows) {
		// One that isn't among the departments (it was just deleted) counts as none.
		const rows = within.get(placed.data.value?.get(row.task.id) ?? NO_DEPARTMENT) ?? none
		rows.push(row)
	}
	return [
		...props.departments.map(each => ({id: each.id, title: each.title, rows: within.get(each.id) ?? []})),
		{...NONE, rows: none},
	].filter(group => group.rows.length)
})

async function move(row: Row, to: number): Promise<void> {
	const name = props.departments.find(each => each.id === to)?.title
	try {
		await put(row.task.id, props.list, to)
		said.value = name ? `${row.task.title} is now under ${name}.` : `${row.task.title} is now in no department.`
	} catch (error) {
		said.value = `${row.task.title} couldn't be moved, and is back where it was.`
		toasts.show(sayProblem(error, 'The item couldn\'t be moved.'), {problem: true})
	}
}
</script>
