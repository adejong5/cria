<template>
	<li class="flex min-h-tap items-center gap-2">
		<span class="min-w-0 flex-1 truncate">{{ name }}</span>
		<template v-if="mayChange">
			<select
				class="min-h-tap rounded-control border border-border-strong bg-surface px-2 text-sm text-text"
				:aria-label="`What ${spoken ?? name} may do`"
				:value="toRight(right)"
				:disabled="busy"
				@change="emit('change', toRight(($event.target as HTMLSelectElement).value))"
			>
				<option
					v-for="each in rights"
					:key="each.value"
					:value="each.value"
				>
					{{ each.label }}
				</option>
			</select>
			<button
				type="button"
				class="inline-flex size-tap shrink-0 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-surface-alt hover:text-text disabled:cursor-default disabled:opacity-50"
				:aria-label="`Stop sharing with ${spoken ?? name}`"
				:disabled="busy"
				@click="emit('stop')"
			>
				<CloseIcon />
			</button>
		</template>
		<span
			v-else
			class="shrink-0 text-sm text-muted"
		>{{ rightLabel(right) }}</span>
	</li>
</template>

<script setup lang="ts">
import CloseIcon from '@/components/ui/CloseIcon.vue'
import {type Right, rightLabel, rights, toRight} from '@/lists/rights'

/** One person or team a list is shared with: what they may do, and for someone who manages the list, changing that. */
defineProps<{
	name: string
	/** How it is named where the name stands alone, on a button: "the team Household". The name itself, if left out. */
	spoken?: string
	right: number | undefined
	/** Whether this row can be changed: by someone who manages the list, and only a row the server can be told of. */
	mayChange: boolean
	busy: boolean
}>()

const emit = defineEmits<{
	change: [right: Right]
	stop: []
}>()
</script>
