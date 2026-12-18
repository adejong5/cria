<template>
	<div class="flex flex-col gap-1">
		<span
			:id="id"
			class="text-sm font-medium"
		>Notes</span>
		<template v-if="writes">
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
		<template v-else>
			<!-- eslint-disable vue/no-v-html -- made safe by safeHtml: see notes/html.ts -->
			<div
				v-if="hasText(modelValue)"
				class="cria-notes cria-notes-shown"
				:aria-labelledby="id"
				data-notes="shown"
				v-html="safe"
			/>
			<!-- eslint-enable vue/no-v-html -->
			<p
				v-else
				class="text-muted"
			>
				None
			</p>
			<p
				v-if="mayWrite"
				class="text-sm text-muted"
				data-notes="foreign"
			>
				These notes have something in them that Cria's editor can't hold, like a table or an image.
				<a
					:href="classic"
					class="text-primary-text underline"
				>Change them in the classic app</a>.
			</p>
		</template>
	</div>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, useId, watch} from 'vue'
import {TaskItem, TaskList} from '@tiptap/extension-list'
import StarterKit from '@tiptap/starter-kit'
import {EditorContent, useEditor} from '@tiptap/vue-3'
import {editable, hasText, safeHtml} from '@/notes/html'

/**
 * A task's notes: rich text, stored as the classic app stores it. Saved
 * when the keyboard leaves them, a moment after the last key, and when the
 * panel closes.
 *
 * Notes with something this editor can't hold (a table, an image, a
 * mention, written in the classic app) are shown, not edited: saved from
 * here, they would lose it.
 */
const props = defineProps<{
	/** The notes as the server has them. */
	modelValue: string
	mayWrite: boolean
	/** The task in the classic app, for notes that can only be changed there. */
	classic: string
}>()

const emit = defineEmits<{save: [html: string]}>()

const id = useId()
const writes = computed(() => props.mayWrite && editable(props.modelValue))
const safe = computed(() => safeHtml(props.modelValue))

/**
 * The notes as the server has them, the way the editor writes them: what
 * it writes of notes it hasn't changed can differ from how they came, and
 * only a change made here is saved.
 */
let saved = ''
/** What was last sent from here: it comes back as the server's, and is no news. */
let sent: string | undefined
let later: ReturnType<typeof setTimeout> | undefined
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

const editor = useEditor({
	content: props.modelValue,
	editable: true,
	extensions: [
		StarterKit.configure({link: {openOnClick: false, HTMLAttributes: {rel: 'noopener noreferrer nofollow', target: '_blank'}}}),
		TaskList,
		Item.configure({nested: true}),
	],
	editorProps: {
		attributes: {
			'role': 'textbox',
			'aria-multiline': 'true',
			'aria-labelledby': id,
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
	const html = now()
	if (!editor.value || html === saved) {
		return
	}
	saved = html
	sent = html
	emit('save', html)
}

// The notes changed elsewhere: shown, unless they are being written here.
watch(() => props.modelValue, html => {
	const held = editor.value
	if (!held || html === sent || held.isFocused || later !== undefined) {
		return
	}
	held.commands.setContent(html, {emitUpdate: false})
	saved = now()
})

const tools = computed(() => {
	const held = editor.value
	const chain = () => held!.chain().focus()
	return [
		{id: 'bold', label: 'Bold', text: 'B', look: 'font-bold', active: 'bold', run: () => chain().toggleBold().run()},
		{id: 'italic', label: 'Italic', text: 'I', look: 'italic', active: 'italic', run: () => chain().toggleItalic().run()},
		{id: 'bullets', label: 'Bulleted list', text: '•', look: '', active: 'bulletList', run: () => chain().toggleBulletList().run()},
		{id: 'numbers', label: 'Numbered list', text: '1.', look: '', active: 'orderedList', run: () => chain().toggleOrderedList().run()},
		{id: 'checks', label: 'Checklist', text: '☑', look: '', active: 'taskList', run: () => chain().toggleTaskList().run()},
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
