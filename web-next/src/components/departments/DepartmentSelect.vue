<template>
	<!--
		Only while it is being used has it every department in it: until then
		it says its own, so that a long list isn't hundreds of them over. It
		keeps that to itself: using one doesn't draw the other rows again.
	-->
	<select
		class="mt-1.5 min-h-tap max-w-[40%] shrink-0 self-start rounded-control border border-border-strong bg-surface px-2 text-sm text-text"
		:aria-label="`Department of ${item}`"
		:value="within.id"
		data-department-of
		@pointerdown="choosing = true"
		@focus="choosing = true"
		@blur="choosing = false"
		@change="emit('move', Number(($event.target as HTMLSelectElement).value))"
	>
		<option
			v-for="each in choosing ? [...departments, NONE] : [within]"
			:key="each.id"
			:value="each.id"
		>
			{{ each.title }}
		</option>
	</select>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {type Department, NONE} from '@/client/queries/departments'

/** The department of one item of a store, beside it: choosing another moves the item, in one gesture. */
defineProps<{
	/** The item's title. */
	item: string
	/** The department it is in, or the stand-in for none. */
	within: {id: number, title: string}
	departments: readonly Department[]
}>()
const emit = defineEmits<{move: [to: number]}>()

// It was touched, or has the keyboard. Not once it is left: its own department is enough to say then.
const choosing = ref(false)
</script>
