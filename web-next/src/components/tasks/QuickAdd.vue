<template>
	<form
		class="@container flex flex-col gap-1.5"
		@submit.prevent="submit"
	>
		<!-- The microphone is in the box. Where there is little room (a phone, the calendar's day) the box has the full width, and what is done with the line is a row below, once there is one. -->
		<div class="flex flex-wrap items-end justify-end gap-2 @md:flex-nowrap">
			<div class="relative flex min-w-0 basis-full @md:flex-1">
				<!-- One line of text, which wraps when it is long: scrolled sideways it would run under the microphone. -->
				<textarea
					:id="id"
					ref="field"
					v-model="line"
					rows="1"
					class="field-sizing-content max-h-23 min-h-tap min-w-0 flex-1 resize-none rounded-card border border-border-strong bg-surface py-2.25 pl-3 placeholder:overflow-hidden placeholder:whitespace-nowrap placeholder:text-muted focus-visible:outline-2 focus-visible:outline-primary-text"
					:class="micShows ? 'pr-12' : 'pr-3'"
					:placeholder="label"
					:aria-label="label"
					:aria-describedby="describedBy"
					:autofocus="autofocus"
					:readonly="busy"
					autocomplete="off"
					enterkeyhint="done"
					@beforeinput="onBeforeInput"
				/>
				<MicButton
					v-if="micShows"
					class="absolute right-0 bottom-0"
					inset
					:listening="listening"
					:writing="writing"
					:disabled="busy && !writing"
					@click="mic"
				/>
			</div>
			<!-- Where the server has a language model: it reads the line, said the way anyone would say it. -->
			<CButton
				v-if="aiReady && !preview"
				:class="{'@max-md:hidden': !hasLine}"
				:busy="asking"
				:disabled="!hasLine || busy || listening"
				aria-label="Read it with AI"
				title="Read it with AI"
				data-ai="ask"
				@click="askAi"
			>
				AI
			</CButton>
			<CButton
				:class="{'@max-md:hidden': !hasLine}"
				look="primary"
				type="submit"
				:busy="busy && !asking && !writing"
				:disabled="!hasLine || goesTo === undefined || asking || writing || listening"
			>
				{{ tasksRead > 1 ? `Add all ${tasksRead}` : 'Add' }}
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
			v-if="listening || writing"
			class="text-sm text-muted"
			role="status"
			data-ai="listening"
		>
			{{ listening ? 'Listening. Tap the microphone again when you are done.' : 'Writing down what you said.' }}
		</p>
		<!-- What the language model read: nothing of it is saved until it is added. -->
		<p
			v-if="preview"
			:id="id + '-ai'"
			class="flex flex-wrap items-center gap-x-2 text-sm text-muted"
			data-ai="read"
		>
			<span>{{ aiSays }}</span>
			<!-- Not once a part of it is saved: what was typed has the saved tasks in it. -->
			<button
				v-if="typed"
				type="button"
				class="min-h-tap rounded-control px-1 text-primary-text underline focus-visible:outline-2 focus-visible:outline-primary-text"
				:disabled="busy"
				data-ai="back"
				@click="backToTyped"
			>
				Back to what I typed
			</button>
		</p>
		<p
			v-if="hasLine && goesTo === undefined"
			:id="id + '-nowhere'"
			class="text-sm text-muted"
		>
			{{ listPrefix ? `Name a list for it: ${listPrefix}Groceries.` : 'There is no list for it here. Open a list and add it there.' }}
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
import {computed, onBeforeUnmount, ref, useId, useTemplateRef, watch} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {readSentence, type Sentence, useAi} from '@/client/queries/ai'
import MicButton from '@/components/ui/MicButton.vue'
import {useDictation} from '@/tasks/dictation'
import {useLabels} from '@/client/queries/labels'
import {takesTasks, useLists} from '@/client/queries/lists'
import {useListPeople} from '@/client/queries/people'
import {type Added, type Missed, useAddingSeveral, useAddTask} from '@/client/queries/tasks'
import {asHtml} from '@/comments/text'
import CButton from '@/components/ui/CButton.vue'
import CChip from '@/components/ui/CChip.vue'
import {useToasts} from '@/components/ui/toasts'
import {listOf, read, type Read, sameName, type Skipped} from '@/quickadd/read'
import {prefixesOf, styleOf} from '@/quickadd/style'
import {type Day, dayIn, dayLabel, instantAt, minutesIn, timeIn} from '@/tasks/days'
import {remindingOf, sayFrom} from '@/tasks/edit'
import {useClock, useNow} from '@/tasks/now'
import {rruleOf, sayRule} from '@/tasks/repeat'
import {levelOf} from '@/tasks/task'

/**
 * The line that adds a task, written the way it would be said: "Milk
 * tomorrow at 5pm #Groceries". What is understood of it shows below as
 * chips before it is saved, and each can be taken back. What was typed
 * stays when the server doesn't take it.
 *
 * Where the server has a language model, the line can be given to it
 * to read instead ("AI"): a whole sentence, with a repeat, reminders
 * and who it is for. What it read shows as chips too, the line becomes
 * the title, and nothing is saved until it is added. The quick reader
 * stays what reads a line that is simply added.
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
	kind: 'more' | 'due' | 'repeat' | 'list' | 'priority' | 'label' | 'person' | 'reminder' | 'notes'
	key: string
	text: string
	tone: 'plain' | 'primary' | 'accent'
	remove: string
	/** The label or the person, as it was typed. Of what the AI read: its id, the reminder's seconds, or which further task. */
	name?: string
}

