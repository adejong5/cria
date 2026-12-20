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
import type {SavedFilter} from '@/client/generated/types.gen'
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
// What it asks isn't among what the sidebar has: it is asked for each time the dialog opens (fill), and not otherwise.
const held = useSavedFilter(() => props.filter, false)

/** What the fields were last filled with: while they still say that, nothing has been typed. */
let put = {title: '', query: ''}

function show(from: {title: string, query: string}): void {
	put = from
	title.value = from.title
	query.value = from.query
}

const textOf = (filter: SavedFilter): FilterText => ({title: filter.title ?? '', query: filter.filters?.filter ?? ''})

/**
 * Starts from the filter as it is, each time it opens: a new one from
 * what it was given; one that is kept, from what is held of it, and then
 * from the server's answer, which is asked for anew (it may have been
 * changed elsewhere since). The answer leaves what the person has typed
 * meanwhile.
 */
async function fill(): Promise<void> {
	if (!open.value) {
		return
	}
	nameProblem.value = ''
	queryProblem.value = ''
	problem.value = ''
	if (props.filter === undefined) {
		show({title: props.start?.title ?? '', query: props.start?.query ?? 'done = false'})
	} else if (held.data.value) {
		show(textOf(held.data.value))
	}
	const shown = props.filter === undefined || held.data.value !== undefined
	await nextTick()
	name.value?.focus()
	if (props.filter !== undefined) {
		const now = (await held.refetch()).data
		if (open.value && now && title.value === put.title && query.value === put.query) {
			show(textOf(now))
		}
		if (open.value && !shown) {
			// The first time, the fields are only there now.
			await nextTick()
			name.value?.focus()
		}
	}
}
// Each time it opens (it can be made already open).
watch(open, fill, {immediate: true})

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
