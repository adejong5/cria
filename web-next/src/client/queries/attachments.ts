import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {useQuery, useQueryClient} from '@tanstack/vue-query'
import {taskAttachmentsDelete, taskAttachmentsDownload, taskAttachmentsList, taskAttachmentsPreview, taskAttachmentsUpload} from '@/client/generated/sdk.gen'
import type {TaskAttachment} from '@/client/generated/types.gen'
import {everyPage} from '@/client/pages'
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

/** The widths the server makes a small copy of a picture in: 200 and 800 pixels. */
export type PreviewSize = 'md' | 'xl'

/**
 * A picture's small copy, as the server makes it. Asked for with the
 * person's sign-in, so it comes as bytes and not by an address an <img>
 * could load itself. It doesn't change: an attachment is never written
 * over. Not asked for again when the server has none to give.
 */
export function usePreview(task: MaybeRefOrGetter<number>, attachment: MaybeRefOrGetter<number>, size: MaybeRefOrGetter<PreviewSize>) {
	return useQuery({
		queryKey: computed(() => ['attachment-preview', toValue(task), toValue(attachment), toValue(size)] as const),
		queryFn: async ({queryKey: [, inTask, id, width]}): Promise<Blob> =>
			(await taskAttachmentsPreview({path: {task: inTask, attachment: id}, query: {size: width}, parseAs: 'blob'})).data as Blob,
		staleTime: Infinity,
		retry: false,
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

/** Adding to a task's attachments, taking from them, and getting a file itself. */
export function useAttachmentChanges() {
	const queries = useQueryClient()
	const again = (task: number) => queries.invalidateQueries({queryKey: attachmentsKey(task), exact: true})

	/**
	 * Sends one file, saying how far it is; `signal` cancels it. One file
	 * to a request: the server's limit for a whole request is barely more
	 * than its limit for a file, and each file has its own progress.
	 */
	async function upload(task: number, file: File, progress: Progress, signal: AbortSignal): Promise<void> {
		const form = new FormData()
		form.append('files', file, file.name)
		const result = (await taskAttachmentsUpload({path: {task}, body: {files: [file]}, signal, fetch: uploadFetch(form, progress)})).data
		const [failed] = result.errors ?? []
		if (failed) {
			throw new Refused(failed.code === TOO_LARGE, failed.message ?? '')
		}
		const made = (result.success ?? []).filter(isAttachment)
		queries.setQueryData<Attachment[]>(attachmentsKey(task), held => held && [...held.filter(each => !made.some(one => one.id === each.id)), ...made])
		void again(task)
	}

	async function remove(task: number, id: number): Promise<void> {
		await taskAttachmentsDelete({path: {task, attachment: id}})
		queries.setQueryData<Attachment[]>(attachmentsKey(task), held => held?.filter(each => each.id !== id))
		void again(task)
	}

	/** The file itself, as bytes: it is given to the person's sign-in only. */
	async function file(task: number, id: number): Promise<Blob> {
		return (await taskAttachmentsDownload({path: {task, attachment: id}, parseAs: 'blob'})).data as Blob
	}

	return {upload, remove, file}
}
