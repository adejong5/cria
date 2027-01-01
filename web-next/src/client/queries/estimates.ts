import {computed, type ComputedRef, type MaybeRefOrGetter, toValue} from 'vue'
import {keepPreviousData, useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {criaAiEstimatesRead, criaAiEstimatesUpdate, criaTaskEstimatesList} from '@/client/generated/sdk.gen'
import {useAi} from '@/client/queries/ai'

/** How many tasks the server takes in one request. */
const AT_ONCE = 250

/**
 * How long the server's language model guesses each of some tasks takes,
 * in minutes, by the task's id: what a task is planned for unless the
 * person says otherwise. A task is left out when it has no estimate with
 * a length: the model hasn't got to it, couldn't tell, or it is a thing
 * to buy. Nothing is asked of a server without a model, and a server that
 * can't be asked has no estimates: planning goes on without them.
 */
export function useEstimates(tasks: MaybeRefOrGetter<readonly number[]>): ComputedRef<ReadonlyMap<number, number>> {
	const {ready} = useAi()
	const ids = computed(() => [...new Set(toValue(tasks))].sort((a, b) => a - b))
	const estimates = useQuery({
		queryKey: ['estimates', ids] as const,
		enabled: () => ready.value && ids.value.length > 0,
		queryFn: async ({queryKey: [, asked]}) => {
			const lots: number[][] = []
			for (let from = 0; from < asked.length; from += AT_ONCE) {
				lots.push(asked.slice(from, from + AT_ONCE))
			}
			const answers = await Promise.all(lots.map(async lot => (await criaTaskEstimatesList({query: {task_ids: lot}})).data ?? []))
			return answers.flat()
		},
		// The rows of a list come and go: what was known of the others stays meanwhile.
		placeholderData: keepPreviousData,
		staleTime: 60_000,
		retry: false,
	})
	return computed(() => {
		const lengths = new Map<number, number>()
		for (const each of estimates.data.value ?? []) {
			if (each.task_id !== undefined && each.minutes) {
				lengths.set(each.task_id, each.minutes)
			}
		}
		return lengths
	})
}

/** What a person has said of estimates: `enabled` is the server's, `wanted` their own. */
export interface EstimateSettings {
	enabled: boolean
	wanted: boolean
}

const settingsKey = ['ai', 'estimates'] as const

/** Whether the server estimates tasks, and whether the person wants theirs estimated. Asked once it is `wanted`. */
export function useEstimateSettings(wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: settingsKey,
		enabled: () => toValue(wanted),
		queryFn: async (): Promise<EstimateSettings> => {
			const {enabled, wanted} = (await criaAiEstimatesRead()).data
			return {enabled: enabled === true, wanted: wanted !== false}
		},
	})
}

/** Saves whether the person wants the tasks they make estimated. The estimates that show are asked for again. */
export function useSaveEstimateSettings() {
	const queries = useQueryClient()
	return useMutation({
		mutationFn: async (wanted: boolean): Promise<EstimateSettings> => {
			const saved = (await criaAiEstimatesUpdate({body: {wanted}})).data
			return {enabled: saved.enabled === true, wanted: saved.wanted !== false}
		},
		onSuccess: saved => {
			queries.setQueryData(settingsKey, saved)
			void queries.invalidateQueries({queryKey: ['estimates']})
		},
	})
}
