<template>
	<div
		ref="card"
		class="pointer-events-auto flex min-h-tap max-w-md items-center gap-3 rounded-card border bg-surface py-1 pl-4 pr-1 text-text shadow-lg"
		:class="toast.problem ? 'border-danger' : 'border-border'"
		@pointerenter="hold(toast.id, 'pointer')"
		@pointerleave="release(toast.id, 'pointer')"
		@focusin="onFocusIn"
		@focusout="release(toast.id, 'keyboard')"
	>
		<span class="py-2">{{ toast.text }}</span>
		<button
			v-if="toast.action"
			type="button"
			class="inline-flex min-h-tap cursor-pointer items-center rounded-control px-3 font-medium text-primary-text hover:bg-primary-soft"
			@click="act(toast.id)"
		>
			{{ toast.action.label }}
		</button>
		<button
			type="button"
			class="inline-flex size-tap cursor-pointer items-center justify-center rounded-control text-muted hover:bg-surface-alt"
			aria-label="Dismiss"
			@click="dismiss(toast.id)"
		>
			<svg
				viewBox="0 0 16 16"
				class="size-3.5"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				aria-hidden="true"
			>
				<path d="M3 3l10 10M13 3L3 13" />
			</svg>
		</button>
	</div>
</template>

<script setup lang="ts">
import {onBeforeUnmount, useTemplateRef} from 'vue'
import {type Toast, useToasts} from '@/components/ui/toasts'

const props = defineProps<{toast: Readonly<Toast>}>()

const {act, dismiss, hold, release} = useToasts()
const card = useTemplateRef<HTMLElement>('card')

// Where the keyboard was before it came to this toast. It goes back there
// when the toast goes away with the keyboard still on it: after Undo or
// Dismiss, the person is where they were, not at the top of the page.
let cameFrom: HTMLElement | null = null

function onFocusIn(event: FocusEvent): void {
	hold(props.toast.id, 'keyboard')
	const from = event.relatedTarget
	if (from instanceof HTMLElement && !card.value?.contains(from)) {
		cameFrom = from
	}
}

onBeforeUnmount(() => {
	if (card.value?.contains(document.activeElement) && cameFrom?.isConnected) {
		cameFrom.focus()
	}
})
</script>
