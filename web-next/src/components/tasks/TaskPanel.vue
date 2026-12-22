<template>
	<aside
		ref="panel"
		role="dialog"
		aria-label="Task"
		tabindex="-1"
		data-task-panel
		:class="PANEL_FRAME"
		@keydown.esc="onEscape"
		@dragenter="onDragOver"
		@dragover="onDragOver"
		@dragleave="onDragLeave"
		@drop="onDrop"
		@paste="onPaste"
	>
		<header class="flex shrink-0 items-center gap-2 border-b border-border px-2 py-1">
			<button
				type="button"
				class="inline-flex size-tap cursor-pointer items-center justify-center rounded-control text-muted hover:bg-surface-alt"
				aria-label="Close the task"
				data-close
				@click="emit('close')"
			>
				<CloseIcon class="size-4" />
			</button>
			<span class="min-w-0 flex-1 truncate text-sm text-muted">{{ listName }}</span>
			<CMenu
				v-if="task && mayWrite"
				label="More for this task"
				:items="actions"
				align="end"
				@choose="act"
			/>
		</header>

		<div class="min-h-0 flex-1 overflow-y-auto px-4 py-4">
			<p
				v-if="one.isPending.value"
				class="text-muted"
				role="status"
			>
				Loading…
			</p>
			<div
				v-else-if="!task"
				class="flex flex-col items-start gap-3"
			>
				<p
					class="text-danger"
					role="alert"
				>
					{{ sayProblem(one.error.value, 'The task couldn\'t be loaded.') }}
				</p>
				<CButton
					v-if="!refused"
					@click="one.refetch()"
				>
					Try again
				</CButton>
			</div>

			<!-- A task the person may change: every field saves by itself. -->
			<div
				v-else-if="mayWrite"
				class="flex flex-col gap-5"
			>
				<div class="-ml-2 flex items-start gap-1">
					<TaskCheckbox
						:model-value="Boolean(task.done)"
						:label="`Done: ${task.title ?? ''}`"
						:priority="level"
						@update:model-value="check"
					/>
					<textarea
						ref="titleField"
						v-model="title"
						rows="1"
						aria-label="Title"
						class="field-sizing-content min-h-tap min-w-0 flex-1 resize-none rounded-control border border-transparent bg-transparent px-2 py-2 text-lg font-semibold text-text hover:border-border focus:border-border-strong"
						:class="task.done ? 'text-muted line-through' : ''"
						@blur="saveTitle"
						@keydown.enter="onTitleEnter"
					/>
				</div>

				<TaskNotes
					:model-value="task.description ?? ''"
					may-write
					:classic="classic"
					@save="save(() => changes.set(id, {description: $event}))"
					@lost="notesLost"
				/>

				<SubtasksField
					:task="task"
					may-write
					:may-change="mayChange"
					:list-name="listNameOf"
					:make="addSubtask"
					@check="checkSubtask"
					@out="takeOut($event, task)"
					@leave="takeOut(task, $event)"
				/>

				<div class="flex flex-col gap-1">
					<WhenField
						label="Due"
						:model-value="due"
						timed
						:hint="dueHint"
						@update:model-value="setDue"
					/>
					<EventLine
						:id="id"
						:timed="hasTime"
						:changed="task.updated"
					/>
					<!-- Not for a task that takes longer than a time is found for: taking a shorter one would cut it short. -->
					<FindTime
						v-if="(length ?? 0) <= MAX_MINUTES"
						:task="id"
						:zone="zone"
						:here="mine"
						:today="today"
						:minutes="length"
						@take="setStretch"
					/>
				</div>

				<RepeatField
					v-bind="repeat"
					:stalled="stalled"
					@save="setRepeat"
				/>

				<div class="grid grid-cols-2 gap-3">
					<div class="flex min-w-0 flex-col gap-1">
						<label
							:for="uid + '-list'"
							class="text-sm font-medium"
						>List</label>
						<select
							:id="uid + '-list'"
							class="min-h-tap min-w-0 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
							:value="task.project_id"
							data-field="list"
							@change="move(Number(($event.target as HTMLSelectElement).value))"
						>
							<option
								v-for="option in listOptions"
								:key="option.id"
								:value="option.id"
							>
								{{ option.label }}
							</option>
						</select>
					</div>
					<div class="flex min-w-0 flex-col gap-1">
						<label
							:for="uid + '-priority'"
							class="text-sm font-medium"
						>Priority</label>
						<select
							:id="uid + '-priority'"
							class="min-h-tap min-w-0 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
							:value="level"
							data-field="priority"
							@change="save(() => changes.set(id, {priority: priorityOf(Number(($event.target as HTMLSelectElement).value) as Level)}))"
						>
							<option
								v-for="option in levels"
								:key="option.level"
								:value="option.level"
							>
								{{ option.label }}
							</option>
						</select>
					</div>
				</div>

				<DepartmentField
					v-if="task.project_id !== undefined"
					:task="id"
					:list="task.project_id"
				/>

				<PickMany
					label="Labels"
					add="Add a label"
					change="Change the labels"
					none="There are no labels yet. Type a name to make one."
					:options="labelOptions"
					:chosen="labelIds"
					:others="ownLabels"
					creates
					:loading="labelsWanted && labels.isPending.value"
					:problem="labels.isError.value ? 'The labels couldn\'t be loaded.' : ''"
					data-field="labels"
					@opened="labelsWanted = true"
					@toggle="toggleLabel"
					@create="save(() => changes.newLabel(id, $event), 'The label couldn\'t be made.')"
				/>

				<PickMany
					label="Assigned to"
					add="Assign it"
					change="Change who has it"
					none="Nobody else can see this list."
					:options="peopleOptions"
					:chosen="peopleIds"
					:others="ownPeople"
					:loading="peopleWanted && people.isPending.value"
					:problem="people.isError.value ? 'The people couldn\'t be loaded.' : ''"
					data-field="people"
					@opened="peopleWanted = true"
					@toggle="togglePerson"
				/>

				<RemindersField
					:reminders="task.reminders ?? []"
					:zone="mine"
					:today="today"
					:dated="dated"
					may-write
					@save="save(() => changes.set(id, {reminders: $event}))"
				/>

				<details
					data-more
					@toggle="more = ($event.target as HTMLDetailsElement).open"
				>
					<summary class="inline-flex min-h-9 cursor-pointer list-none items-center rounded-control px-2 text-sm text-primary-text hover:bg-primary-soft [&::-webkit-details-marker]:hidden">
						Start, end and time zone
					</summary>
					<!-- Made when it is folded out: the time zones alone are some four hundred choices. -->
					<div
						v-if="more"
						class="mt-2 flex flex-col gap-4"
					>
						<WhenField
							label="Starts"
							:model-value="start"
							:timed="hasTime"
							@update:model-value="setOther('start_date', $event)"
						/>
						<WhenField
							label="Ends"
							:model-value="end"
							:timed="hasTime"
							:hint="hasTime ? 'With a time, the task\'s calendar event lasts until then.' : ''"
							@update:model-value="setOther('end_date', $event)"
						/>
						<div class="flex flex-col gap-1">
							<label
								:for="uid + '-zone'"
								class="text-sm font-medium"
							>Time zone</label>
							<select
								:id="uid + '-zone'"
								class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text disabled:opacity-60"
								:value="zone"
								:disabled="!due.day"
								data-field="zone"
								@change="setZone(($event.target as HTMLSelectElement).value)"
							>
								<option
									v-for="each in zones"
									:key="each"
									:value="each"
								>
									{{ each.replaceAll('_', ' ') }}
								</option>
							</select>
							<p class="text-sm text-muted">
								{{ due.day ? 'The task\'s dates are meant there: 9:00 stays 9:00 there, wherever it is read.' : 'A task has a time zone once it has a due date.' }}
							</p>
						</div>
					</div>
				</details>

				<AttachmentsField
					ref="attachments"
					class="border-t border-border pt-4"
					:task="id"
					may-write
					:dropping="dropping"
				/>

				<CommentsField
					class="border-t border-border pt-4"
					:task="id"
					may-write
					:me="user?.id"
					:people="mentionable"
					:people-ready="people.data.value !== undefined || people.isError.value"
					:zone="mine"
					:today="today"
					:classic="classic"
					@people="peopleWanted = true"
				/>

				<p
					v-if="created"
					class="border-t border-border pt-3 text-sm text-muted"
				>
					{{ created }}
				</p>
			</div>

			<TaskFacts
				v-else
				:task="task"
				:facts="facts"
				:classic="classic"
				:zone="mine"
				:today="today"
				:dated="dated"
			>
				<SubtasksField
					:task="task"
					:may-write="false"
					:list-name="listNameOf"
				/>
				<!-- Someone who can only read the task sees its files and reads its comments too. -->
				<AttachmentsField
					:task="id"
					:may-write="false"
				/>
				<CommentsField
					:task="id"
					:may-write="false"
					:me="user?.id"
					:people="NO_ONE"
					people-ready
					:zone="mine"
					:today="today"
					:classic="classic"
				/>
			</TaskFacts>
		</div>
	</aside>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, watch} from 'vue'
