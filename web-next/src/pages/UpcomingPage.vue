<template>
	<section class="mx-auto flex max-w-2xl flex-col gap-4 px-4 py-8">
		<h1 class="px-1 text-2xl font-semibold">
			Upcoming
		</h1>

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
			v-else-if="tasks.isSuccess.value && !days.length && !tasks.hasNextPage.value"
			title="Nothing coming up"
		>
			Tasks with a date after today show here, day by day.
		</EmptyState>
		<template v-else-if="tasks.data.value">
			<section
				v-for="group in days"
				:key="group.day"
				:aria-labelledby="`${id}-${group.day}`"
				:data-day="group.day"
			>
				<h2
					:id="`${id}-${group.day}`"
					class="border-b border-border px-1 pb-1 pt-2 text-sm font-semibold"
				>
					{{ dayHeading(group.day, today) }}
				</h2>
				<ul class="flex flex-col">
					<TaskRow
						v-for="item in group.rows"
						:key="item.row.task.id"
						:row="item.row"
						v-bind="item.bind"
						:today="today"
						due="time"
						:list-name="names.get(item.row.task.project_id ?? 0)"
						:may-check="mayCheck(item.row)"
						@fold="fold"
						@check="checking.set(item.row, $event)"
					/>
				</ul>
			</section>
			<MoreTasks
				:more="Boolean(tasks.hasNextPage.value)"
				:loading="tasks.isFetchingNextPage.value"
				:failed="tasks.isError.value"
				@load="tasks.fetchNextPage()"
			/>
		</template>
	</section>
</template>

<script setup lang="ts">
import {computed, useId} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useDueTasks} from '@/client/queries/tasks'
import MoreTasks from '@/components/tasks/MoreTasks.vue'
import TaskRow from '@/components/tasks/TaskRow.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import {useChecking} from '@/tasks/checking'
import {dayHeading} from '@/tasks/days'
import {useListNames} from '@/tasks/listNames'
import {useNesting} from '@/tasks/nesting'
import {useNow} from '@/tasks/now'
import {forUpcoming, ownOnly, rowsFrom} from '@/tasks/rows'

// What is due after today, in every list, under a heading for each day:
// the person's own tasks, not the ones assigned to someone else.

const id = useId()
const {user} = useSession()
const {zone, today} = useNow()
const tasks = useDueTasks('after', today, zone)
// A subtask shows under its parent where both are due on the same day.
const {nest, fold} = useNesting()
// The days by themselves: folding a task nests them again, and doesn't make them again.
const grouped = computed(() => forUpcoming(ownOnly(rowsFrom(tasks.data.value?.pages, zone.value), user.value?.id), today.value))
const days = computed(() => grouped.value.map(group => ({day: group.day, rows: nest(group.rows)})))
const {names, mayCheck} = useListNames()
const checking = useChecking()
</script>
