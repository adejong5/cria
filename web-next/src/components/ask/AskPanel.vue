<template>
	<div class="flex flex-col gap-4">
		<!-- Nothing is said to be missing before the server has said whether it is. -->
		<template v-if="!known" />
		<p
			v-else-if="!ready"
			class="px-1 text-muted"
			data-ask="off"
		>
			Questions are answered by a language model, and this server has none that answers right now.
		</p>
		<template v-else>
			<form
				class="flex items-center gap-2"
				@submit.prevent="ask"
			>
				<input
					ref="field"
					v-model="question"
					type="text"
					class="min-h-tap min-w-0 flex-1 rounded-card border border-border-strong bg-surface px-3 placeholder:text-muted focus-visible:outline-2 focus-visible:outline-primary-text"
					placeholder="What is overdue in House?"
					aria-label="A question about your tasks"
					:maxlength="MAX_QUESTION"
					:readonly="asking || writing"
					autofocus
					autocomplete="off"
					enterkeyhint="search"
				>
				<MicButton
					v-if="canSay"
					:listening="listening"
					:writing="writing"
					:disabled="asking"
					@click="mic"
				/>
				<CButton
					look="primary"
					type="submit"
					:busy="asking"
					:disabled="!question.trim() || listening || writing"
				>
					Ask
				</CButton>
			</form>
			<p class="px-1 text-sm text-muted">
				It looks things up in the tasks you can see, and changes nothing. An answer can take half a minute.
			</p>
			<p
				v-if="listening || writing"
				class="px-1 text-muted"
				role="status"
				data-ai="listening"
			>
				{{ listening ? 'Listening. Tap the microphone again when you are done.' : 'Writing down what you said.' }}
			</p>
			<p
				v-else-if="asking"
				class="px-1 text-muted"
				role="status"
			>
				Looking it up…
			</p>
			<p
				v-else-if="problem"
				class="px-1 text-danger"
				role="alert"
			>
				{{ problem }}
			</p>
			<div
				v-else-if="reply"
				class="flex flex-col gap-3"
				data-ask="reply"
			>
				<p class="px-1 text-sm text-muted">
					{{ asked }}
				</p>
				<!-- As text, whatever the model wrote. -->
				<p
					class="whitespace-pre-line px-1"
					role="status"
					data-ask="answer"
				>
					{{ reply.text }}
				</p>
				<ul
					v-if="reply.times.length"
					class="flex flex-col"
					aria-label="The times this suggests"
				>
					<AskTime
						v-for="(time, at) in reply.times"
						:key="`${answered}-${at}`"
						:at="at"
						:label="when(time)"
						:suggested="reply.timesFor"
						:kept="kept[at]"
						:busy="adding.isPending.value"
						:can-keep="Boolean(inbox)"
						@add="named => add(at, named)"
						@open="opening"
					/>
				</ul>
				<p
					v-if="keptProblem"
					class="px-1 text-danger"
					role="alert"
				>
					{{ keptProblem }}
				</p>
				<ul
					v-if="reply.tasks.length"
					class="flex flex-col"
					aria-label="The tasks this is about"
				>
					<li
						v-for="task in reply.tasks"
						:key="task.id"
						:data-ask-task="task.id"
						class="border-b border-border"
					>
						<RouterLink
							:to="{name: 'task', params: {id: task.id}}"
							class="flex min-h-tap flex-col justify-center rounded-card px-1 py-1.5 hover:bg-primary-soft"
							@click="opening"
						>
							<span :class="task.done ? 'text-muted line-through' : ''">{{ task.title }}</span>
							<span class="text-sm text-muted">{{ under(task) }}</span>
						</RouterLink>
					</li>
				</ul>
				<p class="px-1 text-sm text-muted">
					Written by AI from your tasks. Check what matters.
				</p>
			</div>
			<!--
				What became of a task for a time of the answer before: said whatever
				shows now, the next answer or that there is none.
			-->
			<p
				v-if="late && late.id !== undefined"
				class="px-1 text-sm text-muted"
				role="status"
				data-ask-late
			>
				Added “{{ late.title }}” to your inbox, from the answer before.
				<RouterLink
					:to="{name: 'task', params: {id: late.id}}"
					class="font-medium text-primary-text underline"
					@click="opening"
				>
					Open
				</RouterLink>
			</p>
			<p
				v-if="late?.problem"
				class="px-1 text-danger"
				role="alert"
				data-ask-late-problem
			>
				{{ late.problem }}
			</p>
		</template>
	</div>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, ref, useTemplateRef} from 'vue'
import {RouterLink} from 'vue-router'
import {useSession} from '@/auth/session'
import {ApiProblem, sayProblem} from '@/client/problem'
import {type AnswerTask, askQuestion, NOT_WORKED_OUT, type Reply, useAi} from '@/client/queries/ai'
import {useAddTask} from '@/client/queries/tasks'
import AskTime from '@/components/ask/AskTime.vue'
import CButton from '@/components/ui/CButton.vue'
import MicButton from '@/components/ui/MicButton.vue'
import {dayIn, dayLabel, instantAt, minutesIn, timeIn} from '@/tasks/days'
import {useDictation} from '@/tasks/dictation'
import {useNow} from '@/tasks/now'