import {useRouter} from 'vue-router'
import {useSession} from '@/auth/session'
import {ApiProblem, sayProblem} from '@/client/problem'
import {MAX_MINUTES} from '@/client/queries/ai'
import {isKnownLabel, useLabels} from '@/client/queries/labels'
import {CAN_WRITE, mayChangeTasks, takesTasks, useLists} from '@/client/queries/lists'
import {useListPeople} from '@/client/queries/people'
import {NotUnder, useSubtasks} from '@/client/queries/subtasks'
import {useChangeTask, useTask} from '@/client/queries/task'
import AttachmentsField from '@/components/tasks/panel/AttachmentsField.vue'
import DepartmentField from '@/components/tasks/panel/DepartmentField.vue'
import CommentsField from '@/components/tasks/panel/CommentsField.vue'
import EventLine from '@/components/tasks/panel/EventLine.vue'
import TaskFacts from '@/components/tasks/panel/TaskFacts.vue'
import TaskNotes from '@/components/tasks/panel/TaskNotes.vue'
import {useTaskDates} from '@/components/tasks/panel/dates'
import {PANEL_FRAME} from '@/components/tasks/panelFrame'
import PickMany, {type Option} from '@/components/tasks/panel/PickMany.vue'
import RemindersField from '@/components/tasks/panel/RemindersField.vue'
import RepeatField from '@/components/tasks/panel/RepeatField.vue'
import SubtasksField from '@/components/tasks/panel/SubtasksField.vue'
import FindTime from '@/components/tasks/panel/FindTime.vue'
import WhenField from '@/components/tasks/panel/WhenField.vue'
import CButton from '@/components/ui/CButton.vue'
import CloseIcon from '@/components/ui/CloseIcon.vue'
import CMenu from '@/components/ui/CMenu.vue'
import TaskCheckbox from '@/components/ui/TaskCheckbox.vue'
import {useToasts} from '@/components/ui/toasts'
import {composing} from '@/keys'
import {cssColour} from '@/lists/colours'
import {CLASSIC_PREFIX} from '@/router/classic'
import {useChecking} from '@/tasks/checking'
import {dateLabel, dayIn, dayLabel, timeIn} from '@/tasks/days'
import {dateOf, levels, priorityOf, type When} from '@/tasks/edit'
import {useNow} from '@/tasks/now'
import {sayRepeat} from '@/tasks/repeat'
import {rowsFrom} from '@/tasks/rows'
import {instantOf, isStalled, type Level, levelOf, STALLED, type Task} from '@/tasks/task'

