import {ref} from 'vue'
import type {QueryClient} from '@tanstack/vue-query'
import {useQueryClient} from '@tanstack/vue-query'
import {limitBytes, saySize} from '@/attachments/size'
import {onPersonChanged} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {Refused, reloadAttachments, uploadAttachment} from '@/client/queries/attachments'
import {heldServerInfo} from '@/client/queries/info'
import {useToasts} from '@/components/ui/toasts'

/** A file on its way to a task. */
export interface Sending {
	key: number
	task: number
	name: string
	/** How far it is: bytes sent, of how many. */
	sent: number
	of: number
	/** Whether it has begun: files go one after the other. */
	started: boolean
}

/** What a file on its way is sent with. Kept beside the list that is shown, not in it: none of it is shown. */
interface Carried {
	file: File
	stop: AbortController
	/** Where what the server has is held: the app's one, not a panel's. */
	queries: QueryClient
}

// What is on its way, for the whole app and not for one open panel: a
// task that is closed while its files are still going keeps sending them,
// and shows them again, each with its Cancel, when it is opened again.
// Nothing here belongs to a panel: a file is sent, and a failure said,
// the same whether or not its task is still open.

const queue = ref<Sending[]>([])
const carried = new Map<number, Carried>()
let keys = 0

/** Sends one, saying how far it is on the entry itself, and saying so when it fails. */
async function send(each: Sending, {file, stop, queries}: Carried): Promise<void> {
	try {
		await uploadAttachment(queries, each.task, file, (sent, of) => {
			each.sent = sent
			each.of = of
		}, stop.signal)
	} catch (error) {
		if (!stop.signal.aborted) {
			useToasts().show(sayRefused(each, file, queries, error), {problem: true})
			return
		}
		// Cancelled by the person: nothing to say. The server may have had
		// all of it by then all the same, so what it has is asked for again.
		void reloadAttachments(queries, each.task)
	}
}

function sayRefused(each: Sending, file: File, queries: QueryClient, error: unknown): string {
	if (!(error instanceof Refused)) {
		return `${each.name} couldn't be added. ${sayProblem(error, '')}`.trim()
	}
	if (!error.tooLarge) {
		return `${each.name} couldn't be added. ${error.message}`.trim()
	}
	// The server's own words for this name a limit of 0 bytes: ours are said.
	const limit = limitBytes(heldServerInfo(queries)?.max_file_size)
	return `${each.name} is ${saySize(file.size)}, which is more than this server takes${limit === null ? '' : ` (${saySize(limit)})`}.`
}

/**
 * One after the other: a server that keeps its data in one file
 * (SQLite) can't take two at once, and turns one of them down.
 */
function next(): void {
	// The entry as the queue holds it: what is written on it is seen.
	const [first] = queue.value
	const its = first && carried.get(first.key)
	if (!first || !its || first.started) {
		return
	}
	first.started = true
	void send(first, its).finally(() => {
		drop(first.key)
		next()
	})
}

function drop(key: number): void {
	queue.value = queue.value.filter(each => each.key !== key)
	carried.delete(key)
}

function stopAll(): void {
	carried.forEach(each => each.stop.abort())
	carried.clear()
	queue.value = []
}

// Someone else's files aren't sent as the person who signs in next.
onPersonChanged(stopAll)

/** The files on their way, adding to them, and stopping one. */
export function useUploads() {
	const queries = useQueryClient()

	function add(task: number, file: File): void {
		const key = ++keys
		carried.set(key, {file, stop: new AbortController(), queries})
		queue.value.push({key, task, name: file.name, sent: 0, of: file.size, started: false})
		next()
	}

	/**
	 * Stops one. One that hadn't begun is simply not sent; one that is
	 * stopped part of the way never reaches the server whole. Once all of
	 * it has gone the server is saving it, and the panel offers no Cancel.
	 */
	function cancel(key: number): void {
		carried.get(key)?.stop.abort()
		if (queue.value.some(each => each.key === key && !each.started)) {
			drop(key)
		}
	}

	return {queue, add, cancel}
}

/** For tests: nothing on its way. */
export function resetUploads(): void {
	stopAll()
}
