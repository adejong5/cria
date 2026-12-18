<template>
	<CDialog
		v-model:open="open"
		:title="list ? 'Edit list' : 'New list'"
		:stay="busy"
	>
		<form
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
				:error="problem"
			/>

			<fieldset>
				<legend class="mb-2 text-sm font-medium">
					Colour
				</legend>
				<div class="flex flex-wrap gap-0.5">
					<label
						v-for="colour in colours"
						:key="colour.hex"
						class="inline-flex size-tap cursor-pointer items-center justify-center rounded-full has-checked:bg-surface-alt has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-primary-text"
						:title="colour.name"
					>
						<input
							v-model="hex"
							type="radio"
							:name="id + '-colour'"
							class="sr-only"
							:value="colour.hex"
							:aria-label="colour.name"
						>
						<span
							class="size-6 rounded-full border-2 border-border-strong"
							:style="{background: cssColour(colour.hex), borderColor: hex === colour.hex ? 'currentColor' : undefined}"
							aria-hidden="true"
						/>
					</label>
				</div>
			</fieldset>

			<!-- Only someone with the say over a list may put it into another group. -->
			<div
				v-if="mayRegroup"
				class="flex flex-col gap-1"
			>
				<label
					:for="id + '-group'"
					class="text-sm font-medium"
				>In group</label>
				<select
					:id="id + '-group'"
					v-model="parent"
					class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
				>
					<option :value="null">
						None
					</option>
					<option
						v-if="hiddenGroup !== null"
						:value="hiddenGroup"
					>
						A group that isn't shared with you
					</option>
					<option
						v-for="group in groups"
						:key="group.id"
						:value="group.id"
					>
						{{ group.label }}
					</option>
				</select>
				<p class="text-sm text-muted">
					A list with lists inside it is a group.
				</p>
			</div>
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
			>
				{{ list ? 'Save' : 'Create' }}
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, useId, useTemplateRef, watch} from 'vue'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {sayProblem} from '@/client/problem'
import {CAN_ADMIN, CAN_WRITE, placed, useCreateList, useSaveList} from '@/client/queries/lists'
import {colourName, cssColour, listColours} from '@/lists/colours'
import {findNode, type List, type ListNode, placeAt, rowsOf} from '@/lists/tree'

// Making a list, or changing one: its name, its colour and the group it is in.

const props = defineProps<{
	/** The list to change. Without one, a new list is made. */
	list?: List
	/** The group a new list starts in. */
	startIn?: number | null
	tree: readonly ListNode[]
}>()

const emit = defineEmits<{created: [list: List]}>()

const open = defineModel<boolean>('open', {default: false})

const id = useId()
const name = useTemplateRef<InstanceType<typeof CTextField>>('name')
const title = ref('')
const hex = ref('')
const parent = ref<number | null>(null)
/** The group it was in when the dialog opened. */
const before = ref<number | null>(null)
const problem = ref('')

const create = useCreateList()
const change = useSaveList()
const busy = computed(() => create.isPending.value || change.isPending.value)
const mayRegroup = computed(() => !props.list || (props.list.max_permission ?? 0) >= CAN_ADMIN)

/** The colours to choose from, with "none" first, and the list's own when it has another. */
const colours = computed(() => {
	const own = (props.list?.hex_color ?? '').replace(/^#/, '').toUpperCase()
	const known = listColours.some(colour => colour.hex === own)
	return [
		{hex: '', name: 'No colour'},
		...listColours,
		...(own !== '' && !known && cssColour(own) ? [{hex: own, name: colourName(own)}] : []),
	]
})

/** The groups a list can go into: not itself, and nothing inside it. */
const groups = computed(() => {
	const self = props.list ? findNode(props.tree, props.list.id) : undefined
	return rowsOf(props.tree, new Set())
		.filter(row => row.node !== self && !(self && findNode(self.children, row.node.list.id)))
		// A new list needs the right to write to its group; moving one there needs the say over it.
		.filter(row => (row.node.list.max_permission ?? 0) >= (props.list ? CAN_ADMIN : CAN_WRITE))
		.map(row => ({id: row.node.list.id, label: ' '.repeat(row.depth) + (row.node.list.title ?? '')}))
})

/**
 * The group a shared list is in when this person can't see that group: it
 * has no name here, but it is where the list is, and the choice says so.
 */
const hiddenGroup = computed(() => before.value !== null && !findNode(props.tree, before.value) ? before.value : null)

// Each time it opens, it starts from the list as it is now.
watch(open, async now => {
	if (!now) {
		return
	}
	title.value = props.list?.title ?? ''
	hex.value = (props.list?.hex_color ?? '').replace(/^#/, '').toUpperCase()
	parent.value = (props.list ? props.list.parent_project_id : props.startIn) || null
	before.value = parent.value
	problem.value = ''
	await nextTick()
	name.value?.focus()
})

async function save(): Promise<void> {
	problem.value = ''
	if (!title.value.trim()) {
		problem.value = 'Give the list a name.'
		return
	}
	try {
		if (props.list) {
			// Put into another group, it goes to the end of it, as a list moved there any other way does.
			const place = parent.value === before.value ? null : placeAt(props.tree, props.list.id, parent.value, Infinity)
			// The group is the one chosen here, also for a list whose own group this person can't see.
			const moved = place ? {...placed(props.list, place).list, parent_project_id: parent.value ?? 0} : props.list
			await change.mutateAsync({list: {...moved, title: title.value.trim(), hex_color: hex.value}, regroups: place !== null})
		} else {
			const made = await create.mutateAsync({title: title.value.trim(), hex_color: hex.value, parent: parent.value})
			if (typeof made.id === 'number') {
				emit('created', {...made, id: made.id})
			}
		}
		open.value = false
	} catch (error) {
		problem.value = sayProblem(error, 'The list couldn\'t be saved. Try again.')
	}
}
</script>