/**
 * Everything about one task: beside the list on a wide screen, over the
 * whole screen on a phone. Each field saves by itself, as soon as it is
 * changed, and sends only itself: what someone else changed about the
 * task meanwhile stays.
 *
 * Not a dialog that holds the keyboard: the list beside it can still be
 * used, and a toast's Undo reached.
 */
const props = defineProps<{id: number}>()
const emit = defineEmits<{close: []}>()

const uid = useId()
const router = useRouter()
const toasts = useToasts()
const {user} = useSession()
const {zone: mine, today} = useNow()
const changes = useChangeTask()
const checking = useChecking()

const one = useTask(() => props.id)
/** The server said no, or that there is no such task: asking again won't change that. */
const refused = computed(() => one.error.value instanceof ApiProblem && one.error.value.status < 500)
// What was held of a task that the server now refuses (it was deleted, or
// the list isn't shared any more) isn't shown: what the server says is.
const task = computed(() => refused.value ? undefined : one.data.value?.task)
const schedule = computed(() => one.data.value?.schedule)
const mayWrite = computed(() => (one.data.value?.may ?? 0) >= CAN_WRITE)

const classic = computed(() => `${CLASSIC_PREFIX}/tasks/${props.id}`)
const level = computed(() => levelOf(task.value?.priority))

