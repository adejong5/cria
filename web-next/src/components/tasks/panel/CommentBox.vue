<template>
	<form
		class="flex flex-col gap-2"
		@submit.prevent="send"
	>
		<div class="relative flex flex-col">
			<textarea
				ref="field"
				:value="modelValue"
				rows="2"
				role="combobox"
				aria-autocomplete="list"
				:aria-label="label"
				:aria-expanded="offered.length > 0"
				:aria-controls="uid + '-people'"
				:aria-activedescendant="offered.length ? `${uid}-person-${at}` : undefined"
				:aria-describedby="uid + '-hint'"
				:readonly="busy"
				:aria-busy="busy"
				class="field-sizing-content min-h-tap w-full resize-none rounded-control border border-border-strong bg-surface px-3 py-2 text-base text-text"
				data-comment-text
				@input="onInput"
				@keydown="onKey"
				@keyup="onKeyup"
				@click="look"
				@focus="emit('people')"
				@blur="offered = []"
			/>
			<!-- The people a name being written could be. -->
			<ul
				v-show="offered.length"
				:id="uid + '-people'"
				role="listbox"
				aria-label="People to mention"
				class="absolute inset-x-0 top-full z-10 mt-1 flex flex-col rounded-card border border-border bg-surface py-1 shadow-lg"
				data-mentions
			>
				<li
					v-for="(person, index) in offered"
					:id="`${uid}-person-${index}`"
					:key="person.username"
					role="option"
					:aria-selected="index === at"
					class="flex min-h-tap cursor-pointer items-center gap-2 px-3"
					:class="index === at ? 'bg-primary-soft' : ''"
					:data-mention="person.username"
					@mousedown.prevent="choose(person)"
				>
					<span>{{ person.name || person.username }}</span>
					<span
						v-if="person.name"
						class="text-sm text-muted"
					>@{{ person.username }}</span>
				</li>
			</ul>
		</div>
		<div class="flex flex-wrap items-center gap-2">
			<CButton
				type="submit"
				look="primary"
				:busy="busy"
				:disabled="!modelValue.trim() || waiting"
				data-comment-send
			>
				{{ action }}
			</CButton>
			<CButton
				v-if="cancels"
				look="plain"
				:disabled="busy"
				data-comment-cancel
				@click="emit('cancel')"
			>
				Cancel
			</CButton>
			<span
				:id="uid + '-hint'"
				class="text-sm text-muted"
			>Type @ to mention someone, which tells them.</span>
		</div>
	</form>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, useId, useTemplateRef} from 'vue'
import CButton from '@/components/ui/CButton.vue'
import {type Mentionable, mentionAt, suggested} from '@/comments/text'
import {composing} from '@/keys'

/**
 * Where a comment is written: plain text, with the people who can see
 * the task offered after an @. Enter makes a new line; Ctrl or ⌘ with
 * Enter sends, as the button does. While it is being sent it can't be
 * written in, and the keyboard stays in it: a field that is turned off
 * lets go of it.
 */
const props = defineProps<{
	modelValue: string
	/** The field's name, for someone who can't see it. */
	label: string
	/** What the button says: Comment, Save. */
	action: string
	people: readonly Mentionable[]
	busy?: boolean
	/** Whether it can be left without sending: a change to a comment. */
	cancels?: boolean
	/**
	 * Whether the people are known (or couldn't be loaded, and won't be).
	 * Until then, what names someone with an @ isn't sent: it would go as
	 * text, and tell no one.
	 */
	ready: boolean
}>()

const emit = defineEmits<{
	'update:modelValue': [text: string]
	send: []
	cancel: []
	/** The people are wanted: they are asked for only once someone is writing. */
	people: []
}>()

const uid = useId()
const field = useTemplateRef<HTMLTextAreaElement>('field')
const waiting = computed(() => !props.ready && props.modelValue.includes('@'))

/** The people offered for the name at the caret, and which of them the keyboard is on. */
const offered = ref<Mentionable[]>([])
const at = ref(0)
let lettersWere: string | undefined

function look(): void {
	const element = field.value
	const name = element && element.selectionStart === element.selectionEnd ? mentionAt(element.value, element.selectionStart) : null
	offered.value = name ? suggested(name.letters, props.people) : []
	// Other letters, other people: the keyboard is on the first of them again,
	// not on whoever is now where it was.
	if (name?.letters !== lettersWere) {
		at.value = 0
	}
	lettersWere = name?.letters
	at.value = Math.min(at.value, Math.max(0, offered.value.length - 1))
}

/** The keys that move the caret, which can put it in a name or take it out of one. */
const MOVES = ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End', 'PageUp', 'PageDown']

/**
 * Looks again once a key has moved the caret. Not after any other key:
 * the Escape that closed the offer would open it again, and what is
 * typed is looked at as it comes in.
 */
function onKeyup(event: KeyboardEvent): void {
	// Up and down move among the people while they are offered, not the caret.
	if (MOVES.includes(event.key) && !(offered.value.length && (event.key === 'ArrowUp' || event.key === 'ArrowDown'))) {
		look()
	}
}

function onInput(event: Event): void {
	emit('update:modelValue', (event.target as HTMLTextAreaElement).value)
	look()
}

/** Writes a person's name where one was being written, and leaves the caret after it. */
async function choose(person: Mentionable): Promise<void> {
	const element = field.value
	const name = element ? mentionAt(element.value, element.selectionStart) : null
	if (!element || !name) {
		return
	}
	const before = `${element.value.slice(0, name.from)}@${person.username} `
	emit('update:modelValue', before + element.value.slice(element.selectionStart).replace(/^ /, ''))
	offered.value = []
	await nextTick()
	element.focus()
	element.setSelectionRange(before.length, before.length)
}

function onKey(event: KeyboardEvent): void {
	// A key that goes to an input method putting text together isn't meant for this.
	if (composing(event)) {
		return
	}
	if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
		event.preventDefault()
		send()
		return
	}
	if (!offered.value.length) {
		if (event.key === 'Escape' && props.cancels) {
			// Leaves the change, not the task.
			event.preventDefault()
			event.stopPropagation()
			emit('cancel')
		} else if (event.key === 'Escape' && props.modelValue.trim()) {
			// Something is written and not sent: the task stays open, or it would be lost without a word.
			event.preventDefault()
			event.stopPropagation()
		}
		return
	}
	if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
		event.preventDefault()
		at.value = (at.value + (event.key === 'ArrowDown' ? 1 : offered.value.length - 1)) % offered.value.length
	} else if (event.key === 'Enter' || event.key === 'Tab') {
		event.preventDefault()
		void choose(offered.value[at.value]!)
	} else if (event.key === 'Escape') {
		// Only the offer is closed: not the panel, and not what was written.
		event.preventDefault()
		event.stopPropagation()
		offered.value = []
	}
}

function send(): void {
	if (props.modelValue.trim() && !props.busy && !waiting.value) {
		offered.value = []
		emit('send')
	}
}

defineExpose({focus: () => field.value?.focus()})
</script>