const id = useId()
const field = useTemplateRef<HTMLTextAreaElement>('field')
const line = ref('')
// The chips that were taken back, each with the words it had read: those
// stay words of the title for as long as they are in the line.
interface Back {
	kind: Chip['kind']
	name?: string
	words: string[]
}
const backs = ref<Back[]>([])
const skipOf = (all: readonly Back[]): Skipped => ({
	due: all.some(back => back.kind === 'due'),
	list: all.some(back => back.kind === 'list'),
	priority: all.some(back => back.kind === 'priority'),
	repeat: all.some(back => back.kind === 'repeat'),
	labels: all.filter(back => back.kind === 'label').map(back => back.name!),
	people: all.filter(back => back.kind === 'person').map(back => back.name!),
})
const skipped = computed(() => skipOf(backs.value))
const busy = ref(false)
const problem = ref('')
// What the language model read the line as, while that is what would be
// saved: the line is its title then, and the quick reader reads nothing.
const preview = ref<Sentence | null>(null)
// The line as it was typed before the model read it: to go back to.
const typed = ref('')
const asking = ref(false)

const {user} = useSession()
const {zone, today} = useNow()
const lists = useLists()
const toasts = useToasts()
const adding = useAddTask()
const several = useAddingSeveral()
const {ready: aiReady} = useAi()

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
function reading(anyone = false, skip: Skipped = skipped.value): Read {
	if (style.value === 'off') {
		return {title: line.value.trim(), due: null, list: null, priority: null, labels: [], people: [], repeat: null}
	}
	// A repeat without a day counts from the day the line is for, or from today where the person is.
	// "In two hours" is a moment: its day and time are what the clocks show then where the person is.
	return read(line.value, style.value, {list: knownList, person: name => anyone || personNamed(name) !== undefined}, skip, {
		from: props.due ?? today.value,
		zoned: at => ({day: dayIn(at, zone.value), minutes: minutesIn(at, zone.value)}),
	})
}

const clock = useClock()
// What the chips show. Read again as time goes by: a line left open over midnight has another "today".
const found = computed(() => {
	void clock.value
	return reading()
})

// Where the task goes, by what was read of the whole line: the list it
// names when it is read as one, or the list the line is for.
const goesTo = computed(() => preview.value ? preview.value.list ?? props.list : listFor(found.value.list))

// The person's own label of that name before someone else's: another's
// label, seen on a shared task, is theirs to rename.
function labelNamed(name: string) {
	const all = (labels.data.value ?? []).filter(label => sameName(label.title, name))
	return all.find(label => label.created_by?.id === user.value?.id) ?? all[0]
}

function dueText(due: {day: Day, minutes: number | null}): string {
	const day = dayLabel(due.day, today.value)
	return due.minutes === null ? day : `${day} ${timeIn(instantAt(due.day, due.minutes, zone.value), zone.value)}`
}

