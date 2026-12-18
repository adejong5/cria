<template>
	<form
		class="flex flex-col gap-1.5"
		@submit.prevent="submit"
	>
		<div class="flex items-center gap-2">
			<input
				:id="id"
				ref="field"
				v-model="line"
				type="text"
				class="min-h-tap min-w-0 flex-1 rounded-card border border-border-strong bg-surface px-3 placeholder:text-muted focus-visible:outline-2 focus-visible:outline-primary-text"
				:placeholder="label"
				:aria-label="label"
				:aria-describedby="describedBy"
				:autofocus="autofocus"
				:readonly="busy"
				autocomplete="off"
				enterkeyhint="done"
			>
			<CButton
				look="primary"
				type="submit"
				:busy="busy"
				:disabled="!line.trim() || goesTo === undefined"
			>
				Add
			</CButton>
		</div>
		<!-- What was understood of the line, before it is saved. Each can be taken back: then it is words of the title. -->
		<ul
			v-if="chips.length"
			:id="id + '-read'"
			class="flex flex-wrap gap-1.5"
			aria-label="Understood"
			data-chips
		>
			<li
				v-for="chip in chips"
				:key="chip.key"
			>
				<CChip
					:tone="chip.tone"
					:remove-label="chip.remove"
					:data-chip="chip.kind"
					@remove="takeBack(chip)"
				>
					{{ chip.text }}
				</CChip>
			</li>
		</ul>
		<p
			v-if="line.trim() && goesTo === undefined"
			:id="id + '-nowhere'"
			class="text-sm text-muted"
		>
			Name a list for it: {{ listPrefix }}Groceries.
		</p>
		<p
			v-if="problem"
			:id="id + '-problem'"
			class="text-sm text-danger"
			role="alert"
		>
			{{ problem }}
		</p>
	</form>
</template>

<script setup lang="ts">
import {computed, ref, useId, useTemplateRef, watch} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useLabels} from '@/client/queries/labels'
import {takesTasks, useLists} from '@/client/queries/lists'
import {useListPeople} from '@/client/queries/people'
import {useAddTask} from '@/client/queries/tasks'
import CButton from '@/components/ui/CButton.vue'
import CChip from '@/components/ui/CChip.vue'
import {useToasts} from '@/components/ui/toasts'
import {listOf, NOTHING_SKIPPED, read, type Read, sameName, type Skipped} from '@/quickadd/read'
import {prefixesOf, styleOf} from '@/quickadd/style'
import {type Day, dayIn, dayLabel, instantAt, minutesIn, timeIn} from '@/tasks/days'
import {useClock, useNow} from '@/tasks/now'
import {levelOf} from '@/tasks/task'

/**
 * The line that adds a task, written the way it would be said: "Milk
 * tomorrow at 5pm #Groceries". What is understood of it shows below as
 * chips before it is saved, and each can be taken back. What was typed
 * stays when the server doesn't take it.
 */
const props = defineProps<{
	/** What the line is for: "Add a task to Groceries". */
	label: string
	/** The list a task goes to when the line names none. */
	list?: number
	/** The day a task is due when the line says none: Today's. */
	due?: Day
	/** Whether the keyboard starts here: in a dialog that was opened for it. */
	autofocus?: boolean
	/** Says where each task went: for where the task doesn't show up beside the line. */
	says?: boolean
}>()

interface Chip {
	kind: 'due' | 'list' | 'priority' | 'label' | 'person'
	key: string
	text: string
	tone: 'plain' | 'primary' | 'accent'
	remove: string
	/** The label or the person, as it was typed. */
	name?: string
}

const id = useId()
const field = useTemplateRef<HTMLInputElement>('field')
const line = ref('')
const skipped = ref<Skipped>(NOTHING_SKIPPED)
const busy = ref(false)
const problem = ref('')

const {user} = useSession()
const {zone, today} = useNow()
const lists = useLists()
const toasts = useToasts()
const adding = useAddTask()

