<template>
	<dialog
		ref="dialog"
		:aria-labelledby="id"
		class="m-auto w-[min(32rem,calc(100vw-2rem))] rounded-card border border-border bg-surface p-0 text-text shadow-xl backdrop:bg-scrim/45"
		:class="{'cria-side-panel': side}"
		@close="onClose"
		@cancel="onCancel"
		@keydown.esc="onEscape"
		@pointerdown="onPointerDown"
		@click="onClick"
	>
		<div class="flex max-h-[inherit] flex-col">
			<header class="flex items-center justify-between gap-3 px-5 pt-4">
				<h2
					:id="id"
					class="text-lg font-semibold"
				>
					{{ title }}
				</h2>
				<button
					type="button"
					class="-mr-2 inline-flex size-tap cursor-pointer items-center justify-center rounded-control text-muted hover:bg-surface-alt"
					aria-label="Close"
					@click="open = false"
				>
					<CloseIcon class="size-4" />
				</button>
			</header>
			<div class="relative min-h-0 flex-1 overflow-y-auto px-5 py-4">
				<slot />
			</div>
			<footer
				v-if="$slots.actions"
				class="flex flex-wrap justify-end gap-2 border-t border-border px-5 py-3"
			>
				<slot name="actions" />
			</footer>
		</div>
	</dialog>
</template>

<script setup lang="ts">
import CloseIcon from '@/components/ui/CloseIcon.vue'
import {onMounted, useId, useTemplateRef, watch} from 'vue'

/**
 * A dialog over the page, for a question or a short form. The browser's own
 * <dialog>: it keeps the keyboard inside, closes on Escape, and returns to
 * where the keyboard was.
 *
 * With `side` it is a panel at the right edge on a wide screen and a sheet
 * over the whole screen on a phone: the task panel.
 */
const props = defineProps<{
	title: string
	side?: boolean
	/** Escape and a click beside it don't close it: there is unsaved work in it. */
	stay?: boolean
}>()

const open = defineModel<boolean>('open', {default: false})

const id = useId()
const dialog = useTemplateRef<HTMLDialogElement>('dialog')

function sync(): void {
	const element = dialog.value
	if (!element) {
		return
	}
	if (open.value && !element.open) {
		element.showModal()
	} else if (!open.value && element.open) {
		element.close()
	}
}

watch(open, sync, {flush: 'post'})
onMounted(sync)

function onCancel(event: Event): void {
	if (props.stay) {
		event.preventDefault()
	}
}

// Refusing `cancel` is not enough: a browser lets a second Escape in a row
// close the dialog anyway. Without the key, it never comes to that.
function onEscape(event: KeyboardEvent): void {
	if (props.stay) {
		event.preventDefault()
	}
}

// And should the browser close it all the same, it is opened again: what is
// in it must not be lost.
function onClose(): void {
	if (props.stay && open.value) {
		dialog.value?.showModal()
		return
	}
	open.value = false
}

// A click beside the dialog, on the backdrop, closes it. The browser gives
// such a click to the dialog element itself, but also one on the dialog's
// own empty space (a side panel is as tall as the window, its content often
// is not): so it is where the click lands that says it. And only when the
// press began beside it too: a drag that selects text in a field and ends
// beside the dialog is not a wish to close it.
let pressedBeside = false

function beside(event: MouseEvent): boolean {
	const element = dialog.value
	if (!element || event.target !== element) {
		return false
	}
	const box = element.getBoundingClientRect()
	return event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom
}

function onPointerDown(event: PointerEvent): void {
	pressedBeside = beside(event)
}

function onClick(event: MouseEvent): void {
	const close = pressedBeside && beside(event)
	pressedBeside = false
	if (close && !props.stay) {
		open.value = false
	}
}
</script>

<style scoped>
/* The browser's own rule hides a closed dialog; nothing here may undo that. */
dialog[open] {
	/* Centred on the whole screen: the larger inset is left out twice, so
	   that the dialog is clear of the system's bars at both ends. */
	max-height: calc(100dvh - 2rem - 2 * max(env(safe-area-inset-top), env(safe-area-inset-bottom)));
}

.cria-side-panel[open] {
	margin: 0 0 0 auto;
	width: min(30rem, 100vw);
	height: 100dvh;
	max-height: 100dvh;
	border-radius: 0;
	border-width: 0 0 0 1px;
	/* As tall as the screen, so it keeps clear of the system's bars itself. */
	padding-top: env(safe-area-inset-top);
	padding-bottom: env(safe-area-inset-bottom);
}

/* Inside that padding, not the height the dialog itself may have. */
.cria-side-panel[open] > div {
	max-height: 100%;
}

@media (max-width: 767px) {
	.cria-side-panel[open] {
		width: 100vw;
		max-width: 100vw;
		border-width: 0;
	}
}
</style>