/** The chips of what the language model read. */
function chipsOf(read: Sentence): Chip[] {
	const all: Chip[] = []
	// The further tasks first: the line is the first of them, and these follow it.
	read.more.forEach((title, at) => {
		all.push({kind: 'more', key: `more:${at}:${title}`, text: `Also: ${title}`, tone: 'accent', remove: `Don't add ${title}`, name: String(at)})
	})
	if (read.due) {
		// A repeat and a reminder count from the day: they go with it.
		const more = [...(read.repeat ? ['its repeat'] : []), ...(read.reminders.length ? ['its reminders'] : [])]
		all.push({kind: 'due', key: 'due', text: dueText(read.due), tone: 'primary', remove: more.length ? `Remove the date, with ${more.join(' and ')}` : 'Remove the date'})
		if (read.repeat) {
			all.push({kind: 'repeat', key: 'repeat', text: read.rule ? sayRule(read.rule, read.due.day) : 'Repeats', tone: 'primary', remove: 'Remove the repeat'})
		}
		for (const seconds of read.reminders) {
			const reminding = remindingOf({relative_to: 'due_date', relative_period: -seconds}, zone.value)
			const says = reminding.kind === 'from' ? sayFrom(reminding) : ''
			all.push({kind: 'reminder', key: `reminder:${seconds}`, text: `Reminder: ${says.charAt(0).toLowerCase()}${says.slice(1)}`, tone: 'plain', remove: 'Remove this reminder', name: String(seconds)})
		}
	}
	if (read.list !== null) {
		const list = read.list
		// Who it is for was checked for this list: without it they go too.
		all.push({kind: 'list', key: 'list', text: (lists.data.value ?? []).find(each => each.id === list)?.title ?? 'Another list', tone: 'plain', remove: read.people.length ? 'Remove the list, and who it is for' : 'Remove the list'})
	}
	if (read.priority !== null) {
		all.push({kind: 'priority', key: 'priority', text: `P${levelOf(read.priority)}`, tone: 'accent', remove: 'Remove the priority'})
	}
	for (const label of read.labels) {
		all.push({kind: 'label', key: `label:${label.id}`, text: label.title, tone: 'plain', remove: `Remove the label ${label.title}`, name: String(label.id)})
	}
	for (const person of read.people) {
		const text = person.name && !sameName(person.name, person.username) ? `${person.name} (${person.username})` : person.username
		all.push({kind: 'person', key: `person:${person.id}`, text, tone: 'plain', remove: `Don't assign ${person.username}`, name: String(person.id)})
	}
	if (read.notes) {
		all.push({kind: 'notes', key: 'notes', text: `Note: ${read.notes.length > 60 ? `${read.notes.slice(0, 60)}…` : read.notes}`, tone: 'plain', remove: 'Remove the note'})
	}
	return all
}

/** What the language model read, without what one chip stands for. */
function without(read: Sentence, chip: Chip): Sentence {
	switch (chip.kind) {
		case 'more': return {...read, more: read.more.filter((_, at) => String(at) !== chip.name)}
		case 'due': return {...read, due: null, repeat: '', rule: null, reminders: []}
		case 'repeat': return {...read, repeat: '', rule: null}
		case 'reminder': return {...read, reminders: read.reminders.filter(seconds => String(seconds) !== chip.name)}
		case 'list': return {...read, list: null, people: []}
		case 'priority': return {...read, priority: null}
		case 'label': return {...read, labels: read.labels.filter(label => String(label.id) !== chip.name)}
		case 'person': return {...read, people: read.people.filter(person => String(person.id) !== chip.name)}
		case 'notes': return {...read, notes: ''}
	}
}

// How many tasks the model read the sentence as: the line, and the further ones.
const tasksRead = computed(() => (preview.value?.more.length ?? 0) + 1)

// What is said under the chips of what the model read.
const aiSays = computed(() => {
	const left = preview.value?.leftOut ?? []
	const couldNot = left.length ? ` It couldn't use ${listed(left)} it understood.` : ''
	const tasks = tasksRead.value
	return `${tasks > 1 ? `Read by AI as ${tasks} tasks. Check them, then add them.` : 'Read by AI. Check it, then add it.'}${couldNot}`
})

