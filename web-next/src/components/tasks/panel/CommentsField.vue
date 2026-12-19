<template>
	<section
		ref="root"
		class="flex flex-col gap-3"
		:aria-labelledby="uid + '-heading'"
		data-comments
	>
		<h3
			:id="uid + '-heading'"
			tabindex="-1"
			class="text-sm font-medium"
		>
			Comments
			<span
				v-if="comments.data.value?.length"
				class="font-normal text-muted"
			>{{ comments.data.value.length }}</span>
		</h3>

		<p
			v-if="comments.isError.value"
			class="text-sm text-danger"
			role="alert"
		>
			The comments couldn't be loaded.
			<CButton
				look="plain"
				@click="comments.refetch()"
			>
				Try again
			</CButton>
		</p>
		<p
			v-else-if="comments.isPending.value"
			class="text-sm text-muted"
		>
			Loading…
		</p>
		<p
			v-else-if="!comments.data.value?.length && !mayWrite"
			class="text-muted"
		>
			None
		</p>

		<ol
			v-if="comments.data.value?.length"
			class="flex flex-col gap-3"
		>
			<li
				v-for="each in shown"
				:id="`comment-${each.id}`"
				:key="each.id"
				tabindex="-1"
				class="flex flex-col gap-1 rounded-card border border-border px-3 py-2 focus-visible:outline-2 focus-visible:outline-primary-text"
				:class="each.id === linked ? 'border-primary-text bg-primary-soft' : ''"
				:data-comment="each.id"
			>
				<p class="flex flex-wrap items-baseline gap-x-2 text-sm">
					<span class="font-medium">{{ each.who }}</span>
					<time
						:datetime="each.created"
						class="text-muted"
					>{{ each.when }}</time>
					<span
						v-if="each.edited"
						class="text-muted"
					>(changed)</span>
				</p>

				<CommentBox
					v-if="changing?.id === each.id"
					v-model="changing.text"
					label="Your comment"
					action="Save"
					:people="people"
					:ready="peopleReady"
					:busy="changing.busy"
					cancels
					@send="saveChange"
					@cancel="leaveChange"
					@people="emit('people')"
				/>
				<template v-else>
					<!-- eslint-disable vue/no-v-html -- made safe by shownComment: see comments/text.ts -->
					<div
						class="cria-notes cria-notes-shown break-words"
						data-comment-body
						v-html="each.html"
					/>
					<!-- eslint-enable vue/no-v-html -->

					<div
						v-if="each.mine && mayWrite"
						class="-ml-2 flex flex-wrap items-center gap-1"
					>
						<template v-if="deleting === each.id">
							<span class="pl-2 text-sm">Delete this comment?</span>
							<CButton
								look="danger"
								:busy="busyDeleting"
								data-comment-delete-yes
								@click="remove(each.id)"
							>
								Delete
							</CButton>
							<CButton
								look="plain"
								:disabled="busyDeleting"
								@click="keep(each.id)"
							>
								Keep
							</CButton>
						</template>
						<template v-else>
							<CButton
								v-if="each.text !== null"
								look="plain"
								:aria-label="`Change your comment of ${each.when}`"
								data-comment-change
								@click="change(each.id, each.text)"
							>
								Change
							</CButton>
							<!-- Written in the classic app with more than text: changed here, it would lose that. -->
							<a
								v-else
								:href="classic"
								class="px-2 text-sm text-primary-text underline"
								data-comment-foreign
							>Change it in the classic app</a>
							<CButton
								look="plain"
								:aria-label="`Delete your comment of ${each.when}`"
								data-comment-delete
								@click="askDelete(each.id)"
							>
								Delete
							</CButton>
						</template>
					</div>
				</template>
			</li>
		</ol>

		<CommentBox
			v-if="mayWrite"
			v-model="text"
			label="Write a comment"
			action="Comment"
			:people="people"
			:ready="peopleReady"
			:busy="adding"
			data-comment-new
			@send="add"
			@people="emit('people')"
		/>
	</section>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, useId, useTemplateRef, watch} from 'vue'
import {useRoute} from 'vue-router'
import {sayProblem} from '@/client/problem'
import {useCommentChanges, useComments} from '@/client/queries/comments'
import CommentBox from '@/components/tasks/panel/CommentBox.vue'
import CButton from '@/components/ui/CButton.vue'
import {useToasts} from '@/components/ui/toasts'
import {asHtml, asText, type Mentionable, mentionsOf, shownComment} from '@/comments/text'
import {type Day, dayIn, dayLabel, timeIn} from '@/tasks/days'

/**
 * A task's comments, oldest first, and a place to write one. Comments
 * are written as plain text with mentions; one written in the classic
 * app with more than that is shown as it is, made safe. People change
 * and delete their own.
 */
const props = defineProps<{
	/** The task's id. */
	task: number
	/** Whether the person may change the task, which is what writing a comment takes. */
	mayWrite: boolean
	/** The person's own id: their comments are the ones they can change. */
	me: number | undefined
	/** The people who can see the task, once they are known: those an @ can name. */
	people: readonly Mentionable[]
	/** Whether the people are known, or couldn't be loaded. A comment that names someone waits for them. */
	peopleReady: boolean
	/** The time zone times are said in, and the day it is there. */
	zone: string
	today: Day
	/** The task in the classic app, for a comment that can only be changed there. */
	classic: string
}>()

const emit = defineEmits<{
	/** The people are wanted: someone is writing. */
	people: []
}>()

