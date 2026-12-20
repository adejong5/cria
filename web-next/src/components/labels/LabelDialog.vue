<template>
	<CDialog
		v-model:open="open"
		:title="label ? 'Edit label' : 'New label'"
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
				:own="label?.hex_color"
			/>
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
				{{ label ? 'Save' : 'Create' }}
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {nextTick, ref, useId, useTemplateRef, watch} from 'vue'
import {useQueryClient} from '@tanstack/vue-query'
import {sayProblem} from '@/client/problem'
import {type KnownLabel, makeLabel, useLabelChanges} from '@/client/queries/labels'
import {digitsOf} from '@/lists/colours'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import ColourField from '@/components/ui/ColourField.vue'
import CTextField from '@/components/ui/CTextField.vue'

// Making a label, or changing one: its name and its colour.

const props = defineProps<{
	/** The label to change. Without one, a new label is made. */
	label?: KnownLabel
	/** The names there are already, to say so before a second label of a name is made. */
	taken?: readonly string[]
}>()

const open = defineModel<boolean>('open', {default: false})

const id = useId()
const name = useTemplateRef<InstanceType<typeof CTextField>>('name')
const title = ref('')
const hex = ref('')
const problem = ref('')
const busy = ref(false)

const queries = useQueryClient()
const changes = useLabelChanges()

// Each time it opens, it starts from the label as it is now.
watch(open, async now => {
	if (!now) {
		return
	}
	title.value = props.label?.title ?? ''
	hex.value = digitsOf(props.label?.hex_color)
	problem.value = ''
	await nextTick()
	name.value?.focus()
})

const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase()

async function save(): Promise<void> {
	problem.value = ''
	const named = title.value.trim()
	if (!named) {
		problem.value = 'Give the label a name.'
		return
	}
	// Two of the person's own labels with one name can't be told apart where a label is typed.
	if (!(props.label && same(props.label.title, named)) && props.taken?.some(each => same(each, named))) {
		problem.value = 'You already have a label with this name.'
		return
	}
	busy.value = true
	try {
		if (props.label) {
			await changes.save(props.label, {title: named, colour: hex.value})
		} else {
			await makeLabel(queries, named, hex.value)
		}
		open.value = false
	} catch (error) {
		problem.value = sayProblem(error, 'The label couldn\'t be saved. Try again.')
	} finally {
		busy.value = false
	}
}
</script>
