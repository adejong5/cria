<template>
	<!-- A task the person may only read: what it says, and nothing to change it with. -->
	<div
		class="flex flex-col gap-5"
		data-read-only
	>
		<div>
			<h2
				class="break-words text-lg font-semibold"
				:class="task.done ? 'text-muted line-through' : ''"
			>
				{{ task.title }}
			</h2>
			<p class="text-sm text-muted">
				{{ task.done ? 'Completed. ' : '' }}You can view this task, not change it.
			</p>
		</div>
		<TaskNotes
			:model-value="task.description ?? ''"
			:may-write="false"
			:classic="classic"
		/>
		<!-- What else of the task is shown as it is, with nothing to change it: its subtasks. -->
		<slot />
		<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
			<template
				v-for="fact in facts"
				:key="fact.name"
			>
				<dt class="text-sm font-medium">
					{{ fact.name }}
				</dt>
				<dd
					class="min-w-0 break-words"
					:data-fact="fact.name"
				>
					{{ fact.says }}
				</dd>
			</template>
		</dl>
		<RemindersField
			:reminders="task.reminders ?? []"
			:zone="zone"
			:today="today"
			:dated="dated"
			:may-write="false"
		/>
	</div>
</template>

<script setup lang="ts">
import RemindersField from '@/components/tasks/panel/RemindersField.vue'
import TaskNotes from '@/components/tasks/panel/TaskNotes.vue'
import type {Anchor} from '@/tasks/edit'
import type {Day} from '@/tasks/days'
import type {Task} from '@/tasks/task'

/**
 * A task as someone who may only view it sees it in its panel: its title,
 * its notes, and the rest of it in words. There is nothing here to change
 * it with.
 */
defineProps<{
	task: Task
	/** The rest of the task, said: only what it has. */
	facts: {name: string, says: string}[]
	/** The task's address in the classic app. */
	classic: string
	/** The person's time zone: reminders are said in it. */
	zone: string
	today: Day
	/** The dates the task has, which a reminder can count from. */
	dated: Anchor[]
}>()
</script>
