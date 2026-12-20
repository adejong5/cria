<template>
	<section class="mx-auto flex max-w-xl flex-col gap-4 px-4 py-8">
		<div class="flex items-center justify-between gap-3 px-1">
			<h1 class="text-2xl font-semibold">
				Labels
			</h1>
			<CButton
				ref="add"
				data-label-new
				@click="startNew"
			>
				New label
			</CButton>
		</div>

		<p
			v-if="labels.isError.value"
			class="px-1 text-danger"
			role="alert"
		>
			{{ sayProblem(labels.error.value, 'The labels couldn\'t be loaded.') }}
		</p>
		<p
			v-else-if="labels.isPending.value"
			class="px-1 text-muted"
			role="status"
		>
			Loading…
		</p>
		<EmptyState
			v-else-if="!sorted.length"
			title="No labels yet"
		>
			A label marks tasks that belong together, in whatever list they are. Make one here, or type one while adding a task.
		</EmptyState>
		<ul
			v-else
			ref="list"
			class="flex flex-col"
		>
			<li
				v-for="label in sorted"
				:key="label.id"
				:data-label="label.id"
				class="flex min-h-tap items-center gap-2 border-b border-border"
			>
				<RouterLink
					:to="{name: 'label', params: {id: label.id}}"
					class="flex min-h-tap min-w-0 flex-1 items-center gap-3 rounded-card px-1 hover:bg-primary-soft"
				>
					<span
						class="size-3 shrink-0 rounded-full"
						:class="cssColour(label.hex_color) ? '' : 'border border-border-strong'"
						:style="{background: cssColour(label.hex_color)}"
						aria-hidden="true"
					/>
					<span class="truncate">{{ label.title }}</span>
					<!-- Someone else's, seen on a task they share: theirs to change. -->
					<span
						v-if="!isOwn(label)"
						class="shrink-0 text-sm text-muted"
					>by {{ label.created_by?.name || label.created_by?.username || 'someone else' }}</span>
				</RouterLink>
				<CMenu
					v-if="isOwn(label)"
					:label="`More for ${label.title}`"
					:items="actions"
					align="end"
					@choose="act(label, $event)"
				/>
			</li>
		</ul>

		<LabelDialog
			v-model:open="editing"
			:label="edited"
			:taken="ownNames"
		/>
		<DeleteLabelDialog
			v-model:open="deleting"
			:label="deleted"
			@deleted="afterDelete"
		/>
	</section>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, shallowRef, useTemplateRef} from 'vue'
import {RouterLink} from 'vue-router'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {type KnownLabel, useLabels} from '@/client/queries/labels'
import DeleteLabelDialog from '@/components/labels/DeleteLabelDialog.vue'
import LabelDialog from '@/components/labels/LabelDialog.vue'
import CButton from '@/components/ui/CButton.vue'
import CMenu from '@/components/ui/CMenu.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import {byTitle} from '@/lists/byTitle'
import {cssColour} from '@/lists/colours'

// Every label the person can put on a task. Their own are made, renamed,
// recoloured and deleted here; someone else's, seen on a shared task, are
// only shown. A label opens the tasks that have it.

const {user} = useSession()
const labels = useLabels()
const list = useTemplateRef<HTMLElement>('list')
const add = useTemplateRef<InstanceType<typeof CButton>>('add')

const sorted = computed(() => [...labels.data.value ?? []].sort(byTitle))
// The server lets only the person who made a label change it.
const isOwn = (label: KnownLabel) => label.created_by?.id === user.value?.id
const ownNames = computed(() => sorted.value.filter(isOwn).map(label => label.title))

const actions = [{id: 'edit', label: 'Edit…'}, {id: 'delete', label: 'Delete…', danger: true}] as const

const editing = ref(false)
const edited = shallowRef<KnownLabel>()
const deleting = ref(false)
const deleted = shallowRef<KnownLabel>()

function startNew(): void {
	edited.value = undefined
	editing.value = true
}

function act(label: KnownLabel, action: 'edit' | 'delete'): void {
	if (action === 'edit') {
		edited.value = label
		editing.value = true
	} else {
		deleted.value = label
		deleting.value = true
	}
}

/** The row the keyboard was on is gone: it goes to the first that is left, or to "New label". */
async function afterDelete(): Promise<void> {
	await nextTick()
	const next = list.value?.querySelector<HTMLElement>('a') ?? (add.value?.$el as HTMLElement | undefined)
	next?.focus()
}
</script>
