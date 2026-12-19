<template>
	<div
		class="rounded-control border border-border-strong bg-surface focus-within:outline-2 focus-within:outline-primary-text"
		data-notes="editor"
	>
		<div
			class="flex flex-wrap gap-0.5 border-b border-border p-1"
			role="toolbar"
			aria-label="Format the notes"
		>
			<button
				v-for="tool in tools"
				:key="tool.id"
				type="button"
				class="inline-flex size-9 cursor-pointer items-center justify-center rounded-control text-sm text-muted hover:bg-surface-alt aria-pressed:bg-primary-soft aria-pressed:text-primary-text"
				:class="tool.look"
				:aria-label="tool.label"
				:title="tool.label"
				:aria-pressed="editor?.isActive(tool.active) ?? false"
				:disabled="!editor"
				@mousedown.prevent
				@click="tool.run()"
			>
				{{ tool.text }}
			</button>
		</div>
		<EditorContent
			:editor="editor"
			class="cria-notes"
		/>
	</div>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, watch} from 'vue'
import Link from '@tiptap/extension-link'
import {TaskItem, TaskList} from '@tiptap/extension-list'
import StarterKit from '@tiptap/starter-kit'
import {EditorContent, useEditor} from '@tiptap/vue-3'
import {linkable} from '@/notes/html'

/**
 * The editor of a task's notes: rich text, stored as the classic app
 * stores it. Saved when the keyboard leaves them, a moment after the last
 * key, and when the panel closes. Made only for notes it can hold
 * (TaskNotes).
 */
const props = defineProps<{
	/** The notes as the server has them. */
	modelValue: string
	/** The id of what names the notes, for a screen reader. */
	labelledBy: string
}>()

const emit = defineEmits<{save: [html: string]}>()

/**
 * The notes as the server has them, the way the editor writes them: what
 * it writes of notes it hasn't changed can differ from how they came, and
 * only a change made here is saved.
 */
let saved = ''
/** What was last sent from here: it comes back as the server's, and is no news. */
let sent: string | undefined
let later: ReturnType<typeof setTimeout> | undefined
/**
 * Notes that changed elsewhere while these were being written in: not
 * put under the keyboard, and shown when it leaves with nothing written.
 */
let waiting: string | undefined
/** How long after the last key the notes are saved. */
const IDLE = 1500

// The classic editor gives each item of a checklist an id, and finds a
// ticked box again by it: an item keeps the one it has.
const Item = TaskItem.extend({
	addAttributes() {
		return {
			...this.parent?.(),
			taskId: {
				default: null,
				parseHTML: (element: HTMLElement) => element.getAttribute('data-task-id'),
				renderHTML: (attributes: {taskId?: string | null}) => attributes.taskId ? {'data-task-id': attributes.taskId} : {},
			},
		}
	},
})

// Before the editor is made: what is registered first runs first when the
// panel closes, and the editor takes itself apart then.
onBeforeUnmount(() => save())

// A link is an address and nothing else: a class that came with pasted
// text isn't kept, and so isn't saved for others to be shown.
const PlainLink = Link.extend({
	addAttributes() {
		return Object.fromEntries(Object.entries(this.parent?.() ?? {}).filter(([name]) => name !== 'class'))
	},
})

const editor = useEditor({
	content: props.modelValue,
	editable: true,
	extensions: [
		StarterKit.configure({link: false}),
		// Only the addresses that notes edited here may link to (notes/html.ts):
		// a link to another kind, pasted in, stays as its text.
		PlainLink.configure({
			openOnClick: false,
			isAllowedUri: address => linkable(address),
			HTMLAttributes: {rel: 'noopener noreferrer nofollow', target: '_blank'},
		}),
		TaskList,
		Item.configure({nested: true}),
	],
	editorProps: {
		attributes: {
			'role': 'textbox',
			'aria-multiline': 'true',
			'aria-labelledby': props.labelledBy,
		},
	},
	onUpdate: () => {
		clearTimeout(later)
		later = setTimeout(save, IDLE)
	},
	onBlur: () => save(),
})

// As soon as there is an editor: what it makes of the notes it was given.
watch(editor, held => {
	if (held) {
		saved = now()
	}
}, {flush: 'sync'})

