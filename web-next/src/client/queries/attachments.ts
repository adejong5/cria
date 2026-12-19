import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type QueryClient, useQuery, useQueryClient} from '@tanstack/vue-query'
import {formDataBodySerializer} from '@/client/generated/client'
import {taskAttachmentsDelete, taskAttachmentsDownload, taskAttachmentsList, taskAttachmentsPreview, taskAttachmentsUpload} from '@/client/generated/sdk.gen'
import type {TaskAttachment} from '@/client/generated/types.gen'
import {everyPage} from '@/client/pages'
import {ApiProblem} from '@/client/problem'
import {taskEverywhere} from '@/client/queries/tasks'
import {type Progress, uploadFetch} from '@/client/upload'

/** An attachment the server has: one with an id. */
export type Attachment = TaskAttachment & {id: number}

const isAttachment = (attachment: TaskAttachment): attachment is Attachment => attachment.id !== undefined

/** The key of a task's attachments. */
export function attachmentsKey(task: number): readonly ['attachments', number] {
	return ['attachments', task]
}

/** A task's attachments, in the order they were added. */
export function useAttachments(task: MaybeRefOrGetter<number>, wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: computed(() => attachmentsKey(toValue(task))),
		queryFn: async ({queryKey: [, id]}): Promise<Attachment[]> =>
			(await everyPage(async page => (await taskAttachmentsList({path: {task: id}, query: {page}})).data)).filter(isAttachment),
		enabled: computed(() => toValue(wanted)),
	})
}

/** How often a small copy is asked for again. */
const PREVIEW_TRIES = 3

/** The widths the server makes a small copy of a picture in: 200 and 800 pixels. */
export type PreviewSize = 'md' | 'xl'

/**
 * A picture's small copy, as the server makes it. Asked for with the
 * person's sign-in, so it comes as bytes and not by an address an <img>
 * could load itself. It doesn't change: an attachment is never written
 * over. Not asked for again when the server has none to give (it says
 * so itself: not a picture it can read, or no attachment at all). Asked
 * for again, a little later each time, when the server is too busy
 * making other small copies, as it can be for a task with many pictures,
 * or can't be reached.
 */
export function usePreview(task: MaybeRefOrGetter<number>, attachment: MaybeRefOrGetter<number>, size: MaybeRefOrGetter<PreviewSize>) {
	return useQuery({
		queryKey: computed(() => ['attachment-preview', toValue(task), toValue(attachment), toValue(size)] as const),
		queryFn: async ({queryKey: [, inTask, id, width]}): Promise<Blob> =>
			(await taskAttachmentsPreview({path: {task: inTask, attachment: id}, query: {size: width}, parseAs: 'blob'})).data as Blob,
		staleTime: Infinity,
		retry: (failed, error) => failed < PREVIEW_TRIES && !(error instanceof ApiProblem && error.status < 500),
		retryDelay: failed => 500 * 2 ** failed,
	})
}

/** The server's code for a file that is over its limit. */
const TOO_LARGE = 4012

/** Thrown when the server takes the request and turns the file down. */
export class Refused extends Error {
	constructor(readonly tooLarge: boolean, said: string) {
		super(said)
	}
}

/** What is held with what the server has just made: each once, the new ones last. */
function withMade<Held extends TaskAttachment>(held: Held[], made: Held[]): Held[] {
	return [...held.filter(each => !made.some(one => one.id === each.id)), ...made]
}

/**
 * The task itself holds its attachments too, wherever it is held: a
 * list's row marks a task that has some, and counts them.
 */
function onTheTask(queries: QueryClient, task: number, change: (held: TaskAttachment[]) => TaskAttachment[]): void {
	taskEverywhere(queries, task, held => ({...held, attachments: change(held.attachments ?? [])}))
}

/** Asks for a task's attachments again, where they are shown. */
export function reloadAttachments(queries: QueryClient, task: number): Promise<void> {
	return queries.invalidateQueries({queryKey: attachmentsKey(task), exact: true})
}

/**
 * Sends one file, saying how far it is; `signal` cancels it. One file
 * to a request: the server's limit for a whole request is barely more
 * than its limit for a file, and each file has its own progress. Not
 * tied to a component: an upload goes on when its task is closed.
 */
export async function uploadAttachment(queries: QueryClient, task: number, file: File, progress: Progress, signal: AbortSignal): Promise<void> {
	// One body: the form the generated client makes of what it is given is the form that is sent.
	let form: FormData | undefined
	const result = (await taskAttachmentsUpload({
		path: {task},
		body: {files: [file]},
		signal,
		bodySerializer: body => (form = formDataBodySerializer.bodySerializer(body)),
		fetch: uploadFetch(() => form, progress),
	})).data
	const [failed] = result.errors ?? []
	if (failed) {
		throw new Refused(failed.code === TOO_LARGE, failed.message ?? '')
	}
	const made = (result.success ?? []).filter(isAttachment)
	// What the server answered is what it has: the list is asked for again only where it isn't held to add to.
	const held = queries.getQueryData<Attachment[]>(attachmentsKey(task))
	if (held) {
		queries.setQueryData<Attachment[]>(attachmentsKey(task), withMade(held, made))
	} else {
		void reloadAttachments(queries, task)
	}
	onTheTask(queries, task, had => withMade(had, made))
}

/** Taking from a task's attachments, and getting a file itself. */
export function useAttachmentChanges() {
	const queries = useQueryClient()

	async function remove(task: number, id: number): Promise<void> {
		await taskAttachmentsDelete({path: {task, attachment: id}})
		queries.setQueryData<Attachment[]>(attachmentsKey(task), held => held?.filter(each => each.id !== id))
		onTheTask(queries, task, had => had.filter(each => each.id !== id))
	}

	/** The file itself, as bytes: it is given to the person's sign-in only. */
	async function file(task: number, id: number): Promise<Blob> {
		return (await taskAttachmentsDownload({path: {task, attachment: id}, parseAs: 'blob'})).data as Blob
	}

	return {remove, file}
}
