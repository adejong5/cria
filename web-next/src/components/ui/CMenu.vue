<template>
	<div
		ref="root"
		class="relative inline-block"
		@keydown="onKey"
		@focusout="onFocusOut"
	>
		<button
			ref="trigger"
			type="button"
			class="inline-flex min-h-tap min-w-tap cursor-pointer items-center justify-center gap-2 rounded-control px-3 text-text hover:bg-surface-alt"
			aria-haspopup="menu"
			:aria-expanded="open"
			:aria-controls="open ? id : undefined"
			:aria-label="label"
			@click="toggle"
		>
			<slot>
				<svg
					viewBox="0 0 16 16"
					class="size-4"
					fill="currentColor"
					aria-hidden="true"
				>
					<circle
						cx="3"
						cy="8"
						r="1.5"
					/><circle
						cx="8"
						cy="8"
						r="1.5"
					/><circle
						cx="13"
						cy="8"
						r="1.5"
					/>
				</svg>
			</slot>
		</button>
		<ul
			v-if="open"
			:id="id"
			role="menu"
			:aria-label="label"
			class="absolute z-20 mt-1 min-w-44 rounded-card border border-border bg-surface p-1 shadow-lg"
			:class="align === 'end' ? 'right-0' : 'left-0'"
		>
			<li
				v-for="item in items"
				:key="item.id"
				role="none"
			>
				<button
					type="button"
					role="menuitem"
					tabindex="-1"
					class="flex min-h-tap w-full cursor-pointer items-center rounded-control px-3 text-left hover:bg-surface-alt focus:bg-surface-alt"
					:class="item.danger ? 'text-danger' : 'text-text'"
					@click="choose(item.id)"
				>
					{{ item.label }}
				</button>
			</li>
		</ul>
	</div>
</template>

<script setup lang="ts" generic="Id extends string">
import {nextTick, onBeforeUnmount, ref, useId, useTemplateRef} from 'vue'

/**
 * A button that opens a short list of things to do. The arrow keys move
 * through it, Home and End jump, Escape closes it and returns to the button.
 */
defineProps<{
	/** What the menu is for, for a screen reader: "More for this task". */
	label: string
	items: readonly {id: Id, label: string, danger?: boolean}[]
	/** Which edge of the button the list lines up with. */
	align?: 'start' | 'end'
}>()

const emit = defineEmits<{choose: [id: Id]}>()

const id = useId()
const open = ref(false)
const root = useTemplateRef<HTMLElement>('root')
const trigger = useTemplateRef<HTMLButtonElement>('trigger')

function entries(): HTMLElement[] {
	return Array.from(root.value?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])
}

async function show(last = false): Promise<void> {
	open.value = true
	// Only while open: a long list has a menu on every row.
	document.addEventListener('pointerdown', onPressElsewhere)
	await nextTick()
	entries().at(last ? -1 : 0)?.focus()
}

function hide(returnFocus: boolean): void {
	open.value = false
	document.removeEventListener('pointerdown', onPressElsewhere)
	if (returnFocus) {
		trigger.value?.focus()
	}
}

function toggle(): void {
	if (open.value) {
		hide(true)
	} else {
		void show()
	}
}

function choose(chosen: Id): void {
	hide(true)
	emit('choose', chosen)
}

function onKey(event: KeyboardEvent): void {
	if (!open.value) {
		if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
			event.preventDefault()
			void show(event.key === 'ArrowUp')
		}
		return
	}
	const all = entries()
	const at = all.indexOf(document.activeElement as HTMLElement)
	let to: number
	switch (event.key) {
		case 'Escape':
			event.preventDefault()
			event.stopPropagation()
			hide(true)
			return
		case 'ArrowDown':
			to = (at + 1) % all.length
			break
		case 'ArrowUp':
			to = (at - 1 + all.length) % all.length
			break
		case 'Home':
			to = 0
			break
		case 'End':
			to = all.length - 1
			break
		case 'Tab':
			// On to the next control, with the list out of the way.
			hide(false)
			return
		default:
			return
	}
	event.preventDefault()
	all[to]?.focus()
}

// Focus that moves to something outside the menu closes it. Focus that goes
// nowhere doesn't: some browsers report that for a click on a button, and
// the click on an entry must still arrive.
function onFocusOut(event: FocusEvent): void {
	if (open.value && event.relatedTarget instanceof Node && !root.value?.contains(event.relatedTarget)) {
		hide(false)
	}
}

// A press anywhere else closes it too.
function onPressElsewhere(event: PointerEvent): void {
	if (open.value && event.target instanceof Node && !root.value?.contains(event.target)) {
		hide(false)
	}
}

onBeforeUnmount(() => document.removeEventListener('pointerdown', onPressElsewhere))
</script>