/** Says what went wrong with a change. What was shown ahead of it is put back when the task is asked for again. */
async function save(change: () => Promise<unknown>, failed = 'That couldn\'t be saved.'): Promise<void> {
	try {
		await change()
	} catch (error) {
		toasts.show(sayProblem(error, failed), {problem: true})
	}
}

/**
 * Notes written here weren't saved: they were changed elsewhere meanwhile
 * into something this editor can't hold. Theirs are kept; what was
 * written is offered to be taken along.
 */
function notesLost(html: string): void {
	const text = new DOMParser().parseFromString(html, 'text/html').body.textContent ?? ''
	toasts.show('The notes were changed elsewhere, so what you wrote wasn\'t saved.', {
		problem: true,
		action: {label: 'Copy what I wrote', run: () => void navigator.clipboard?.writeText(text)},
	})
}

// The title is written here and saved when the keyboard leaves it.
const title = ref('')
const titleField = useTemplateRef<HTMLTextAreaElement>('titleField')
/** The title the field was given: only text that differs from it was written here. */
let given = ''
/** The task was deleted from here: nothing more is saved to it. */
let gone = false

// The task's title, wherever it comes from: in the tab, and in the field
// unless that is being written in.
watch(() => task.value?.title, now => {
	if (now) {
		document.title = `${now} · Cria`
	}
	if (document.activeElement !== titleField.value) {
		given = now ?? ''
		title.value = given
	}
}, {immediate: true})

function saveTitle(): void {
	const held = task.value
	if (!held || gone || !mayWrite.value) {
		return
	}
	const text = title.value.replace(/\s+/g, ' ').trim()
	// Nothing was written (or it was emptied: a task has a title): the field
	// shows the title as it is now, which someone else may have changed while
	// the keyboard was in it. That change is not undone.
	if (!text || text === given) {
		given = held.title ?? ''
		title.value = given
		return
	}
	given = text
	title.value = text
	if (text !== held.title) {
		void save(() => changes.set(props.id, {title: text}))
	}
}

const row = computed(() => task.value && schedule.value
	? rowsFrom([{tasks: [task.value], schedules: [{...schedule.value, task_id: props.id}]}], mine.value)[0]
	: undefined)

function check(done: boolean): void {
	if (row.value) {
		void checking.set(row.value, done)
	}
}

// Its subtasks. Each is a task of its own, with a row and a panel like any other.

const subtasks = useSubtasks()

