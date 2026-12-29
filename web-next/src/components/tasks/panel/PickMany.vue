<template>
	<div class="flex flex-col gap-1">
		<span
			:id="id"
			class="text-sm font-medium"
		>{{ label }}</span>
		<ul
			v-if="chosenOptions.length"
			class="flex flex-wrap gap-1.5"
			:aria-labelledby="id"
			data-picked
		>
			<li
				v-for="option in chosenOptions"
				:key="option.id"
			>
				<CChip
					:remove-label="`Remove ${option.label}`"
					@remove="emit('toggle', option.id, false)"
				>
					<span
						v-if="option.colour"
						class="size-2 shrink-0 rounded-full"
						:style="{background: option.colour}"
						aria-hidden="true"
					/>
					{{ option.label }}
				</CChip>
			</li>
		</ul>
		<details
			ref="details"
			class="group"
			@toggle="onToggle"
			@keydown.esc="onEscape"
		>
			<summary class="inline-flex min-h-9 cursor-pointer list-none items-center rounded-control px-2 text-sm text-primary-text hover:bg-primary-soft [&::-webkit-details-marker]:hidden">
				{{ chosenOptions.length ? change : add }}
			</summary>
			<div class="mt-1 flex flex-col gap-1 rounded-card border border-border bg-surface p-2">
				<input
					v-if="creates || options.length > 7"
					ref="filter"
					v-model="typed"
					type="search"
					class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text placeholder:text-muted"
					:placeholder="creates ? 'Find or create' : 'Find'"
					:aria-label="creates ? `Find or create: ${label}` : `Find: ${label}`"
					@keydown.enter="onEnter"
				>
				<p
					v-if="loading"
					class="px-2 py-1 text-sm text-muted"
					role="status"
				>
					Loading…
				</p>
				<p
					v-else-if="problem"
					class="px-2 py-1 text-sm text-danger"
					role="alert"
				>
					{{ problem }}
				</p>
				<ul
					v-else
					class="relative flex max-h-56 flex-col overflow-y-auto"
					:aria-labelledby="id"
				>
					<li
						v-for="option in found"
						:key="option.id"
					>
						<label class="flex min-h-tap cursor-pointer items-center gap-3 rounded-control px-2 hover:bg-surface-alt">
							<input
								type="checkbox"
								class="size-4 accent-primary"
								:checked="chosen.includes(option.id)"
								@change="emit('toggle', option.id, ($event.target as HTMLInputElement).checked)"
							>
							<span
								v-if="option.colour"
								class="size-2 shrink-0 rounded-full"
								:style="{background: option.colour}"
								aria-hidden="true"
							/>
							<span class="min-w-0 break-words">{{ option.label }}</span>
						</label>
					</li>
					<li
						v-if="!found.length && !canCreate"
						class="px-2 py-1 text-sm text-muted"
					>
						{{ options.length ? 'Nothing found.' : none }}
					</li>
				</ul>
				<button
					v-if="canCreate"
					type="button"
					class="flex min-h-tap cursor-pointer items-center rounded-control px-2 text-left text-primary-text hover:bg-primary-soft"
					data-create
					@click="create"
				>
					Create “{{ typed.trim() }}”
				</button>
			</div>
		</details>
	</div>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, useId, useTemplateRef} from 'vue'
import CChip from '@/components/ui/CChip.vue'
import {composing} from '@/keys'

export interface Option {
	id: number
	label: string
	/** A CSS colour, shown as a dot. */
	colour?: string
}

/**
 * Several of many: a task's labels, the people it is given to. What is
 * chosen shows as chips; the choices fold out under them, with a line to
 * find one among many, and where it is said, to make a new one.
 */
const props = defineProps<{
	label: string
	/** What the fold says while nothing is chosen, and once something is. */
	add: string
	change: string
	/** What is said when there is nothing to choose from. */
	none: string
	options: readonly Option[]
	chosen: readonly number[]
	/** What is chosen and isn't among the options (any more): shown all the same. */
	others?: readonly Option[]
	creates?: boolean
	loading?: boolean
	problem?: string
}>()

const emit = defineEmits<{
	toggle: [id: number, on: boolean]
	create: [title: string]
	/** The choices were folded out: what they are is asked for from then on. */
	opened: []
}>()

const id = useId()
const typed = ref('')
const details = useTemplateRef<HTMLDetailsElement>('details')
const filter = useTemplateRef<HTMLInputElement>('filter')

const chosenOptions = computed(() => props.chosen.flatMap(each =>
	props.options.find(option => option.id === each) ?? props.others?.find(option => option.id === each) ?? []))

const found = computed(() => {
	const wanted = typed.value.trim().toLowerCase()
	return wanted ? props.options.filter(option => option.label.toLowerCase().includes(wanted)) : props.options
})

const canCreate = computed(() => {
	const wanted = typed.value.trim().toLowerCase()
	return props.creates === true && wanted !== '' && !props.loading && !props.problem
		&& !props.options.some(option => option.label.toLowerCase() === wanted)
})

function create(): void {
	emit('create', typed.value.trim())
	typed.value = ''
}

// Enter takes the one thing the line leaves: the only choice found, or a new one.
function onEnter(event: KeyboardEvent): void {
	// An Enter that takes what an input method offers is still writing the line.
	if (composing(event)) {
		return
	}
	event.preventDefault()
	if (canCreate.value) {
		create()
	} else if (found.value.length === 1) {
		const only = found.value[0]!
		emit('toggle', only.id, !props.chosen.includes(only.id))
		typed.value = ''
	}
}

// Escape takes back the last thing done here: what was typed, then the
// folding out. It is this field's, and doesn't close the task as well.
function onEscape(event: KeyboardEvent): void {
	if (composing(event) || !details.value?.open) {
		return
	}
	event.preventDefault()
	if (typed.value) {
		typed.value = ''
		return
	}
	details.value.open = false
	details.value.querySelector('summary')?.focus()
}

async function onToggle(): Promise<void> {
	if (details.value?.open) {
		emit('opened')
		await nextTick()
		filter.value?.focus()
	}
}
</script>