const uid = useId()
const root = useTemplateRef<HTMLElement>('root')
const route = useRoute()
const toasts = useToasts()
const comments = useComments(() => props.task)
const changes = useCommentChanges()

/**
 * What each comment says, made ready once: safe to show, and as the
 * text it was written as. Kept by what the comment says, for as long as
 * a comment says it: the day turning over, or one comment changing,
 * doesn't take all of them apart again.
 */
const ready = new Map<string, {html: string, text: string | null}>()
function readied(comment: string): {html: string, text: string | null} {
	let its = ready.get(comment)
	if (!its) {
		its = {html: shownComment(comment), text: asText(comment)}
		ready.set(comment, its)
	}
	return its
}
// What no comment says any more is let go.
watch(() => comments.data.value, all => {
	const still = new Set((all ?? []).map(each => each.comment ?? ''))
	for (const comment of [...ready.keys()]) {
		if (!still.has(comment)) {
			ready.delete(comment)
		}
	}
})

const shown = computed(() => (comments.data.value ?? []).map(each => {
	const at = each.created ? new Date(each.created) : null
	const mine = props.me !== undefined && each.author?.id === props.me
	const its = readied(each.comment ?? '')
	return {
		id: each.id,
		who: each.author?.name || each.author?.username || 'Someone',
		created: each.created,
		when: at && !Number.isNaN(at.getTime()) ? `${dayLabel(dayIn(at, props.zone), props.today)}, ${timeIn(at, props.zone)}` : '',
		// The server stamps both when it is written: only a later change counts.
		edited: Boolean(each.created && each.updated && Date.parse(each.updated) - Date.parse(each.created) > 1000),
		mine,
		html: its.html,
		// Only a person's own can be changed.
		text: mine ? its.text : null,
	}
}))

/** The keyboard goes to what took the place of the button it was on, which is gone. */
async function focusOn(selector: string): Promise<void> {
	await nextTick()
	root.value?.querySelector<HTMLElement>(selector)?.focus()
}

// A comment's own address: #comment-12, which a notification opens. It is
// brought into view once, when the comments are there.

const linked = computed(() => {
	const [, id] = /^#comment-(\d+)$/.exec(route.hash) ?? []
	return id ? Number(id) : null
})
let broughtTo: number | null = null
watch([linked, () => comments.data.value], async ([id, all]) => {
	if (id === null || id === broughtTo || !all?.some(each => each.id === id)) {
		return
	}
	broughtTo = id
	await nextTick()
	// Among this task's comments: not whatever else on the page has that id.
	const element = root.value?.querySelector<HTMLElement>(`[data-comment="${id}"]`)
	element?.scrollIntoView?.({block: 'center'})
	element?.focus({preventScroll: true})
}, {immediate: true})

// A new comment.

const text = ref('')
/** The task a comment is being sent for: another task's field, opened meanwhile, isn't held up by it. */
const sendingFor = ref<number | null>(null)
const adding = computed(() => sendingFor.value === props.task)

async function add(): Promise<void> {
	const task = props.task
	sendingFor.value = task
	try {
		await changes.add(task, asHtml(text.value, props.people))
		// Kept until the server has it: what was written isn't lost to a failure.
		// Not what was written since for another task, opened meanwhile.
		if (props.task === task) {
			text.value = ''
		}
	} catch (error) {
		toasts.show(sayProblem(error, 'The comment couldn\'t be sent.'), {problem: true})
	} finally {
		if (sendingFor.value === task) {
			sendingFor.value = null
		}
	}
}

// Changing and deleting one's own.

const changing = ref<{id: number, text: string, busy: boolean} | null>(null)

/** Begins a change to a comment, from the text it was written as. */
function change(id: number, as: string): void {
	changing.value = {id, text: as, busy: false}
	// The people it may name are asked for now: it can be saved without the keyboard ever being in it.
	emit('people')
	void focusOn(`[data-comment="${id}"] [data-comment-text]`)
}

function leaveChange(): void {
	const id = changing.value?.id
	changing.value = null
	void focusOn(`[data-comment="${id}"] [data-comment-change]`)
}

async function saveChange(): Promise<void> {
	const now = changing.value
	if (!now) {
		return
	}
	now.busy = true
	try {
		// The people it names already stay named, whoever is among the people now.
		const was = comments.data.value?.find(each => each.id === now.id)?.comment ?? ''
		await changes.edit(props.task, now.id, asHtml(now.text, [...props.people, ...mentionsOf(was)]))
		if (changing.value === now) {
			leaveChange()
		}
	} catch (error) {
		now.busy = false
		toasts.show(sayProblem(error, 'The comment couldn\'t be saved.'), {problem: true})
	}
}

const deleting = ref<number | null>(null)
const busyDeleting = ref(false)

function askDelete(id: number): void {
	deleting.value = id
	void focusOn(`[data-comment="${id}"] [data-comment-delete-yes]`)
}

function keep(id: number): void {
	deleting.value = null
	void focusOn(`[data-comment="${id}"] [data-comment-delete]`)
}

async function remove(id: number): Promise<void> {
	busyDeleting.value = true
	try {
		await changes.remove(props.task, id)
		deleting.value = null
		// The comment is gone, and the button with it: the keyboard goes to the comments' heading.
		void focusOn('h3')
	} catch (error) {
		toasts.show(sayProblem(error, 'The comment couldn\'t be deleted.'), {problem: true})
	} finally {
		busyDeleting.value = false
	}
}

// Another task in the same panel: nothing half-written is carried over.
watch(() => props.task, () => {
	text.value = ''
	changing.value = null
	deleting.value = null
	broughtTo = null
})
</script>
