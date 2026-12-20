<template>
	<CDialog
		v-model:open="open"
		:title="filter === undefined ? 'New filter' : 'Edit filter'"
		:stay="busy"
	>
		<p
			v-if="held.isError.value"
			class="text-danger"
			role="alert"
		>
			{{ sayProblem(held.error.value, 'The filter couldn\'t be loaded.') }}
		</p>
		<p
			v-else-if="filter !== undefined && !held.data.value"
			class="text-muted"
			role="status"
		>
			Loading…
		</p>
		<form
			v-else
			:id="id"
			class="flex flex-col gap-5"
			novalidate
			@submit.prevent="save"
		>
			<CTextField
				ref="name"
				v-model="title"
				label="Name"
				required
				:error="nameProblem"
			/>
			<div class="flex flex-col gap-1">
				<label
					:for="id + '-query'"
					class="text-sm font-medium"
				>Shows tasks where</label>
				<textarea
					:id="id + '-query'"
					v-model="query"
					rows="3"
					class="rounded-control border border-border-strong bg-surface px-3 py-2 font-mono text-sm text-text"
					spellcheck="false"
					autocapitalize="off"
					:aria-invalid="queryProblem ? true : undefined"
					:aria-describedby="`${id}-help${queryProblem ? ` ${id}-problem` : ''}`"
					data-filter-query
				/>
				<p
					v-if="queryProblem"
					:id="id + '-problem'"
					class="text-sm text-danger"
					role="alert"
				>
					{{ queryProblem }}
				</p>
				<p
					:id="id + '-help'"
					class="text-sm text-muted"
				>
					For example <code>done = false &amp;&amp; priority &gt;= 3</code> or <code>done = false &amp;&amp; due_date &lt; now/d+7d</code>. The same words as in the classic app's filters.
				</p>
			</div>
			<p
				v-if="problem"
				class="text-sm text-danger"
				role="alert"
				data-filter-problem
			>
				{{ problem }}
			</p>
		</form>

		<template #actions>
			<CButton @click="open = false">
				Cancel
			</CButton>
			<CButton
				look="primary"
				type="submit"
				:form="id"
				:busy="busy"
				:disabled="filter !== undefined && !held.data.value"
			>
				{{ filter === undefined ? 'Create' : 'Save' }}
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {nextTick, ref, useId, useTemplateRef, watch} from 'vue'
import {useRouter} from 'vue-router'
import {ApiProblem, sayProblem} from '@/client/problem'
import {type FilterText, useFilterChanges, useSavedFilter} from '@/client/queries/filters'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import CTextField from '@/components/ui/CTextField.vue'

// Making a saved filter, or changing one: its name, and what it asks, in
// the server's own filter language. The server reads it before keeping
// it, and what it says about one it can't read is shown under the field.

const props = defineProps<{
	/** The saved filter to change, by its id. Without one, a new filter is made. */
	filter?: number
	/** What a new filter starts from: a list as it is narrowed now. */
	start?: FilterText
}>()

const router = useRouter()

const open = defineModel<boolean>('open', {default: false})

const id = useId()
const name = useTemplateRef<InstanceType<typeof CTextField>>('name')
const title = ref('')
const query = ref('')
const nameProblem = ref('')
const queryProblem = ref('')
/** What went wrong that is about neither field. */
const problem = ref('')
const busy = ref(false)

const changes = useFilterChanges()
// What it asks isn't among what the sidebar has: it is asked for when the dialog opens.
const held = useSavedFilter(() => props.filter, open)

/** Whether the fields have been filled since it opened: what is typed after isn't written over. */
let filled = false

/**
 * Starts from the filter as it is: a new one from what it was given, one
 * that is kept once it is loaded. Once for each time it opens: the
 * filter being asked for again meanwhile (the window was looked at
 * again) leaves what the person has typed.
 */
async function fill(): Promise<void> {
	if (!open.value) {
		filled = false
		return
	}
	if (filled || (props.filter !== undefined && !held.data.value)) {
		return
	}
	filled = true
	title.value = props.filter === undefined ? props.start?.title ?? '' : held.data.value?.title ?? ''
	query.value = props.filter === undefined ? props.start?.query ?? 'done = false' : held.data.value?.filters?.filter ?? ''
	nameProblem.value = ''
	queryProblem.value = ''
	problem.value = ''
	await nextTick()
	name.value?.focus()
}
// Each time it opens (it can be made already open), and when the filter it opened for has arrived.
watch([open, () => held.data.value], fill, {immediate: true})

async function save(): Promise<void> {
	nameProblem.value = ''
	queryProblem.value = ''
	problem.value = ''
	const text = {title: title.value.trim(), query: query.value.trim()}
	if (!text.title) {
		nameProblem.value = 'Give the filter a name.'
		return
	}
	if (!text.query) {
		queryProblem.value = 'Say which tasks it shows.'
		return
	}
	busy.value = true
	try {
		if (props.filter !== undefined) {
			// One that is kept is changed, never made anew: not before it is loaded, either.
			const now = held.data.value
			if (!now) {
				problem.value = 'The filter isn\'t loaded yet. Try again in a moment.'
				return
			}
			await changes.save({...now, id: props.filter}, text)
		} else {
			const made = await changes.create(text)
			if (made !== undefined) {
				// A new filter is opened, to see what it finds.
				void router.push({name: 'filter', params: {id: made}})
			}
		}
		open.value = false
	} catch (error) {
		// What the server can't read (400) is about what the filter asks. What doesn't validate (422)
		// is about the name: of what is sent, only that has a length to keep to. Anything else is about neither.
		const said = sayProblem(error, 'The filter couldn\'t be saved. Try again.')
		if (error instanceof ApiProblem && error.status === 400) {
			queryProblem.value = said
		} else if (error instanceof ApiProblem && error.status === 422) {
			nameProblem.value = said
		} else {
			problem.value = said
		}
	} finally {
		busy.value = false
	}
}
</script>
