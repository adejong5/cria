<template>
	<div class="flex flex-col gap-3">
		<p
			v-if="tasks.isError.value"
			class="px-1 text-danger"
			role="alert"
		>
			{{ sayProblem(tasks.error.value, 'The tasks couldn\'t be loaded.') }}
		</p>
		<!-- A failure says so above and leaves what is loaded: asking again after a change can fail too. -->
		<p
			v-if="tasks.isPending.value"
			class="px-1 text-muted"
			role="status"
		>
			Loading…
		</p>
		<EmptyState
			v-else-if="tasks.isSuccess.value && !rows.length && !tasks.hasNextPage.value"
			:title="emptyTitle"
		>
			<slot name="empty" />
		</EmptyState>
		<template v-else-if="tasks.data.value">
			<ul
				class="flex flex-col"
				aria-label="Tasks"
			>
				<TaskRow
					v-for="item in nested"
					:key="item.row.task.id"
					:row="item.row"
					v-bind="item.bind"
					:today="today"
					:list-name="names.get(item.row.task.project_id ?? 0)"
					:may-check="mayCheck(item.row)"
					@fold="fold"
					@check="checking.set(item.row, $event)"
				/>
			</ul>
			<MoreTasks
				:more="Boolean(tasks.hasNextPage.value)"
				:loading="tasks.isFetchingNextPage.value"
				:failed="tasks.isError.value"
				@load="tasks.fetchNextPage()"
			/>
		</template>
	</div>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {sayProblem} from '@/client/problem'
import {useFilterTasks, useLabelTasks} from '@/client/queries/tasks'
import MoreTasks from '@/components/tasks/MoreTasks.vue'
import TaskRow from '@/components/tasks/TaskRow.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import {useChecking} from '@/tasks/checking'
import {useListNames} from '@/tasks/listNames'
import {useNesting} from '@/tasks/nesting'
import {useNow} from '@/tasks/now'
import {rowsFrom} from '@/tasks/rows'

/**
 * Tasks from every list that something finds: a saved filter, or a
 * label. In the order the server gives them, each with its list's name;
 * a subtask shows under its parent where both are found.
 */
const props = defineProps<{
	/** A saved filter, by the id the server lists it under (below -1), and its list view if it has one. */
	filter?: number
	view?: number
	/** A label: its open tasks. */
	label?: number
	emptyTitle: string
}>()

const {zone, today} = useNow()
// One of the two is asked for; the other waits for an id it never gets.
const found = useFilterTasks(() => props.filter, () => props.view)
const labelled = useLabelTasks(() => props.label)
const tasks = props.filter !== undefined ? found : labelled

const rows = computed(() => rowsFrom(tasks.data.value?.pages, zone.value))
const {nest, fold} = useNesting()
const nested = computed(() => nest(rows.value))
const {names, mayCheck} = useListNames()
const checking = useChecking()
</script>
