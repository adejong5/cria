<template>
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
</template>

<script setup lang="ts">
import {computed, useId} from 'vue'
import {colourName, cssColour, listColours} from '@/lists/colours'

// Choosing the colour of a list or a label: one of the app's, or none.

const props = defineProps<{
	/** The colour the thing has now: offered too when it is none of the app's (set in the classic app). */
	own?: string
}>()

/** Six hex digits in capitals, or empty for no colour. */
const hex = defineModel<string>({default: ''})

const id = useId()

/** As a colour is kept here: its digits, in capitals. */
const digits = (colour: string | undefined) => (colour ?? '').replace(/^#/, '').toUpperCase()

/** The colours to choose from, with "none" first, and the thing's own when it has another. */
const colours = computed(() => {
	const own = digits(props.own)
	const known = listColours.some(colour => colour.hex === own)
	return [
		{hex: '', name: 'No colour'},
		...listColours,
		...(own !== '' && !known && cssColour(own) ? [{hex: own, name: colourName(own)}] : []),
	]
})
</script>