const chips = computed<Chip[]>(() => {
	if (preview.value) {
		return chipsOf(preview.value)
	}
	const read = found.value
	const all: Chip[] = []
	if (read.due) {
		all.push({kind: 'due', key: 'due', text: dueText(read.due), tone: 'primary', remove: 'Remove the date'})
	}
	if (read.repeat && read.due) {
		all.push({kind: 'repeat', key: 'repeat', text: sayRule(read.repeat, read.due.day), tone: 'primary', remove: 'Remove the repeat'})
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
	preview.value ? id + '-ai' : '',
	line.value.trim() && goesTo.value === undefined ? id + '-nowhere' : '',
	problem.value ? id + '-problem' : '',
].filter(Boolean).join(' ') || undefined)

function takeBack(chip: Chip): void {
	// While it is being saved the line stays as it is: what is saved is what is seen.
	if (busy.value) {
		return
	}
	// Of what the model read, it is simply gone: the line is the title, and holds none of it.
	if (preview.value) {
		preview.value = without(preview.value, chip)
		field.value?.focus()
		return
	}
	// The words the chip had read: the ones the title has more of without it.
	const back: Back = {kind: chip.kind, name: chip.name, words: []}
	const words = wordsOf(reading(false, skipOf([...backs.value, back])).title)
	for (const word of wordsOf(found.value.title)) {
		const at = words.indexOf(word)
		if (at >= 0) {
			words.splice(at, 1)
		}
	}
	backs.value = [...backs.value, {...back, words}]
	field.value?.focus()
}

const wordsOf = (text: string) => text.toLowerCase().split(/\s+/).filter(Boolean)

// The box can hold several lines, a task's title is one: they follow each other.
const BREAK = /[\r\n]/
const onOneLine = (text: string) => text.replace(/\s*[\r\n]+\s*/g, ' ')
watch(line, now => {
	if (BREAK.test(now)) {
		line.value = onOneLine(now)
	}
})

// What was taken back is taken back for those words: when they are gone
// from the line (it was cleared, or typed over), the next ones are read anew.
watch(line, now => {
	// A line that is cleared is a new line: what the model read was of the old one.
	if (preview.value && !now.trim()) {
		preview.value = null
	}
	const there = wordsOf(now)
	const still = backs.value.filter(back => there.length > 0 && back.words.every(word => there.includes(word)))
	if (still.length !== backs.value.length) {
		backs.value = still
	}
})

/**
 * What to say when a task was made and its schedule couldn't be saved.
 * One request holds the time zone of the day, whether it has a time, and
 * the repeat: all of what was wanted of them is missing.
 */
function sayUnsaved(dayAlone: boolean, repeats: boolean, several = false): string {
	// Of several it isn't said which: any of them can be the one.
	if (several) {
		const lost = dayAlone
			? 'their day couldn\'t be saved for your time zone. They may show a day off somewhere else.'
			: 'their time couldn\'t be saved. They show as due that day, without a time.'
		return `The tasks were added, but for some of them ${lost}${repeats ? ' Their repeat wasn\'t saved either: open them to set it.' : ''}`
	}
	const lost = dayAlone
		? 'its day couldn\'t be saved for your time zone. It may show a day off somewhere else.'
		: 'its time couldn\'t be saved. It shows as due that day, without a time.'
	return `The task was added, but ${lost}${repeats ? ' Its repeat wasn\'t saved either: open the task to set it.' : ''}`
}

/** Some things as they are listed in a sentence: "a, b and c". */
const listed = (things: string[]) => things.length > 1 ? `${things.slice(0, -1).join(', ')} and ${things.at(-1)}` : things[0] ?? ''

let gone = false
onBeforeUnmount(() => {
	gone = true
})

/** Has the server's language model read the line. What it read is shown, and nothing is saved. */
async function askAi(): Promise<void> {
	const text = line.value.trim()
	if (!text || busy.value) {
		return
	}
	// The line stays as it is while it is read: what comes back is of this line.
	busy.value = true
	asking.value = true
	problem.value = ''
	try {
		const read = await readSentence(text, props.list, zone.value)
		typed.value = line.value
		preview.value = read
		line.value = read.title
	} catch (error) {
		problem.value = `${sayProblem(error, 'The AI couldn\'t read that.')} You can still add it the way it is typed.`
	} finally {
		busy.value = false
		asking.value = false
		field.value?.focus()
	}
}

// The line can be said. What was said goes after what the line has
// already, and where the server has a language model, it reads the line next.
const {can: canSay, listening, writing, mic} = useDictation({
	blocked: () => busy.value,
	says: text => {
		problem.value = text
	},
	// The line stays as it is while what was said is written down.
	writes: on => {
		busy.value = on
	},
	heard: async text => {
		line.value = [line.value.trim(), text].filter(Boolean).join(' ')
		if (aiReady.value) {
			await askAi()
		} else {
			field.value?.focus()
		}
	},
})

// There is something in the box to add: the one place that says so.
const hasLine = computed(() => line.value.trim() !== '')

// While what the model read is checked there is nothing to say.
const micShows = computed(() => canSay.value && !preview.value)

/**
 * Enter adds the task. Asked of the input and not of the key: a phone's
 * keyboard may name no key, and the Enter that picks a word while
 * composing one breaks no line. Pasted lines are joined here, which
 * leaves the cursor after them.
 */
function onBeforeInput(event: Event): void {
	const {inputType, data} = event as InputEvent
	if (inputType === 'insertLineBreak' || inputType === 'insertParagraph') {
		event.preventDefault()
		void submit()
	} else if (inputType === 'insertFromPaste' && data && BREAK.test(data)) {
		event.preventDefault()
		const box = event.target as HTMLTextAreaElement
		// Put in by hand, which the browser's undo doesn't know of: Ctrl+Z
		// doesn't take such a paste back. Accepted, for one line of text that
		// is cleared with one key.
		box.setRangeText(onOneLine(data), box.selectionStart, box.selectionEnd, 'end')
		line.value = box.value
	}
}

/** Away with what the model read: the line is what was typed again, read the quick way. */
function backToTyped(): void {
	if (busy.value) {
		return
	}
	preview.value = null
	line.value = typed.value
	field.value?.focus()
}

type Saved = {wanted: Added, dayAlone: boolean, repeats: boolean}

/**
 * What is saved of a line that was read, by either reader. Without a day
 * of its own it is due the day the line is for, where it is for one.
 */
function savedOf(read: {
	list: number, title: string, due: {day: string, minutes: number | null} | null,
	/** The rule it repeats by, or empty. */
	repeat: string,
	priority: number | null, people: number[], labels: Array<number | string>, notes?: string, reminders?: number[],
}): Saved {
	const due = read.due ?? (props.due === undefined ? null : {day: props.due, minutes: null})
	return {
		wanted: {
			list: read.list,
			title: read.title,
			...(due ? {due: {...due, zone: zone.value}} : {}),
			...(due && read.repeat ? {repeat: read.repeat} : {}),
			...(read.priority !== null ? {priority: read.priority} : {}),
			people: read.people,
			labels: read.labels,
			...(read.notes ? {notes: read.notes} : {}),
			...(due && read.reminders?.length ? {reminders: read.reminders} : {}),
		},
		dayAlone: due?.minutes === null,
		repeats: read.repeat !== '',
	}
}

/** What is saved of what the model read, under a title: the line as it is now, for the first task. Its list, labels and people are ones there are. */
function savedOfPreview(read: Sentence, list: number, title: string): Saved {
	return savedOf({
		list, title, due: read.due, repeat: read.repeat, priority: read.priority,
		people: read.people.map(person => person.id), labels: read.labels.map(label => label.id),
		notes: read.notes ? asHtml(read.notes, []) : '', reminders: read.reminders,
	})
}

/** What is saved of the line as the quick reader reads it, or nothing when it can't be saved: `problem` then says why. */
async function savedOfLine(): Promise<Saved | undefined> {
	const wanted = reading(true)
	// Which labels there are has to be known: saved before that, one that exists would be made again.
	if (wanted.labels.length && !labels.isSuccess.value && !(await labels.refetch({cancelRefetch: false})).isSuccess) {
		problem.value = 'Your labels couldn\'t be loaded, so the task wasn\'t added. Try again, or take the labels out.'
		return undefined
	}
	// And who the list's tasks can be given to: saved before that, the task would go to nobody.
	if (wanted.people.length && !people.isSuccess.value && !(await people.refetch({cancelRefetch: false})).isSuccess) {
		problem.value = 'The people of this list couldn\'t be loaded, so the task wasn\'t added. Try again, or take the names out.'
		return undefined
	}
	// Read at the moment it is saved, not when the last key was pressed.
	const read = reading()
	// The list is the one that was read, as the chips say it: a line that is
	// nothing but "#House" is a title, and goes where the line is for.
	const to = listFor(read.list)
	if (to === undefined) {
		return undefined
	}
	return savedOf({
		list: to, title: read.title, due: read.due, repeat: read.repeat ? rruleOf(read.repeat) : '', priority: read.priority,
		people: read.people.map(name => personNamed(name)?.id).filter(each => each !== undefined),
		labels: read.labels.map(name => labelNamed(name)?.id ?? name),
	})
}

async function submit(): Promise<void> {
	// Not while it listens: what is said goes into the line that is there.
	if (!line.value.trim() || goesTo.value === undefined || busy.value || listening.value) {
		return
	}
	// From here to the end the line can't be changed (the field is read-only, the chips stay):
	// the list, the reading and what is cleared afterwards are of one and the same line.
	busy.value = true
	problem.value = ''
	// How many tasks are saved so far: a sentence can be several.
	let added = 0
	// What of the saved ones the server didn't take: said whether or not a later one fails.
	const missed = new Set<Missed>()
	let first: Saved | undefined
	// Several are one change to the lists: they are asked for again once, after the last.
	const release = several.hold()
	try {
		const saved = preview.value ? savedOfPreview(preview.value, goesTo.value, line.value.trim()) : await savedOfLine()
		if (!saved) {
			return
		}
		const list = saved.wanted.list
		first = saved
		const miss = (some: Missed[]) => some.forEach(each => missed.add(each))
		miss((await adding.mutateAsync(saved.wanted)).missed)
		// The further tasks of a sentence, one after the other. Each that is
		// saved leaves the line: if one fails, what isn't saved yet is what is left there.
		added = 1
		// What was typed is no way back from here on: it would bring the saved task again.
		typed.value = ''
		const read = preview.value
		if (read) {
			for (const [at, title] of read.more.entries()) {
				// The line is this one now, and what follows it the ones after.
				preview.value = {...read, title, more: read.more.slice(at + 1)}
				line.value = title
				miss((await adding.mutateAsync(savedOfPreview(read, list, title).wanted)).missed)
				added++
			}
		}
		preview.value = null
		line.value = ''
		if (!missed.size && (props.says || list !== props.list || added > 1)) {
			const where = (lists.data.value ?? []).find(each => each.id === list)
			const inbox = list === user.value?.settings?.default_project_id
			const what = added > 1 ? `${added} tasks` : 'Task'
			toasts.show(inbox || !where?.title ? `${what} added to your inbox` : `${what} added to ${where.title}`)
		}
	} catch (error) {
		problem.value = sayProblem(error, 'The task couldn\'t be added.')
		// Of several, the ones before it are saved and gone from the line: said, so that nobody adds them again.
		if (added > 0) {
			problem.value = `${added === 1 ? 'One task was' : `${added} tasks were`} added, this one wasn't. ${problem.value}`
		}
		// The line is gone (its dialog was closed, the screen left) while it was
		// being saved: said where it is still seen, with what was typed.
		if (gone) {
			const after = preview.value?.more ?? []
			const left = [line.value.trim(), ...after].map(title => `"${title}"`)
			toasts.show(`${listed(left)} ${left.length > 1 ? 'weren\'t' : 'wasn\'t'} added. ${problem.value}`, {problem: true})
		}
	} finally {
		release()
		if (missed.has('day') && first) {
			toasts.show(sayUnsaved(first.dayAlone, first.repeats, added > 1), {problem: true})
		}
		if (missed.has('labels')) {
			toasts.show(added > 1 ? 'Some of the tasks were added without all of their labels.' : 'The task was added, but not all of its labels.', {problem: true})
		}
		busy.value = false
		field.value?.focus()
	}
}
</script>
