<template>
	<section
		class="flex flex-col gap-2"
		:aria-labelledby="id"
		data-tray
	>
		<h2
			:id="id"
			class="border-b border-border px-1 pb-1 text-sm font-semibold"
		>
			Planning tray
		</h2>
		<p class="px-1 text-sm text-muted">
			Tasks without a date. Drag one onto the week, or choose Plan.
		</p>
		<p
			v-if="tasks.isError.value"
			class="px-1 text-danger"
			role="alert"
		>
			{{ sayProblem(tasks.error.value, 'The tasks without a date couldn\'t be loaded.') }}
		</p>
		<p
			v-if="tasks.isPending.value"
			class="px-1 text-muted"
			role="status"
		>
			Loading…
		</p>
		<p
			v-else-if="!rows.length && !tasks.hasNextPage.value && !tasks.isError.value"
			class="px-1 text-muted"
			data-tray-empty
		>
			Every task has a date.
		</p>
		<!-- Beside the week it scrolls by itself, so that the week stays in sight to drag onto. -->
		<div class="xl:max-h-96 xl:overflow-y-auto">
			<ul
				v-if="rows.length"
				class="flex flex-col"
				:aria-labelledby="id"
			>
				<PlannableRow
					v-for="item in placed"
					:key="item.row.task.id"
					:row="item.row"
					v-bind="item.bind"
					:today="today"
					:list-name="names.get(item.row.task.project_id ?? 0)"
					:may-plan="mayCheck(item.row)"
					@fold="fold"
					@check="checking.set(item.row, $event)"
					@pick="emit('pick', item.row)"
					@release="emit('release')"
					@plan="emit('plan', item.row)"
				/>
			</ul>
			<MoreTasks
				:more="Boolean(tasks.hasNextPage.value)"
				:loading="tasks.isFetchingNextPage.value"
				:failed="tasks.isError.value"
				@load="tasks.fetchNextPage()"
			/>
		</div>
	</section>
</template>

<script setup lang="ts">
import {computed, useId, watch} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useStores} from '@/client/queries/departments'
import {useUndatedTasks} from '@/client/queries/tasks'
import PlannableRow from '@/components/calendar/PlannableRow.vue'
import MoreTasks from '@/components/tasks/MoreTasks.vue'
import {useChecking} from '@/tasks/checking'
import {useListNames} from '@/tasks/listNames'
import {useNesting} from '@/tasks/nesting'
import {useNow} from '@/tasks/now'
import {ownOnly, type Row, rowsFrom} from '@/tasks/rows'

/**
 * The person's open tasks without a date, in every list, to give a time
 * in the week. What is in a store's list is left out: it is bought on
 * the next visit, not planned one by one.
 */
const emit = defineEmits<{
	pick: [row: Row]
	release: []
	plan: [row: Row]
}>()

const id = useId()
const {user} = useSession()
const {zone, today} = useNow()

// Until it is known which lists are stores, no task is asked for. When that can't be asked, no list is taken as one.
const stores = useStores()
const tasks = useUndatedTasks(() => stores.isPending.value ? undefined : [...stores.data.value ?? []].sort((a, b) => a - b))
// One that was just given a date is held until the tasks are asked for again: it is gone from here at once.
const rows = computed(() => ownOnly(rowsFrom(tasks.data.value?.pages, zone.value), user.value?.id)
	.filter(row => row.due === null && !row.task.done))
// Pages with nothing but other people's tasks are gone past.
watch(() => !rows.value.length && tasks.hasNextPage.value && !tasks.isFetching.value && !tasks.isError.value, on => {
	if (on) {
		void tasks.fetchNextPage()
	}
}, {immediate: true})

const {nest, fold} = useNesting()
const placed = computed(() => nest(rows.value))
const {names, mayCheck} = useListNames()
const checking = useChecking()
</script>