function now(): string {
	const held = editor.value
	if (!held || held.isDestroyed) {
		return saved
	}
	return held.isEmpty ? '' : held.getHTML()
}

function save(): void {
	clearTimeout(later)
	later = undefined
	const held = editor.value
	const html = now()
	if (!held || html === saved) {
		// Nothing was written here. What changed elsewhere meanwhile is shown
		// now: the next thing written is added to that, not to the old notes.
		if (held && !held.isDestroyed && waiting !== undefined) {
			show(waiting)
		}
		return
	}
	// Written here, and changed elsewhere meanwhile: what was written here is
	// the later of the two, and is what is kept.
	waiting = undefined
	saved = html
	sent = html
	emit('save', html)
}

function show(html: string): void {
	waiting = undefined
	editor.value?.commands.setContent(html, {emitUpdate: false})
	saved = now()
}

// The notes changed elsewhere: shown, unless they are being written here.
watch(() => props.modelValue, html => {
	const held = editor.value
	if (html === sent) {
		// Once: the same notes coming again later are someone else's change back to them.
		sent = undefined
		return
	}
	if (!held) {
		return
	}
	if (held.isFocused || later !== undefined) {
		waiting = html
		return
	}
	show(html)
})

const tools = computed(() => {
	// The editor is made a moment after the buttons: until then they do nothing.
	const chain = () => editor.value?.chain().focus()
	return [
		{id: 'bold', label: 'Bold', text: 'B', look: 'font-bold', active: 'bold', run: () => chain()?.toggleBold().run()},
		{id: 'italic', label: 'Italic', text: 'I', look: 'italic', active: 'italic', run: () => chain()?.toggleItalic().run()},
		{id: 'bullets', label: 'Bulleted list', text: '•', look: '', active: 'bulletList', run: () => chain()?.toggleBulletList().run()},
		{id: 'numbers', label: 'Numbered list', text: '1.', look: '', active: 'orderedList', run: () => chain()?.toggleOrderedList().run()},
		{id: 'checks', label: 'Checklist', text: '☑', look: '', active: 'taskList', run: () => chain()?.toggleTaskList().run()},
	]
})
</script>

<style>
.cria-notes .tiptap {
	min-height: 5.5rem;
	padding: 0.5rem 0.75rem;
	outline: none;
}

.cria-notes-shown {
	overflow-wrap: anywhere;
}

.cria-notes :is(p, ul, ol, pre, blockquote, h1, h2, h3, h4, h5, h6) {
	margin: 0 0 0.5rem;
}

.cria-notes :is(p, ul, ol, pre, blockquote):last-child {
	margin-bottom: 0;
}

.cria-notes :is(h1, h2, h3, h4, h5, h6) {
	font-weight: 600;
}

.cria-notes h1 {
	font-size: 1.25rem;
}

.cria-notes h2 {
	font-size: 1.125rem;
}

.cria-notes ul {
	list-style: disc;
	padding-left: 1.25rem;
}

.cria-notes ol {
	list-style: decimal;
	padding-left: 1.25rem;
}

.cria-notes ul[data-type='taskList'] {
	list-style: none;
	padding-left: 0;
}

.cria-notes li[data-type='taskItem'] {
	display: flex;
	gap: 0.5rem;
	align-items: flex-start;
}

.cria-notes li[data-type='taskItem'] > label {
	flex: none;
	margin-top: 0.2rem;
}

.cria-notes li[data-type='taskItem'] > div {
	flex: 1;
	min-width: 0;
}

.cria-notes a {
	color: var(--cria-primary-text);
	text-decoration: underline;
}

.cria-notes code {
	border-radius: 0.25rem;
	background: var(--cria-surface-alt);
	padding: 0 0.25rem;
	font-size: 0.875em;
}

.cria-notes pre {
	overflow-x: auto;
	border-radius: 0.5rem;
	background: var(--cria-surface-alt);
	padding: 0.5rem 0.75rem;
}

.cria-notes pre code {
	padding: 0;
}

.cria-notes blockquote {
	border-left: 3px solid var(--cria-border-strong);
	padding-left: 0.75rem;
	color: var(--cria-muted);
}
</style>