// A question about the person's tasks, answered by the server's language
// model, in the dialog every screen opens (AskDialog). The last answer is
// shown; nothing of it is kept.

/** The longest question the server takes. */
// The server's limit: ask.MaxQuestion.
const MAX_QUESTION = 500

/** `task`: a task of the answer is being opened. */
const emit = defineEmits<{task: []}>()

const {ready, known} = useAi()
const {zone, today} = useNow()
const field = useTemplateRef<HTMLInputElement>('field')

const question = ref('')
// The question the answer on screen is to.
const asked = ref('')
const reply = ref<Reply | null>(null)
const asking = ref(false)
const problem = ref('')

// A time the answer suggests can be kept: as a task in the inbox that is
// due then, for as long as the time is. Each time is a row that names its
// task (AskTime); `kept` are the tasks that were made, by their time.
const {user} = useSession()
const inbox = computed(() => user.value?.settings?.default_project_id || undefined)
const adding = useAddTask()
/** How many questions were answered: the times of each answer are rows of their own. */
const answered = ref(0)
/** How many questions were asked: a task is of the answer that showed when its making began. */
let questions = 0
const kept = ref<Record<number, number>>({})
const keptProblem = ref('')
/** What became of a task for a time of the answer before the one that shows. */
const late = ref<{title: string, id?: number, problem?: string} | null>(null)

// A question keeps the model busy, which answers one at a time for
// everyone: one whose asker has closed the dialog is given up.
let gone = false
const leaving = new AbortController()
onBeforeUnmount(() => {
	gone = true
	leaving.abort()
})

// A question can be said: it goes after what the field has already, and is
// asked as soon as it is written down, as much of it as a question can be long.
const {can: canSay, listening, writing, mic} = useDictation({
	blocked: () => asking.value,
	says: text => {
		problem.value = text
	},
	heard: text => {
		question.value = [question.value.trim(), text].filter(Boolean).join(' ').slice(0, MAX_QUESTION)
		return ask()
	},
})

async function ask(): Promise<void> {
	const text = question.value.trim()
	if (!text || asking.value || listening.value || writing.value) {
		return
	}
	asking.value = true
	problem.value = ''
	late.value = null
	questions++
	try {
		const answer = await askQuestion(text, zone.value, leaving.signal)
		reply.value = answer
		answered.value++
		kept.value = {}
		keptProblem.value = ''
		asked.value = text
		question.value = ''
	} catch (error) {
		// The model made nothing of the question: it is there, and other words may do.
		problem.value = error instanceof ApiProblem && error.code === NOT_WORKED_OUT
			? 'I couldn\'t work that out. Try asking another way.'
			: sayProblem(error, 'That couldn\'t be answered.')
	} finally {
		asking.value = false
		if (!gone) {
			field.value?.focus()
		}
	}
}

/**
 * A task of the answer is being opened here: not by a click that opens it
 * elsewhere (a new tab, a new window), which the link leaves to the browser.
 */
function opening(event: MouseEvent): void {
	if (event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) {
		emit('task')
	}
}

/** A time as it is said: its day, and from when to when. */
function when(time: {start: Date, end: Date}): string {
	const day = dayLabel(dayIn(time.start, zone.value), today.value)
	return `${day}, ${timeIn(time.start, zone.value)} to ${timeIn(time.end, zone.value)}`
}

/**
 * Makes the task that keeps a time: in the inbox, due when the time starts,
 * until it ends. Another question can be answered meanwhile: what became of
 * the task is then said beside the new answer, and not of one of its times.
 */
async function add(at: number, named: string): Promise<void> {
	const time = reply.value?.times[at]
	if (!time || !named || !inbox.value || adding.isPending.value) {
		return
	}
	keptProblem.value = ''
	// Another question was asked since: answered or not, this answer goes.
	const asked = questions
	const before = (): boolean => questions !== asked
	const untimed = `“${named}” was added, but its time of day couldn't be saved. Open it and set the time.`
	try {
		const {task, missed} = await adding.mutateAsync({
			list: inbox.value,
			title: named,
			due: {day: dayIn(time.start, zone.value), zone: zone.value, minutes: minutesIn(time.start, zone.value), instant: time.start},
			end: time.end,
		})
		if (before()) {
			late.value = {title: named, id: task.id, problem: missed.includes('day') ? untimed : undefined}
			return
		}
		if (task.id !== undefined) {
			kept.value = {...kept.value, [at]: task.id}
		}
		if (missed.includes('day')) {
			keptProblem.value = untimed
		}
	} catch (error) {
		if (before()) {
			late.value = {title: named, problem: `“${named}”, from the answer before, couldn't be added.`}
			return
		}
		keptProblem.value = sayProblem(error, 'The task couldn\'t be added.')
	}
}

/** What is under a task's title: its list, and when it is due or that it is done. */
function under(task: AnswerTask): string {
	const parts = [task.list]
	if (task.done) {
		parts.push('Done')
	} else if (task.due) {
		const day = dayLabel(task.due.day, today.value)
		parts.push(task.due.minutes === null ? day : `${day} ${timeIn(instantAt(task.due.day, task.due.minutes, zone.value), zone.value)}`)
	}
	return parts.filter(Boolean).join(' · ')
}
</script>
