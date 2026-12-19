import {ref} from 'vue'
import {onPersonChanged} from '@/auth/session'

/** A file on its way to a task. */
export interface Sending {
	key: number
	task: number
	name: string
	file: File
	/** How far it is: bytes sent, of how many. */
	sent: number
	of: number
	/** Whether it has begun: files go one after the other. */
	started: boolean
	stop: AbortController
}

/** Sends one file. It says how far it is on the entry itself, and says so itself when it fails. */
type Send = (each: Sending) => Promise<void>

// What is on its way, for the whole app and not for one open panel: a
// task that is closed while its files are still going keeps sending them,
// and shows them again, each with its Cancel, when it is opened again.

const queue = ref<Sending[]>([])
let keys = 0
let sends: Send | null = null
/** Told when a file is no longer on its way, whichever way that went: by whoever shows the task's files now. */
let ended: ((task: number) => void) | null = null

/**
 * One after the other: a server that keeps its data in one file
 * (SQLite) can't take two at once, and turns one of them down.
 */
function next(): void {
	const [first] = queue.value
	if (!first || first.started || !sends) {
		return
	}
	first.started = true
	void sends(first).catch(() => {}).finally(() => {
		queue.value = queue.value.filter(each => each.key !== first.key)
		ended?.(first.task)
		next()
	})
}

function stopAll(): void {
	queue.value.forEach(each => each.stop.abort())
	queue.value = []
}

// Someone else's files aren't sent as the person who signs in next.
onPersonChanged(stopAll)

/**
 * The files on their way, and adding to them. `send` is how one is
 * sent; `after` is told the task of each that is no longer on its way,
 * also of one that was begun before this was asked for (by a panel that
 * has since been closed).
 */
export function useUploads(send: Send, after: (task: number) => void) {
	sends = send
	ended = after

	function add(task: number, file: File): void {
		queue.value.push({key: ++keys, task, name: file.name, file, sent: 0, of: file.size, started: false, stop: new AbortController()})
		next()
	}

	/** Stops one. One that had begun never reaches the server whole; one that hadn't is simply not sent. */
	function cancel(key: number): void {
		const each = queue.value.find(one => one.key === key)
		each?.stop.abort()
		if (each && !each.started) {
			queue.value = queue.value.filter(one => one.key !== key)
		}
	}

	return {queue, add, cancel}
}

/** For tests: nothing on its way. */
export function resetUploads(): void {
	stopAll()
	sends = null
	ended = null
}
