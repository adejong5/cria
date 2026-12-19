<template>
	<!-- Nothing at all for a task that has neither, where nothing can be added. -->
	<section
		v-if="parents.length || subtasks.length || mayWrite"
		class="flex flex-col gap-2"
		:aria-labelledby="subtasks.length || mayWrite ? uid + '-heading' : undefined"
		:aria-label="subtasks.length || mayWrite ? undefined : 'Subtask of'"
		data-subtasks
	>
		<!-- What the task is under itself. Usually one; the classic app allows several. -->
		<p
			v-for="parent in parents"
			:key="parent.id"
			class="flex flex-wrap items-center gap-x-2 text-sm"
			:data-under="parent.id"
		>
			<span class="text-muted">Subtask of</span>
			<RouterLink
				:to="{name: 'task', params: {id: parent.id}}"
				class="min-w-0 break-words text-primary-text underline"
				:class="parent.done ? 'line-through' : ''"
			>
				{{ parent.title }}
			</RouterLink>
			<CButton
				v-if="mayWrite"
				look="plain"
				:aria-label="`Take this task out from under ${parent.title}`"
				data-leave
				@click="emit('leave', parent)"
			>
				Take out
			</CButton>
		</p>

		<template v-if="subtasks.length || mayWrite">
			<h3
				:id="uid + '-heading'"
				class="text-sm font-medium"
			>
				Subtasks
				<span
					v-if="subtasks.length"
					class="font-normal text-muted"
				>{{ subtasks.filter(each => each.done).length }} of {{ subtasks.length }} done</span>
			</h3>
			<ul
				v-if="subtasks.length"
				class="flex flex-col"
			>
				<li
					v-for="each in subtasks"
					:key="each.id"
					class="flex items-start border-b border-border"
					:data-subtask="each.id"
				>
					<TaskCheckbox
						:model-value="Boolean(each.done)"
						:label="`Done: ${each.title}`"
						:priority="levelOf(each.priority)"
						:disabled="!changeable(each)"
						@update:model-value="emit('check', each, $event)"
					/>
					<div class="flex min-w-0 flex-1 flex-col py-2.5">
						<RouterLink
							:to="{name: 'task', params: {id: each.id}}"
							class="break-words hover:underline"
							:class="each.done ? 'text-muted line-through' : ''"
						>
							{{ each.title }}
						</RouterLink>
						<!-- Each is its own task, and can be in another list than this one. -->
						<span
							v-if="each.project_id !== task.project_id && listName(each.project_id)"
							class="text-sm text-muted"
						>{{ listName(each.project_id) }}</span>
					</div>
					<button
						v-if="changeable(each)"
						type="button"
						class="inline-flex size-tap shrink-0 items-center justify-center rounded-card text-muted hover:text-text focus-visible:outline-2 focus-visible:outline-primary-text"
						:aria-label="`Take ${each.title} out: it stays a task, and is no longer a subtask`"
						data-out
						@click="emit('out', each)"
					>
						<CloseIcon class="size-3.5" />
					</button>
				</li>
			</ul>
			<form
				v-if="mayWrite"
				class="flex items-center gap-2"
				data-add-subtask
				@submit.prevent="add"
			>
				<input
					v-model="title"
					type="text"
					class="min-h-tap min-w-0 flex-1 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
					placeholder="Add a subtask"
					aria-label="Add a subtask"
					maxlength="250"
					enterkeyhint="done"
					@keydown.enter="onEnter"
				>
				<CButton
					type="submit"
					:disabled="!title.trim() || adding"
				>
					Add
				</CButton>
			</form>
		</template>
	</section>
</template>

<script setup lang="ts">
import {computed, ref, useId} from 'vue'
import {RouterLink} from 'vue-router'
import CButton from '@/components/ui/CButton.vue'
import CloseIcon from '@/components/ui/CloseIcon.vue'
import TaskCheckbox from '@/components/ui/TaskCheckbox.vue'
import {composing} from '@/keys'
import {parentsOf, subtasksOf} from '@/tasks/nest'
import {levelOf, type Task} from '@/tasks/task'

/**
 * The tasks under a task, in its panel, and what the task is under
 * itself. Each subtask is a task of its own: checked off here, opened by
 * its title, and taken out again without being deleted. A new one is
 * made in the task's own list.
 */
const props = defineProps<{
	task: Task
	/** Whether the person may change this task: add subtasks, take it out from under a parent. */
	mayWrite: boolean
	/** Whether the person may change a subtask: check it off, take it out. Each is in a list of its own. */
	mayChange?: (subtask: Task) => boolean
	/** The name of a list, for a subtask that is in another than its parent; empty when it isn't known. */
	listName: (list: number | undefined) => string
	/** Makes a subtask, for whoever may. Says whether it was made: what was typed is kept until then. */
	make?: (title: string) => Promise<boolean>
}>()

const emit = defineEmits<{
	check: [subtask: Task, done: boolean]
	/** A subtask is taken out from under this task. */
	out: [subtask: Task]
	/** This task is taken out from under a parent. */
	leave: [parent: Task]
}>()

const uid = useId()
const parents = computed(() => parentsOf(props.task))
const subtasks = computed(() => subtasksOf(props.task))

const changeable = (subtask: Task) => props.mayWrite && (props.mayChange?.(subtask) ?? true)

const title = ref('')
const adding = ref(false)

async function add(): Promise<void> {
	const wanted = title.value.trim()
	if (!wanted || adding.value) {
		return
	}
	adding.value = true
	try {
		if (await props.make?.(wanted)) {
			// Ready for the next one.
			title.value = ''
		}
	} finally {
		adding.value = false
	}
}

function onEnter(event: KeyboardEvent): void {
	// Enter that ends a word being composed is not yet the task.
	if (composing(event)) {
		event.preventDefault()
	}
}
</script>