const style = computed(() => styleOf(user.value?.settings?.frontend_settings))
const listPrefix = computed(() => prefixesOf(style.value)?.project ?? '')

// The labels, and the people of the list, are asked for when the line has
// the sign of one: most lines have neither, and most screens have a line.
const has = (sign: string | undefined) => sign !== undefined && line.value.includes(sign)
const labels = useLabels(() => has(prefixesOf(style.value)?.label))

// A list that tasks can be added to, by its name: the first of that name.
function listNamed(name: string) {
	return (lists.data.value ?? []).find(list => sameName(list.title ?? '', name) && takesTasks(list))
}

const knownList = (name: string) => listNamed(name) !== undefined

/** Where a task goes: the list a line names, or with none named the list the line is for. */
const listFor = (name: string | null) => (name === null ? undefined : listNamed(name)?.id) ?? props.list

// Who a task can be given to depends on its list: the list is read first.
const named = computed(() => style.value === 'off' ? null : listOf(line.value, style.value, knownList, skipped.value))
const target = computed(() => listFor(named.value))
const people = useListPeople(target, () => has(prefixesOf(style.value)?.assignee))
// By username, and nothing else: a name is whatever its owner made it, another's username too.
const personNamed = (name: string) => (people.data.value ?? []).find(person => sameName(person.username ?? '', name))

/**
 * What the line says, read now: "today" and "in two hours" count from
 * this moment. With `anyone`, whoever is named counts as someone the
 * list's tasks can be given to: that says who the line would like.
 */
function reading(anyone = false): Read {
	if (style.value === 'off') {
		return {title: line.value.trim(), due: null, list: null, priority: null, labels: [], people: []}
	}
	const found = read(line.value, style.value, {list: knownList, person: name => anyone || personNamed(name) !== undefined}, skipped.value)
	// "In two hours" is a moment: its day and time are what the clocks show then where the person is.
	const at = found.due?.instant
	return at ? {...found, due: {day: dayIn(at, zone.value), minutes: minutesIn(at, zone.value), instant: at}} : found
}

const clock = useClock()
// What the chips show. Read again as time goes by: a line left open over midnight has another "today".
const found = computed(() => {
	void clock.value
	return reading()
})

// Where the task goes, by what was read of the whole line: the list it
// names when it is read as one, or the list the line is for.
const goesTo = computed(() => listFor(found.value.list))

// The person's own label of that name before someone else's: another's
// label, seen on a shared task, is theirs to rename.
function labelNamed(name: string) {
	const all = (labels.data.value ?? []).filter(label => sameName(label.title, name))
	return all.find(label => label.created_by?.id === user.value?.id) ?? all[0]
}

function dueText(due: NonNullable<Read['due']>): string {
	const day = dayLabel(due.day, today.value)
	return due.minutes === null ? day : `${day} ${timeIn(instantAt(due.day, due.minutes, zone.value), zone.value)}`
}

const chips = computed<Chip[]>(() => {
	const read = found.value
	const all: Chip[] = []
	if (read.due) {
		all.push({kind: 'due', key: 'due', text: dueText(read.due), tone: 'primary', remove: 'Remove the date'})
	}
	if (read.list !== null) {
		all.push({kind: 'list', key: 'list', text: listNamed(read.list)?.title ?? read.list, tone: 'plain', remove: 'Remove the list'})
	}
	if (read.priority !== null) {
		all.push({kind: 'priority', key: 'priority', text: `P${levelOf(read.priority)}`, tone: 'accent', remove: 'Remove the priority'})
	}
	for (const name of read.labels) {
		const known = labelNamed(name)
		// Until the labels are known, none is called new.
		const text = known?.title ?? (labels.isSuccess.value ? `${name} (new label)` : name)
		all.push({kind: 'label', key: `label:${name.toLowerCase()}`, text, tone: 'plain', remove: `Remove the label ${name}`, name})
	}
	for (const name of read.people) {
		const person = personNamed(name)
		// The username is always said: it is what was matched, and what tells two people of one name apart.
		const username = person?.username ?? name
		const text = person?.name && !sameName(person.name, username) ? `${person.name} (${username})` : username
		all.push({kind: 'person', key: `person:${name.toLowerCase()}`, text, tone: 'plain', remove: `Don't assign ${username}`, name})
	}
	return all
})

