import type {MaybeRefOrGetter} from 'vue'
import {type QueryClient, useQuery} from '@tanstack/vue-query'
import {labelsCreate, labelsList} from '@/client/generated/sdk.gen'
import type {Label} from '@/client/generated/types.gen'
import {everyPage} from '@/client/pages'

/** The key of the labels that are held. */
export const LABELS = ['labels'] as const

/** A label the server has: one with an id. */
export type KnownLabel = Label & {id: number, title: string}

export function isKnownLabel(label: Label): label is KnownLabel {
	return label.id !== undefined && label.title !== undefined
}

/**
 * Makes a label. It is known at once, not when the labels have been asked
 * for again: the next task that gets it, right after, mustn't make it anew.
 */
export async function makeLabel(queries: QueryClient, title: string): Promise<KnownLabel> {
	const made = (await labelsCreate({body: {title}})).data
	if (!isKnownLabel(made)) {
		throw new Error('the answer is no label')
	}
	queries.setQueryData<KnownLabel[]>(LABELS, held => held && [...held, made])
	return made
}

/**
 * Every label the person can put on a task: their own, and those on tasks
 * they can see. Asked for only once it is `wanted`, where that is said.
 */
export function useLabels(wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: LABELS,
		enabled: wanted,
		queryFn: async (): Promise<KnownLabel[]> => (await everyPage(async page => (await labelsList({query: {page}})).data))
			.filter(isKnownLabel),
		staleTime: 60_000,
	})
}