/** Makes a subtask in this task's list. Says whether it was made. */
async function addSubtask(title: string): Promise<boolean> {
	if (!task.value) {
		return false
	}
	try {
		await subtasks.add(task.value, title)
		return true
	} catch (error) {
		// Made, but not under this task: it is in the list, and isn't made again.
		const made = error instanceof NotUnder
		toasts.show(made ? error.message : sayProblem(error, 'The subtask couldn\'t be added.'), {problem: true})
		return made
	}
}

/** Takes a subtask out from under its parent: either is this task. */
function takeOut(subtask: Task, parent: Task): void {
	void save(() => subtasks.put(subtask, null, [parent]), `${subtask.title} couldn't be taken out.`)
}

/**
 * Whether the person may change a subtask: check it off, take it out.
 * Each is a task of its own, in a list of its own, and both are changes
 * to the subtask. In this task's list it is as with this task.
 */
function mayChange(subtask: Task): boolean {
	if (subtask.project_id === task.value?.project_id) {
		return mayWrite.value
	}
	// The same answer as its row has in Today and Upcoming.
	return mayChangeTasks(lists.data.value?.find(each => each.id === subtask.project_id))
}

function checkSubtask(subtask: Task, done: boolean): void {
	// With its schedule where a list has loaded that: a repeating subtask
	// then says its next date. Without, it says only that it repeats.
	const schedule = subtasks.scheduleOf(subtask.id)
	const [its] = rowsFrom([{tasks: [subtask], schedules: schedule ? [{...schedule, task_id: subtask.id}] : []}], mine.value)
	if (its) {
		void checking.set(its, done)
	}
}

// Its dates, in the task's own time zone.

const {zone, hasTime, due, start, end, length, dated, setDue, setStretch, setOther, setZone, zones, dueHint} = useTaskDates(task, schedule, mine, today,
	(fields, timing) => void save(() => changes.set(props.id, fields, timing)))
/** Whether "Start, end and time zone" is folded out. */
const more = ref(false)

/**
 * Sets how the task repeats. A rule replaces a repeat from the classic
 * app by being saved (the server takes the classic one away); "doesn't
 * repeat" has no rule to save, and takes the classic one away itself.
 */
function setRepeat(to: {rrule: string, repeat_from: 'due' | 'completion'}): void {
	const {classic: classicRepeat, rrule} = repeat.value
	const stops = to.rrule === '' && (classicRepeat.after > 0 || classicRepeat.mode !== 0)
	// The rule is made for the day the task is due in the zone the panel
	// shows it in. A schedule that has no zone yet gets that one with the
	// rule: the server would read the rule in its own otherwise.
	const zoned = schedule.value?.timezone === zone.value ? {} : {has_time: hasTime.value, timezone: zone.value}
	const timing = to.rrule === '' && rrule === '' ? undefined : {...to, ...zoned}
	// "Doesn't repeat", of a task that doesn't: nothing to save.
	if (!stops && !timing) {
		return
	}
	void save(
		() => changes.set(props.id, stops ? {repeat_after: 0, repeat_mode: 0} : {}, timing),
		'The repeat couldn\'t be saved.',
	)
}

const stalled = computed(() => isStalled(schedule.value))

/** How the task repeats, as the repeat field and the sentence about it take it. */
const repeat = computed(() => ({
	rrule: schedule.value?.rrule ?? '',
	from: schedule.value?.repeat_from === 'completion' ? 'completion' as const : 'due' as const,
	classic: {after: task.value?.repeat_after ?? 0, mode: task.value?.repeat_mode ?? 0},
	due: due.value.day,
	zone: zone.value,
	today: today.value,
}))

