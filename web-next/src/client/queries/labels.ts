import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {type QueryClient, useQuery, useQueryClient} from '@tanstack/vue-query'
import {labelsCreate, labelsDelete, labelsList, labelsUpdate, tasksList} from '@/client/generated/sdk.gen'
import type {Label} from '@/client/generated/types.gen'
import {everyPage} from '@/client/pages'
import {isOne, labelUseKey, TASKS} from '@/client/queries/keys'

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
export async function makeLabel(queries: QueryClient, title: string, colour = ''): Promise<KnownLabel> {
	const made = (await labelsCreate({body: {title, ...(colour ? {hex_color: colour} : {})}})).data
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

/**
 * Renaming, recolouring and deleting a label. Only the person who made a
 * label may: the server refuses anyone else. Tasks hold a copy of each
 * of their labels, so after a change every task that is held is asked
 * for again.
 */
export function useLabelChanges() {
	const queries = useQueryClient()
	// Each task by itself too, but not its event in the calendar: that has no labels.
	const tasksAgain = () => {
		void queries.invalidateQueries({queryKey: TASKS})
		void queries.invalidateQueries({predicate: isOne})
	}

	async function save(label: KnownLabel, to: {title: string, colour: string}): Promise<void> {
		// Written whole: what isn't sent, the server empties.
		const saved = (await labelsUpdate({path: {id: label.id}, body: {title: to.title, description: label.description, hex_color: to.colour}})).data
		queries.setQueryData<KnownLabel[]>(LABELS, held => held?.map(each => each.id === label.id ? {...each, ...saved, id: label.id, title: saved.title ?? to.title} : each))
		tasksAgain()
	}

	/** Deletes a label. The server takes it off every task that has it. */
	async function remove(id: number): Promise<void> {
		await labelsDelete({path: {id}})
		queries.setQueryData<KnownLabel[]>(LABELS, held => held?.filter(each => each.id !== id))
		tasksAgain()
	}

	return {save, remove}
}

/**
 * How many tasks a label is on, of those the person can see, finished
 * ones too: said before the label is deleted. Asked for only once it is
 * `wanted`, and anew each time.
 */
export function useLabelUse(label: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean>) {
	return useQuery({
		queryKey: computed(() => labelUseKey(toValue(label))),
		// One task is asked for: the answer says how many there are.
		queryFn: async ({queryKey: [, id]}): Promise<number> => (await tasksList({query: {filter: `labels in ${id}`, per_page: 1}})).data.total ?? 0,
		enabled: computed(() => toValue(label) !== undefined && toValue(wanted)),
		staleTime: 0,
		gcTime: 0,
	})
}
