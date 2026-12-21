<template>
	<CDialog
		v-model:open="open"
		:title="`${list ? 'Edit' : 'New'} ${what}`"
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

			<ColourField
				v-model="hex"
				:own="list?.hex_color"
			/>

			<p
				v-if="group && !list"
				class="text-sm text-muted"
			>
				A group holds lists. Tasks go into the lists.
			</p>

			<!-- Only someone with the say over a list may put it into another group. A group is in none. -->
			<div
				v-if="mayRegroup && !group"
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
						v-for="each in groups"
						:key="each.id"
						:value="each.id"
					>
						{{ each.label }}
					</option>
				</select>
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
import {digitsOf} from '@/lists/colours'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import ColourField from '@/components/ui/ColourField.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {sayProblem} from '@/client/problem'
import {CAN_ADMIN, CAN_WRITE, placed, useCreateGroup, useCreateList, useSaveList} from '@/client/queries/lists'
import {findNode, isGroup, type List, type ListNode, placeAt, rowsOf} from '@/lists/tree'

// Making a list or a group, or changing one: its name, its colour and,
// for a list, the group it is in.

const props = defineProps<{
	/** The list or group to change. Without one, a new one is made. */
	list?: List
	/** It is a group that is made or changed, not a list. */
	group?: boolean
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
const createGroup = useCreateGroup()
const change = useSaveList()
const busy = computed(() => create.isPending.value || createGroup.isPending.value || change.isPending.value)
const what = computed(() => props.group ? 'group' : 'list')
const mayRegroup = computed(() => !props.list || (props.list.max_permission ?? 0) >= CAN_ADMIN)

/**
 * The groups a list can go into. The list it is in now is among them when
 * that is no group (from before groups were told apart): it is where it is.
 */
const groups = computed(() => {
	const self = props.list ? findNode(props.tree, props.list.id) : undefined
	return rowsOf(props.tree, new Set())
		.filter(row => isGroup(row.node) || row.node.list.id === before.value)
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
	hex.value = digitsOf(props.list?.hex_color)
	parent.value = (props.list ? props.list.parent_project_id : props.startIn) || null
	before.value = parent.value
	problem.value = ''
	await nextTick()
	name.value?.focus()
})

async function save(): Promise<void> {
	problem.value = ''
	if (!title.value.trim()) {
		problem.value = `Give the ${what.value} a name.`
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
			const made = props.group
				? await createGroup.mutateAsync({title: title.value.trim(), hex_color: hex.value})
				: await create.mutateAsync({title: title.value.trim(), hex_color: hex.value, parent: parent.value})
			if (typeof made.id === 'number') {
				emit('created', {...made, id: made.id})
			}
		}
		open.value = false
	} catch (error) {
		problem.value = sayProblem(error, `The ${what.value} couldn't be saved. Try again.`)
	}
}
</script>