// The list. Moving a task is choosing another.
const lists = useLists()
const inbox = computed(() => user.value?.settings?.default_project_id)
const nameOf = (list: {id: number, title?: string}) => list.id === inbox.value ? 'Inbox' : list.title ?? ''
/** The name of a list: this task's, or that of a subtask in another. Empty while the lists aren't loaded. */
function listNameOf(list: number | undefined): string {
	const found = lists.data.value?.find(each => each.id === list)
	return found ? nameOf(found) : ''
}
const listName = computed(() => listNameOf(task.value?.project_id))
const listOptions = computed(() => {
	const at = task.value?.project_id
	const all = (lists.data.value ?? []).filter(list => takesTasks(list) || list.id === at).map(list => ({id: list.id, label: nameOf(list)}))
	// A list that isn't among the person's (archived, say) is still where the task is.
	return at === undefined || all.some(option => option.id === at) ? all : [{id: at, label: 'The list it is in'}, ...all]
})

function move(to: number): void {
	if (to !== task.value?.project_id) {
		void save(() => changes.set(props.id, {project_id: to}), 'The task couldn\'t be moved.')
	}
}

// Labels and people: asked for once their choices are folded out.
const labelsWanted = ref(false)
const labels = useLabels(labelsWanted)
const asOption = (label: {id?: number, title?: string, hex_color?: string}): Option => ({id: label.id ?? 0, label: label.title ?? '', colour: cssColour(label.hex_color)})
const labelOptions = computed(() => (labels.data.value ?? []).map(asOption))
const ownLabels = computed(() => (task.value?.labels ?? []).map(asOption))
const labelIds = computed(() => ownLabels.value.map(label => label.id))

function toggleLabel(label: number, on: boolean): void {
	const which = labels.data.value?.find(each => each.id === label) ?? task.value?.labels?.find(each => each.id === label)
	if (which && isKnownLabel(which)) {
		void save(() => changes.label(props.id, which, on))
	}
}

const peopleWanted = ref(false)
const people = useListPeople(() => task.value?.project_id, peopleWanted)
const asPerson = (person: {id?: number, name?: string, username?: string}): Option => ({id: person.id ?? 0, label: person.name ? `${person.name} (${person.username ?? ''})` : person.username ?? ''})
const peopleOptions = computed(() => (people.data.value ?? []).map(asPerson))
/** For someone who can only read: no one to mention. One list, so the comments aren't given another each time. */
const NO_ONE: readonly {username: string}[] = []
/** The people a comment can mention: those who can see the task's list, by their username. */
const mentionable = computed(() => (people.data.value ?? []).flatMap(person => person.username ? [{username: person.username, name: person.name}] : []))
const ownPeople = computed(() => (task.value?.assignees ?? []).map(asPerson))
const peopleIds = computed(() => ownPeople.value.map(person => person.id))

function togglePerson(person: number, on: boolean): void {
	const who = people.data.value?.find(each => each.id === person) ?? task.value?.assignees?.find(each => each.id === person)
	if (who?.id !== undefined) {
		void save(() => changes.person(props.id, {...who, id: who.id!}, on))
	}
}

const created = computed(() => {
	const at = instantOf(task.value?.created)
	if (!at) {
		return ''
	}
	const by = task.value?.created_by
	const who = by?.name || by?.username
	return `Made ${dateLabel(dayIn(at, mine.value), today.value)}${who ? ` by ${who}` : ''}.`
})

/** A task that can only be read, in words. */
const facts = computed(() => {
	const held = task.value
	if (!held) {
		return []
	}
	const say = (when: When) => {
		if (!when.day) {
			return ''
		}
		const instant = instantOf(dateOf(when, zone.value))
		return when.minutes !== null && instant ? `${dayLabel(when.day, today.value)} ${timeIn(instant, zone.value)}` : dayLabel(when.day, today.value)
	}
	return [
		{name: 'Due', says: [say(due.value), dueHint.value].filter(Boolean).join(' · ')},
		{name: 'Repeats', says: [sayRepeat(repeat.value), stalled.value ? STALLED : ''].filter(Boolean).join(' · ')},
		{name: 'List', says: listName.value},
		{name: 'Priority', says: level.value === 4 ? '' : levels.find(each => each.level === level.value)!.label},
		{name: 'Labels', says: ownLabels.value.map(label => label.label).join(', ')},
		{name: 'Assigned to', says: ownPeople.value.map(person => person.label).join(', ')},
		{name: 'Starts', says: say(start.value)},
		{name: 'Ends', says: say(end.value)},
	].filter(fact => fact.says !== '')
})

