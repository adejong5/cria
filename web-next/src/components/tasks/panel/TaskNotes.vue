<template>
	<div class="flex flex-col gap-1">
		<span
			:id="id"
			class="text-sm font-medium"
		>Notes</span>
		<NotesEditor
			v-if="writes"
			:model-value="modelValue"
			:labelled-by="id"
			@save="save"
		/>
		<template v-else>
			<!-- eslint-disable vue/no-v-html -- made safe by safeHtml: see notes/html.ts -->
			<div
				v-if="hasText(safe)"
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
import {computed, useId} from 'vue'
import NotesEditor from '@/components/tasks/panel/NotesEditor.vue'
import {editable, hasText, safeHtml} from '@/notes/html'

/**
 * A task's notes. Someone who may change the task gets an editor for
 * them. Notes with something that editor can't hold (a table, an image,
 * a mention, written in the classic app) are shown, not edited: saved
 * from here, they would lose it. So are the notes of a task that can
 * only be read. No editor is made for those.
 */
const props = defineProps<{
	/** The notes as the server has them. */
	modelValue: string
	mayWrite: boolean
	/** The task in the classic app, for notes that can only be changed there. */
	classic: string
}>()

const emit = defineEmits<{
	save: [html: string]
	/** What was written here and not saved, because the notes became ones the editor can't hold. */
	lost: [html: string]
}>()

const id = useId()

/**
 * What the editor has, on its way to the server. Not when the notes were
 * changed elsewhere meanwhile into something the editor can't hold: it is
 * being taken away then, and what it still had would write over them.
 */
function save(html: string): void {
	if (writes.value) {
		emit('save', html)
	} else {
		// Not thrown away without a word: the panel says so.
		emit('lost', html)
	}
}

const writes = computed(() => props.mayWrite && editable(props.modelValue))
// Made safe only where they are shown as they are: the editor takes in what its own rules hold.
// Whether there is anything to show is asked of that: an image alone shows as "[image]".
const safe = computed(() => writes.value ? '' : safeHtml(props.modelValue))
</script>
