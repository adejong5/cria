<template>
	<li
		class="flex items-start border-b border-border"
		:data-task="row.task.id"
	>
		<button
			v-if="movable"
			type="button"
			data-handle
			class="mt-0 inline-flex h-tap w-6 shrink-0 cursor-grab items-center justify-center rounded-card text-muted hover:text-text focus-visible:outline-2 focus-visible:outline-primary-text"
			:aria-label="`Move ${title}: the up and down arrow keys move it`"
			@keydown.up.prevent="emit('move', -1)"
			@keydown.down.prevent="emit('move', 1)"
		>
			<svg
				viewBox="0 0 16 16"
				class="size-4"
				fill="currentColor"
				aria-hidden="true"
			>
				<path d="M5 3.5a1.25 1.25 0 1 1 0 .01zm6 0a1.25 1.25 0 1 1 0 .01zM5 8a1.25 1.25 0 1 1 0 .01zm6 0a1.25 1.25 0 1 1 0 .01zm-6 4.5a1.25 1.25 0 1 1 0 .01zm6 0a1.25 1.25 0 1 1 0 .01z" />
			</svg>
		</button>
		<TaskCheckbox
			:model-value="Boolean(row.task.done)"
			:label="`Done: ${title}`"
			:priority="row.level"
			:disabled="!mayCheck"
			@update:model-value="emit('check', $event)"
		/>
		<div class="flex min-w-0 flex-1 flex-col gap-0.5 py-2.5">
			<!-- Opens the task's panel, beside the list. -->
			<RouterLink
				:to="{name: 'task', params: {id: row.task.id}}"
				class="break-words hover:underline"
				:class="row.task.done ? 'text-muted line-through' : ''"
				draggable="false"
			>
				{{ title }}
			</RouterLink>
			<div
				v-if="hasDetails"
				class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-sm text-muted"
			>
				<span
					v-if="dueText"
					data-due
					:class="late ? 'font-medium text-danger' : ''"
				>{{ dueText }}</span>
				<span
					v-if="listName"
					data-list
				>{{ listName }}</span>
				<span
					v-for="mark in marks"
					:key="mark.id"
					class="inline-flex items-center gap-1"
					:class="mark.warns ? 'text-danger' : ''"
					role="img"
					:aria-label="mark.label"
					:data-warns="mark.warns ? '' : undefined"
					:data-mark="mark.id"
				>
					<svg
						viewBox="0 0 16 16"
						class="size-3.5"
						fill="none"
						stroke="currentColor"
						stroke-width="1.5"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
					>
						<path :d="mark.icon" />
					</svg>
					<span
						v-if="mark.text"
						aria-hidden="true"
					>{{ mark.text }}</span>
				</span>
				<span
					v-for="label in row.task.labels ?? []"
					:key="label.id"
					data-label
					class="inline-flex items-center gap-1"
				>
					<span
						class="size-2 shrink-0 rounded-full bg-border-strong"
						:style="cssColour(label.hex_color) ? {background: cssColour(label.hex_color)} : undefined"
						aria-hidden="true"
					/>
					{{ label.title }}
				</span>
				<span
					v-if="people.length"
					class="inline-flex items-center gap-1"
					role="img"
					:aria-label="`Assigned to ${people.map(person => person.name).join(', ')}`"
					data-people
				>
					<span
						v-for="person in people.slice(0, 3)"
						:key="person.id"
						class="inline-flex size-5 items-center justify-center rounded-full bg-primary-soft text-xs font-medium text-primary-text"
						aria-hidden="true"
					>{{ person.name.slice(0, 1).toUpperCase() }}</span>
					<span
						v-if="people.length > 3"
						aria-hidden="true"
					>+{{ people.length - 3 }}</span>
				</span>
			</div>
		</div>
	</li>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {RouterLink} from 'vue-router'
import TaskCheckbox from '@/components/ui/TaskCheckbox.vue'
import {cssColour} from '@/lists/colours'
import {dayLabel} from '@/tasks/days'
import {useClock} from '@/tasks/now'
import type {Row} from '@/tasks/rows'
import {isOverdue} from '@/tasks/task'

/**
 * One task in a list: its checkbox, in the colour of its priority, its
 * title, and under it when it is due, where it is, and what it has. A due
 * date has a time only when the task has one.
 */
const props = withDefaults(defineProps<{
	row: Row
	today: string
	/** The name of the task's list, where tasks of several lists are shown together. */
	listName?: string
	/** `time`: the row is under its day's heading, and says only the time. */
	due?: 'full' | 'time'
	mayCheck?: boolean
	/** Whether the row has a handle to move it by. */
	movable?: boolean
}>(), {
	listName: '',
	due: 'full',
	mayCheck: true,
})
const emit = defineEmits<{check: [done: boolean], move: [step: -1 | 1]}>()

const title = computed(() => props.row.task.title ?? '')

// The one thing a row has from the clock: a task with a time is late from that minute on.
const now = useClock()
const late = computed(() => props.row.due !== null && !props.row.task.done && isOverdue(props.row.due, props.today, now.value))

const dueText = computed(() => {
	const due = props.row.due
	if (!due) {
		return ''
	}
	if (props.due === 'time') {
		return due.time ?? ''
	}
	return due.time ? `${dayLabel(due.day, props.today)} ${due.time}` : dayLabel(due.day, props.today)
})

interface Mark {
	id: string
	/** What it says to a screen reader. */
	label: string
	icon: string
	/** A count beside the icon. */
	text: string
	/** Something about it needs the person. */
	warns?: boolean
}

function count(many: number, one: string, more: string): string {
	return `${many} ${many === 1 ? one : more}`
}

const marks = computed(() => {
	const has = props.row.marks
	const all: Mark[] = []
	if (has.repeats) {
		// A rule that gives no next date is said where the repeat is: the task's panel says what to do.
		all.push({id: 'repeats', label: has.stalled ? 'Repeats, but its rule gives no next date' : 'Repeats', warns: has.stalled, icon: 'M3 7V6a2 2 0 0 1 2-2h7m0 0L10 2m2 2l-2 2m3 3v1a2 2 0 0 1-2 2H4m0 0l2 2m-2-2l2-2', text: ''})
	}
	if (has.subtasks) {
		all.push({id: 'subtasks', label: `${has.subtasks.done} of ${count(has.subtasks.all, 'subtask', 'subtasks')} done`, icon: 'M3 3v6a2 2 0 0 0 2 2h3m3-2.5l1.5 1.5L15 8', text: `${has.subtasks.done}/${has.subtasks.all}`})
	}
	if (has.notes) {
		all.push({id: 'notes', label: 'Has notes', icon: 'M3 4h10M3 8h10M3 12h6', text: ''})
	}
	if (has.comments > 0) {
		all.push({id: 'comments', label: count(has.comments, 'comment', 'comments'), icon: 'M3 3.5h10v7H7l-3 2.5v-2.5H3z', text: String(has.comments)})
	}
	if (has.attachments > 0) {
		all.push({id: 'attachments', label: count(has.attachments, 'attachment', 'attachments'), icon: 'M11 5.5l-4.5 4.5a1.5 1.5 0 0 0 2 2L13 7.5a3 3 0 0 0-4.2-4.2L4 8', text: String(has.attachments)})
	}
	return all
})

const people = computed(() => (props.row.task.assignees ?? [])
	.map((person, index) => ({id: person.id ?? -index, name: person.name || person.username || ''}))
	.filter(person => person.name))

const hasDetails = computed(() => Boolean(dueText.value || props.listName || marks.value.length || props.row.task.labels?.length || people.value.length))
</script>
