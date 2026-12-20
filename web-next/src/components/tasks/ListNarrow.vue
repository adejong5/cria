<template>
	<div class="flex flex-col gap-2">
		<div class="flex flex-wrap items-center justify-end gap-2 text-sm">
			<!-- Beside the button: the list's order (ListTasks). -->
			<slot />
			<CButton
				look="plain"
				:aria-expanded="shown"
				:aria-controls="id + '-panel'"
				data-narrow-toggle
				@click="shown = !shown"
			>
				Filter<template v-if="count">
					· {{ count }}
				</template>
			</CButton>
		</div>

		<div
			v-if="shown"
			:id="id + '-panel'"
			class="flex flex-col gap-4 rounded-card border border-border p-3 text-sm"
			role="group"
			aria-label="Filter this list"
			data-narrow
		>
			<fieldset v-if="labels.data.value?.length">
				<legend class="mb-1 font-medium">
					Labels
				</legend>
				<div class="flex flex-wrap gap-x-4 gap-y-1">
					<label
						v-for="label in labels.data.value"
						:key="label.id"
						class="flex min-h-tap cursor-pointer items-center gap-2"
					>
						<input
							type="checkbox"
							class="size-5 accent-(--cria-primary)"
							:checked="narrow.labels.includes(label.id)"
							:data-narrow-label="label.id"
							@change="toggleLabel(label.id, ($event.target as HTMLInputElement).checked)"
						>
						{{ label.title }}
					</label>
				</div>
			</fieldset>

			<div class="flex flex-wrap gap-4">
				<label class="flex flex-col gap-1">
					<span class="font-medium">Assigned to</span>
					<select
						class="min-h-tap rounded-card border border-border-strong bg-surface px-2"
						:value="narrow.person ?? ''"
						data-narrow-person
						@change="set({person: ($event.target as HTMLSelectElement).value || null})"
					>
						<option value="">
							Anyone
						</option>
						<option
							v-for="person in askable"
							:key="person.id"
							:value="person.username"
						>
							{{ person.name || person.username }}
						</option>
					</select>
				</label>
				<label class="flex flex-col gap-1">
					<span class="font-medium">Priority</span>
					<select
						class="min-h-tap rounded-card border border-border-strong bg-surface px-2"
						:value="narrow.level ?? ''"
						data-narrow-level
						@change="set({level: levelFrom(($event.target as HTMLSelectElement).value)})"
					>
						<option value="">
							Any
						</option>
						<option
							v-for="level in levels"
							:key="level.value"
							:value="level.value"
						>
							{{ level.label }}
						</option>
					</select>
				</label>
				<label class="flex flex-col gap-1">
					<span class="font-medium">Due</span>
					<select
						class="min-h-tap rounded-card border border-border-strong bg-surface px-2"
						:value="narrow.due ?? ''"
						data-narrow-due
						@change="set({due: dueFrom(($event.target as HTMLSelectElement).value)})"
					>
						<option value="">
							Any time
						</option>
						<option
							v-for="due in dueChoices"
							:key="due.value"
							:value="due.value"
						>
							{{ due.label }}
						</option>
					</select>
				</label>
			</div>

			<div class="flex flex-wrap items-center gap-2">
				<CButton
					:disabled="!count"
					data-narrow-clear
					@click="narrow = NOT_NARROWED"
				>
					Clear
				</CButton>
				<CButton
					look="plain"
					:disabled="!count"
					data-narrow-save
					@click="emit('save')"
				>
					Save as a filter…
				</CButton>
				<span class="text-muted">Nothing is kept unless you save it.</span>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import {computed, ref, useId} from 'vue'
import {useLabels} from '@/client/queries/labels'
import {useListPeople} from '@/client/queries/people'
import CButton from '@/components/ui/CButton.vue'
import {canAskFor, dueChoices, type DueWithin, type Narrow, narrowedBy, NOT_NARROWED} from '@/filters/narrow'
import type {Level} from '@/tasks/task'

/**
 * Narrows the list that is looked at: by label, by who a task is given
 * to, by priority and by when it is due. For now only: it is gone when
 * the list is left, unless it is saved as a filter.
 */
const props = defineProps<{
	/** The list, for the people its tasks can be given to. */
	list: number
}>()

const emit = defineEmits<{save: []}>()

const narrow = defineModel<Narrow>({required: true})

const id = useId()
const shown = ref(false)
const count = computed(() => narrowedBy(narrow.value))
// Asked for when the choices are first shown.
const everShown = computed(() => shown.value || count.value > 0)
const labels = useLabels(everShown)
const people = useListPeople(() => props.list, everShown)
// Only the people the server can be asked for by name (narrow.ts).
const askable = computed(() => (people.data.value ?? []).filter(person => canAskFor(person.username ?? '')))

const levels: readonly {value: Level, label: string}[] = [
	{value: 1, label: 'P1'},
	{value: 2, label: 'P2'},
	{value: 3, label: 'P3'},
	{value: 4, label: 'P4 · None'},
]

function set(part: Partial<Narrow>): void {
	narrow.value = {...narrow.value, ...part}
}

function toggleLabel(label: number, on: boolean): void {
	set({labels: on ? [...narrow.value.labels, label] : narrow.value.labels.filter(each => each !== label)})
}

function levelFrom(value: string): Level | null {
	return levels.find(level => String(level.value) === value)?.value ?? null
}

function dueFrom(value: string): DueWithin | null {
	return dueChoices.find(due => due.value === value)?.value ?? null
}
</script>
