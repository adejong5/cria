<template>
	<aside
		ref="panel"
		role="dialog"
		aria-label="Task"
		tabindex="-1"
		data-task-panel
		:class="PANEL_FRAME"
		@keydown.esc="onEscape"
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
				/>

				<div class="flex flex-col gap-1">
					<WhenField
						label="Due"
						:model-value="due"
						timed
						:hint="dueHint"
						@update:model-value="setDue"
					/>
					<p
						v-if="eventSays"
						class="text-sm text-muted"
						data-event
					>
						{{ eventSays }}
						<a
							v-if="eventLink"
							:href="eventLink"
							target="_blank"
							rel="noopener noreferrer"
							class="text-primary-text underline"
						>Open the event</a>
					</p>
				</div>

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
							@update:model-value="save(() => changes.set(id, {start_date: dateOf($event, zone)}))"
						/>
						<WhenField
							label="Ends"
							:model-value="end"
							:timed="hasTime"
							:hint="hasTime ? 'With a time, the task\'s calendar event lasts until then.' : ''"
							@update:model-value="save(() => changes.set(id, {end_date: dateOf($event, zone)}))"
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

				<p class="border-t border-border pt-3 text-sm text-muted">
					<template v-if="created">
						{{ created }}
					</template>
					Comments, subtasks, attachments and repeating are in the
					<a
						:href="classic"
						class="text-primary-text underline"
					>classic app</a> for now.
				</p>
			</div>

			<!-- A task the person may only read: what it says, and nothing to change it with. -->
			<div
				v-else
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
					:zone="mine"
					:today="today"
					:dated="dated"
					:may-write="false"
				/>
			</div>
		</div>
	</aside>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, watch} from 'vue'
import {useRouter} from 'vue-router'
import {useSession} from '@/auth/session'
import {ApiProblem, sayProblem} from '@/client/problem'
import {useLabels} from '@/client/queries/labels'
import {CAN_WRITE, takesTasks, useLists} from '@/client/queries/lists'
import {useListPeople} from '@/client/queries/people'
import {type Fields, useChangeTask, useTask, useTaskEvent} from '@/client/queries/task'
import TaskNotes from '@/components/tasks/panel/TaskNotes.vue'
import {PANEL_FRAME} from '@/components/tasks/panelFrame'
import PickMany, {type Option} from '@/components/tasks/panel/PickMany.vue'
import RemindersField from '@/components/tasks/panel/RemindersField.vue'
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
import {dateLabel, dayIn, dayLabel, knownZone, timeIn} from '@/tasks/days'
import {type Anchor, dateOf, levels, priorityOf, type When, whenOf} from '@/tasks/edit'
import {useNow} from '@/tasks/now'
import {rowsFrom} from '@/tasks/rows'
import {dueOf, instantOf, type Level, levelOf} from '@/tasks/task'
import {ZONES} from '@/tasks/zones'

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

// Dates. A task's dates are meant in its own time zone, which is the
// person's until another is chosen: the fields show them there.
const zone = computed(() => schedule.value?.timezone ? knownZone(schedule.value.timezone) : mine.value)
const hasTime = computed(() => schedule.value?.has_time === true && instantOf(task.value?.due_date) !== null)
const due = computed(() => whenOf(task.value?.due_date, hasTime.value, zone.value))
const start = computed(() => whenOf(task.value?.start_date, hasTime.value, zone.value))
const end = computed(() => whenOf(task.value?.end_date, hasTime.value, zone.value))
const dated = computed(() => (['due_date', 'start_date', 'end_date'] as Anchor[]).filter(field => instantOf(task.value?.[field]) !== null))

/** Whether the due date has a time is said with it: a time field left empty is none. */
function setDue(when: When): void {
	const timed = when.day !== '' && when.minutes !== null
	void save(() => changes.set(props.id, {due_date: dateOf(when, zone.value)}, {has_time: timed, timezone: zone.value}))
}

/** Another time zone: the dates stay what the fields say, there. */
function setZone(to: string): void {
	const fields: Fields = {}
	if (due.value.day) {
		fields.due_date = dateOf(due.value, to)
	}
	if (start.value.day) {
		fields.start_date = dateOf(start.value, to)
	}
	if (end.value.day) {
		fields.end_date = dateOf(end.value, to)
	}
	void save(() => changes.set(props.id, fields, {has_time: hasTime.value, timezone: to}))
}

/** Whether "Start, end and time zone" is folded out. */
const more = ref(false)
// The task's zone and the person's are among the choices, whatever the browser's own list has.
const zones = computed(() => [zone.value, mine.value].every(each => ZONES.includes(each))
	? ZONES
	: [...new Set([zone.value, mine.value, ...ZONES])].sort())

/** A time meant somewhere else, said where the person is. */
const dueHint = computed(() => {
	if (!task.value || !due.value.day || zone.value === mine.value) {
		return ''
	}
	const there = zone.value.replaceAll('_', ' ')
	const here = dueOf(task.value, schedule.value, mine.value)
	return hasTime.value && here
		? `In ${there} time. Where you are, that is ${dayLabel(here.day, today.value)} ${here.time}.`
		: `A day in ${there}.`
})

// The task's event in Google Calendar: only a task with a time has one.
const event = useTaskEvent(() => props.id, hasTime, () => task.value?.updated)
const eventSays = computed(() => {
	const own = event.data.value?.user_id === user.value?.id
	// What was held of the event of a task that has no time any more says nothing.
	switch (hasTime.value ? event.data.value?.state : undefined) {
		case 'synced':
			return own ? 'In your Google Calendar.' : 'In the Google Calendar of whoever made the task.'
		case 'pending':
			return 'Being written to Google Calendar…'
		case 'failed':
			return 'It couldn\'t be written to Google Calendar. Cria keeps trying.'
		case 'unlinked':
			return 'Not in Google Calendar: your Google account isn\'t linked.'
		default:
			return ''
	}
})
const eventLink = computed(() => {
	const link = hasTime.value ? event.data.value?.link ?? '' : ''
	return link.startsWith('https://') ? link : ''
})

// The list. Moving a task is choosing another.
const lists = useLists()
const inbox = computed(() => user.value?.settings?.default_project_id)
const nameOf = (list: {id: number, title?: string}) => list.id === inbox.value ? 'Inbox' : list.title ?? ''
const listName = computed(() => {
	const list = lists.data.value?.find(each => each.id === task.value?.project_id)
	return list ? nameOf(list) : ''
})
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
	if (which?.id !== undefined && which.title !== undefined) {
		void save(() => changes.label(props.id, {...which, id: which.id!, title: which.title!}, on))
	}
}

const peopleWanted = ref(false)
const people = useListPeople(() => task.value?.project_id, peopleWanted)
const asPerson = (person: {id?: number, name?: string, username?: string}): Option => ({id: person.id ?? 0, label: person.name ? `${person.name} (${person.username ?? ''})` : person.username ?? ''})
const peopleOptions = computed(() => (people.data.value ?? []).map(asPerson))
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

const panel = useTemplateRef<HTMLElement>('panel')
// The keyboard goes to the panel when it opens: what is read next is the task.
onMounted(() => panel.value?.focus())
// A title still being written when the panel closes is saved, as the notes are.
onBeforeUnmount(saveTitle)
</script>
