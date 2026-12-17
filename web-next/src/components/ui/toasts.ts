import {readonly, ref} from 'vue'

export interface Toast {
	id: number
	text: string
	/** Something went wrong, and it is said at once. */
	problem: boolean
	/** A button on the toast: "Undo". */
	action?: {label: string, run: () => void}
}

/** How long a toast stays, and how long one with a button does. */
export const TOAST_TIME = 5000
export const TOAST_TIME_WITH_ACTION = 8000

const toasts = ref<Toast[]>([])
const timers = new Map<number, ReturnType<typeof setTimeout>>()
let last = 0

function dismiss(id: number): void {
	clearTimeout(timers.get(id))
	timers.delete(id)
	toasts.value = toasts.value.filter(toast => toast.id !== id)
}

function show(text: string, options: {problem?: boolean, action?: Toast['action']} = {}): number {
	const id = ++last
	toasts.value = [...toasts.value, {id, text, problem: options.problem ?? false, action: options.action}]
	timers.set(id, setTimeout(() => dismiss(id), options.action ? TOAST_TIME_WITH_ACTION : TOAST_TIME))
	return id
}

/** Runs a toast's button and takes the toast away. */
function act(id: number): void {
	const toast = toasts.value.find(candidate => candidate.id === id)
	dismiss(id)
	toast?.action?.run()
}

/**
 * Short messages at the edge of the screen that go away by themselves:
 * "Task completed", with an Undo. CToasts.vue shows them, once, in the layout.
 */
export function useToasts() {
	return {toasts: readonly(toasts), show, dismiss, act}
}
