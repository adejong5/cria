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
/** What is on a toast and keeps it: the pointer, the keyboard, or both. */
export type Holder = 'pointer' | 'keyboard'
const holders = new Map<number, Set<Holder>>()
let last = 0

function time(toast: Toast): number {
	return toast.action ? TOAST_TIME_WITH_ACTION : TOAST_TIME
}

/**
 * Keeps a toast for as long as the pointer or the keyboard is on it: nobody
 * on their way to its button loses it to the clock.
 */
function hold(id: number, by: Holder): void {
	if (!toasts.value.some(toast => toast.id === id)) {
		return
	}
	holders.set(id, (holders.get(id) ?? new Set()).add(by))
	clearTimeout(timers.get(id))
	timers.delete(id)
}

/**
 * Lets a held toast go away again, after its whole time, once neither the
 * pointer nor the keyboard is on it any more.
 */
function release(id: number, by: Holder): void {
	const held = holders.get(id)
	held?.delete(by)
	if (held && held.size > 0) {
		return
	}
	const toast = toasts.value.find(candidate => candidate.id === id)
	if (toast && !timers.has(id)) {
		timers.set(id, setTimeout(() => dismiss(id), time(toast)))
	}
}

function dismiss(id: number): void {
	clearTimeout(timers.get(id))
	timers.delete(id)
	holders.delete(id)
	toasts.value = toasts.value.filter(toast => toast.id !== id)
}

function show(text: string, options: {problem?: boolean, action?: Toast['action']} = {}): number {
	const id = ++last
	const toast: Toast = {id, text, problem: options.problem ?? false, action: options.action}
	toasts.value = [...toasts.value, toast]
	timers.set(id, setTimeout(() => dismiss(id), time(toast)))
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
	return {toasts: readonly(toasts), show, dismiss, act, hold, release}
}