const describedBy = computed(() => [
	chips.value.length ? id + '-read' : '',
	line.value.trim() && goesTo.value === undefined ? id + '-nowhere' : '',
	problem.value ? id + '-problem' : '',
].filter(Boolean).join(' ') || undefined)

function takeBack(chip: Chip): void {
	// While it is being saved the line stays as it is: what is saved is what is seen.
	if (busy.value) {
		return
	}
	const now = skipped.value
	skipped.value = {
		due: now.due || chip.kind === 'due',
		list: now.list || chip.kind === 'list',
		priority: now.priority || chip.kind === 'priority',
		labels: chip.kind === 'label' ? [...now.labels, chip.name!] : now.labels,
		people: chip.kind === 'person' ? [...now.people, chip.name!] : now.people,
	}
	field.value?.focus()
}

// What was taken back is taken back for one line: an empty one starts anew.
watch(line, now => {
	if (now === '') {
		skipped.value = NOTHING_SKIPPED
	}
})

async function submit(): Promise<void> {
	if (!line.value.trim() || goesTo.value === undefined || busy.value) {
		return
	}
	// From here to the end the line can't be changed (the field is read-only, the chips stay):
	// the list, the reading and what is cleared afterwards are of one and the same line.
	busy.value = true
	problem.value = ''
	try {
		const wanted = reading(true)
		// Which labels there are has to be known: saved before that, one that exists would be made again.
		if (wanted.labels.length && !labels.isSuccess.value && !(await labels.refetch({cancelRefetch: false})).isSuccess) {
			problem.value = 'Your labels couldn\'t be loaded, so the task wasn\'t added. Try again, or take the labels out.'
			return
		}
		// And who the list's tasks can be given to: saved before that, the task would go to nobody.
		if (wanted.people.length && !people.isSuccess.value && !(await people.refetch({cancelRefetch: false})).isSuccess) {
			problem.value = 'The people of this list couldn\'t be loaded, so the task wasn\'t added. Try again, or take the names out.'
			return
		}
		// Read at the moment it is saved, not when the last key was pressed.
		const read = reading()
		// The list is the one that was read, as the chips say it: a line that is
		// nothing but "#House" is a title, and goes where the line is for.
		const list = listFor(read.list)
		if (list === undefined) {
			return
		}
		const due = read.due ?? (props.due === undefined ? null : {day: props.due, minutes: null})
		const {missed} = await adding.mutateAsync({
			list,
			title: read.title,
			...(due ? {due: {...due, zone: zone.value}} : {}),
			...(read.priority !== null ? {priority: read.priority} : {}),
			people: read.people.map(name => personNamed(name)?.id).filter(each => each !== undefined),
			labels: read.labels.map(name => labelNamed(name)?.id ?? name),
		})
		line.value = ''
		if (missed.includes('day')) {
			toasts.show(due?.minutes === null
				? 'The task was added, but its day couldn\'t be saved for your time zone. It may show a day off somewhere else.'
				: 'The task was added, but its time couldn\'t be saved. It shows as due that day, without a time.', {problem: true})
		}
		if (missed.includes('labels')) {
			toasts.show('The task was added, but not all of its labels.', {problem: true})
		}
		if (!missed.length && (props.says || list !== props.list)) {
			const where = (lists.data.value ?? []).find(each => each.id === list)
			const inbox = list === user.value?.settings?.default_project_id
			toasts.show(inbox || !where?.title ? 'Task added to your inbox' : `Task added to ${where.title}`)
		}
	} catch (error) {
		problem.value = sayProblem(error, 'The task couldn\'t be added.')
	} finally {
		busy.value = false
		field.value?.focus()
	}
}
</script>