const actions = [
	{id: 'duplicate', label: 'Duplicate'},
	{id: 'delete', label: 'Delete', danger: true},
] as const

async function act(what: 'duplicate' | 'delete'): Promise<void> {
	if (what === 'duplicate') {
		try {
			const copy = await changes.duplicate(props.id)
			toasts.show('Task duplicated', copy ? {action: {label: 'Open', run: () => void router.push({name: 'task', params: {id: copy.id}})}} : {})
		} catch (error) {
			toasts.show(sayProblem(error, 'The task couldn\'t be duplicated.'), {problem: true})
		}
		return
	}
	const id = props.id
	gone = true
	try {
		await changes.remove(id)
	} catch (error) {
		gone = false
		toasts.show(sayProblem(error, 'The task couldn\'t be deleted.'), {problem: true})
		return
	}
	toasts.show('Task deleted', {
		action: {
			label: 'Undo',
			run: () => {
				changes.restore(id).catch((error: unknown) => toasts.show(sayProblem(error, 'The task couldn\'t be brought back.'), {problem: true}))
			},
		},
	})
	emit('close')
}

// Escape closes the panel, unless something inside it took the key (a menu).
// Enter ends the title: it is saved as the keyboard leaves it.
function onTitleEnter(event: KeyboardEvent): void {
	// Not the Enter that takes what an input method offers: the title is still being written.
	if (composing(event)) {
		return
	}
	event.preventDefault()
	titleField.value?.blur()
}

function onEscape(event: KeyboardEvent): void {
	// An Escape that drops what an input method offers doesn't close the task.
	if (!event.defaultPrevented && !composing(event)) {
		emit('close')
	}
}

// Files dropped anywhere on the task, or pasted into it, are added to
// it. Only where they are taken (by someone who may change the task, on
// a server that has attachments): anywhere else the browser does what it
// does with them, and none is lost without a word.

const attachments = useTemplateRef<InstanceType<typeof AttachmentsField>>('attachments')
const dropping = ref(false)
const takesFiles = () => attachments.value?.takes === true
const carriesFiles = (event: DragEvent) => takesFiles() && Boolean(event.dataTransfer?.types.includes('Files'))

function onDragOver(event: DragEvent): void {
	if (carriesFiles(event)) {
		// Says the files can be dropped here: without it the browser opens them in place of the app.
		event.preventDefault()
		dropping.value = true
	}
}

function onDragLeave(event: DragEvent): void {
	// Left the panel, not merely gone from one part of it to another.
	if (!panel.value?.contains(event.relatedTarget as Node | null)) {
		dropping.value = false
	}
}

function onDrop(event: DragEvent): void {
	if (carriesFiles(event)) {
		event.preventDefault()
		dropping.value = false
		attachments.value?.add([...event.dataTransfer?.files ?? []])
	}
}

function onPaste(event: ClipboardEvent): void {
	const pasted = [...event.clipboardData?.files ?? []]
	// Text that comes with a picture of itself (copied from a document) is pasted as text, where the keyboard is.
	if (takesFiles() && pasted.length && !event.clipboardData?.getData('text/plain')) {
		event.preventDefault()
		attachments.value?.add(pasted)
	}
}

const panel = useTemplateRef<HTMLElement>('panel')
// The keyboard goes to the panel when it opens: what is read next is the task.
onMounted(() => panel.value?.focus())
// A title still being written when the panel closes is saved, as the notes are.
onBeforeUnmount(saveTitle)
</script>
