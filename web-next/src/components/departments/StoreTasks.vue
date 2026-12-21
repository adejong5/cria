<template>
	<p
		v-if="placed.isError.value"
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
						<!--
							One gesture moves an item, and the store remembers where its name goes.
							Only the select that is being used has every department in it: the
							others say their own, so that a long list isn't hundreds of them over.
						-->
						<select
							class="mt-1.5 min-h-tap max-w-[40%] shrink-0 self-start rounded-control border border-border-strong bg-surface px-2 text-sm text-text"
							:aria-label="`Department of ${row.task.title}`"
							:value="group.id"
							data-department-of
							@pointerdown="choosing = row.task.id"
							@focus="choosing = row.task.id"
							@change="move(row, Number(($event.target as HTMLSelectElement).value))"
						>
							<option
								v-for="each in choosing === row.task.id ? choices : [group]"
								:key="each.id"
								:value="each.id"
							>
								{{ each.title }}
							</option>
						</select>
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
import {type Department, NO_DEPARTMENT, usePlaced, usePutInDepartment} from '@/client/queries/departments'
import {placedKey} from '@/client/queries/keys'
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
// The item whose department is being chosen: its select was touched, or has the keyboard.
const choosing = ref<number | null>(null)
const choices = computed(() => [...props.departments, {id: NO_DEPARTMENT, title: 'No department'}])

// The items were asked for again, so something may have changed: one was
// added, and put where its name goes, or was unchecked. Which is in which
// is one question for the whole list, not one for each item.
watch(() => props.asking, (now, was) => {
	if (was && !now) {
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
		{id: NO_DEPARTMENT, title: 'No department', rows: none},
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
