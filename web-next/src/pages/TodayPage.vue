<template>
	<section class="mx-auto flex max-w-2xl flex-col gap-4 px-4 py-8">
		<header class="flex flex-col px-1">
			<h1 class="text-2xl font-semibold">
				Today
			</h1>
			<p class="text-muted">
				{{ dateLabel(today, today) }}
			</p>
		</header>

		<AddTask
			v-if="inbox !== undefined"
			label="Add a task for today"
			:add="add"
		/>

		<p
			v-if="late.isPending.value && due.isPending.value"
			class="px-1 text-muted"
			role="status"
		>
			Loading…
		</p>
		<EmptyState
			v-else-if="late.isSuccess.value && due.isSuccess.value && !hasOverdue && !groups.today.length && !due.hasNextPage.value"
			title="Nothing left for today"
			win
		>
			Enjoy it, or add something above.
		</EmptyState>
		<template v-else>
			<!-- Each of the two says so by itself when it couldn't be loaded: the other is still shown. -->
			<p
				v-if="late.isError.value"
				class="px-1 text-danger"
				role="alert"
			>
				{{ sayProblem(late.error.value, 'What is overdue couldn\'t be loaded.') }}
			</p>
			<p
				v-if="due.isError.value"
				class="px-1 text-danger"
				role="alert"
			>
				{{ sayProblem(due.error.value, 'What is due today couldn\'t be loaded.') }}
			</p>
			<p
				v-if="late.isPending.value"
				class="px-1 text-sm text-muted"
				role="status"
			>
				Loading what is overdue…
			</p>
			<section
				v-if="hasOverdue"
				:aria-labelledby="id + '-late'"
			>
				<h2
					:id="id + '-late'"
					class="border-b border-border px-1 pb-1 text-sm font-semibold text-danger"
				>
					Overdue
				</h2>
				<ul class="flex flex-col">
					<TaskRow
						v-for="row in groups.late"
						:key="row.task.id"
						:row="row"
						:today="today"
						:list-name="names.get(row.task.project_id ?? 0)"
						:may-check="mayCheck(row)"
						@check="checking.set(row, $event)"
					/>
				</ul>
				<MoreTasks
					:more="moreLate"
					:loading="late.isFetchingNextPage.value"
					:failed="late.isError.value"
					@load="late.fetchNextPage()"
				/>
			</section>
			<p
				v-if="due.isPending.value"
				class="px-1 text-sm text-muted"
				role="status"
			>
				Loading what is due today…
			</p>
			<!-- Its heading is there only when "Overdue" is above it: without one, the list names itself. -->
			<section
				v-if="groups.today.length"
				:aria-labelledby="hasOverdue ? id + '-today' : undefined"
			>
				<h2
					v-if="hasOverdue"
					:id="id + '-today'"
					class="border-b border-border px-1 pb-1 pt-3 text-sm font-semibold"
				>
					Today
				</h2>
				<ul
					class="flex flex-col"
					:aria-label="hasOverdue ? undefined : 'Due today'"
				>
					<TaskRow
						v-for="row in groups.today"
						:key="row.task.id"
						:row="row"
						:today="today"
						due="time"
						:list-name="names.get(row.task.project_id ?? 0)"
						:may-check="mayCheck(row)"
						@check="checking.set(row, $event)"
					/>
				</ul>
			</section>
			<MoreTasks
				:more="Boolean(due.hasNextPage.value)"
				:loading="due.isFetchingNextPage.value"
				:failed="due.isError.value"
				@load="due.fetchNextPage()"
			/>
		</template>
	</section>
</template>

<script setup lang="ts">
import {computed, useId} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useAddTask, useDueTasks} from '@/client/queries/tasks'
import AddTask from '@/components/tasks/AddTask.vue'
import MoreTasks from '@/components/tasks/MoreTasks.vue'
import TaskRow from '@/components/tasks/TaskRow.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import {useToasts} from '@/components/ui/toasts'
import {useChecking} from '@/tasks/checking'
import {dateLabel} from '@/tasks/days'
import {useListNames} from '@/tasks/listNames'
import {useNow} from '@/tasks/now'
import {forToday, ownOnly, rowsFrom} from '@/tasks/rows'

// What is due today, in every list, and before it what is overdue: the
// person's own tasks, not the ones assigned to someone else. "Today" is
// today where the person is: their account's time zone.

const id = useId()
const {user} = useSession()
const {zone, today} = useNow()
// Two questions, so that today's tasks never wait behind what is overdue.
// Their answers overlap by design (see useDueTasks): a task in both is one row.
const late = useDueTasks('before', today, zone)
const due = useDueTasks('on', today, zone)
const groups = computed(() => forToday(
	ownOnly(rowsFrom([...(late.data.value?.pages ?? []), ...(due.data.value?.pages ?? [])], zone.value), user.value?.id),
	today.value,
))
// Whether more of what is overdue may be left to load. The question for
// it reaches into today (see useDueTasks), in order of date: once a whole
// part of the answer is today's, what follows is today's too, and the
// other question has that.
const moreLate = computed(() => {
	const last = late.data.value?.pages.at(-1)
	return late.hasNextPage.value === true
		&& last !== undefined
		&& rowsFrom([last], zone.value).some(row => row.due !== null && row.due.day < today.value)
})
// "Overdue" is there also when none of what is loaded so far is shown
// (someone else's tasks are left out): there may be more to load.
const hasOverdue = computed(() => groups.value.late.length > 0 || moreLate.value)
const {names, mayCheck} = useListNames()
const checking = useChecking()

const inbox = computed(() => user.value?.settings?.default_project_id || undefined)
const adding = useAddTask()
const toasts = useToasts()

async function add(title: string): Promise<void> {
	const {pinned} = await adding.mutateAsync({list: inbox.value!, title, due: {day: today.value, zone: zone.value}})
	if (!pinned) {
		toasts.show('The task was added, but its day couldn\'t be saved for your time zone. It may show a day off somewhere else.', {problem: true})
	}
}
</script>
