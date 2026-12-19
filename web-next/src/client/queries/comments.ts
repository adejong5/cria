import {type MaybeRefOrGetter, toValue, computed} from 'vue'
import {useQuery, useQueryClient, type QueryClient} from '@tanstack/vue-query'
import {taskCommentsCreate, taskCommentsDelete, taskCommentsList, taskCommentsUpdate} from '@/client/generated/sdk.gen'
import type {TaskComment} from '@/client/generated/types.gen'
import {everyPage} from '@/client/pages'
import {taskEverywhere} from '@/client/queries/tasks'

/** A comment the server has: one with an id. */
export type HeldComment = TaskComment & {id: number}

const isComment = (comment: TaskComment): comment is HeldComment => comment.id !== undefined

/** The key of a task's comments. */
export function commentsKey(task: number | undefined): readonly ['comments', number | undefined] {
	return ['comments', task]
}

/** A task's comments, oldest first: all of them, as a conversation is read. */
export function useComments(task: MaybeRefOrGetter<number>) {
	return useQuery({
		queryKey: computed(() => commentsKey(toValue(task))),
		queryFn: async ({queryKey: [, id]}): Promise<HeldComment[]> =>
			(await everyPage(async page => (await taskCommentsList({path: {task: id!}, query: {page, order_by: 'asc'}})).data)).filter(isComment),
	})
}

/** The count of comments a list's row shows goes with them, where a list has counted. */
function counted(queries: QueryClient, task: number, by: number): void {
	taskEverywhere(queries, task, held => held.comment_count === undefined ? held : {...held, comment_count: Math.max(0, held.comment_count + by)})
}

/**
 * Writing, changing and deleting a comment. Each is shown once the
 * server has it, and the comments are asked for again after: someone
 * else may have written meanwhile.
 */
export function useCommentChanges() {
	const queries = useQueryClient()
	const held = (task: number, change: (comments: HeldComment[]) => HeldComment[]) =>
		queries.setQueryData<HeldComment[]>(commentsKey(task), comments => comments && change(comments))
	const again = (task: number) => void queries.invalidateQueries({queryKey: commentsKey(task), exact: true})

	async function add(task: number, html: string): Promise<void> {
		const made = (await taskCommentsCreate({path: {task}, body: {comment: html}})).data
		if (isComment(made)) {
			held(task, comments => [...comments.filter(each => each.id !== made.id), made])
		}
		counted(queries, task, 1)
		again(task)
	}

	async function edit(task: number, id: number, html: string): Promise<void> {
		const now = (await taskCommentsUpdate({path: {task, commentid: id}, body: {comment: html}})).data
		// The server's answer is the comment by itself: who wrote it is as it was.
		held(task, comments => comments.map(each => each.id === id ? {...each, comment: now.comment ?? html, updated: now.updated ?? each.updated} : each))
		again(task)
	}

	async function remove(task: number, id: number): Promise<void> {
		await taskCommentsDelete({path: {task, commentid: id}})
		held(task, comments => comments.filter(each => each.id !== id))
		counted(queries, task, -1)
		again(task)
	}

	return {add, edit, remove}
}
