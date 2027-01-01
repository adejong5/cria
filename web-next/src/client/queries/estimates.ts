import {computed, type ComputedRef, type MaybeRefOrGetter, toValue} from 'vue'
import {keepPreviousData, useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {criaAiEstimatesRead, criaAiEstimatesUpdate, criaTaskEstimatesList} from '@/client/generated/sdk.gen'
import {useAi} from '@/client/queries/ai'

/** How many tasks the server takes in one request. */
const AT_ONCE = 250

/** How long what the server said of a task is gone by, before the task is asked about again. */
const FRESH = 60_000

/** What the server last said of one task: its minutes, 0 for none. Kept by the query cache, which forgets it when no list has asked of the task for a while. */
const ofTask = (id: number) => ['estimate', id] as const

/**
 * How long the server's language model guesses each of some tasks takes,
 * in minutes, by the task's id: what a task is planned for unless the
 * person says otherwise. A task is left out when it has no estimate with
 * a length: the model hasn't got to it, couldn't tell, or it is a thing
 * to buy. Nothing is asked of a server that makes no estimates, and a
 * server that can't be asked has none: planning goes on without them.
 *
 * A list's tasks come and go, and each time only the tasks are asked
 * about that the server hasn't said anything of lately.
 */
export function useEstimates(tasks: MaybeRefOrGetter<readonly number[]>): ComputedRef<ReadonlyMap<number, number>> {
	const {ready} = useAi()
	// Whether the server makes estimates is asked once, and only of one with a model.
	const settings = useEstimateSettings(ready)
	const queries = useQueryClient()
	const ids = computed(() => [...new Set(toValue(tasks))].sort((a, b) => a - b))
	const estimates = useQuery({
		queryKey: ['estimates', 'of', ids] as const,
		enabled: () => settings.data.value?.enabled === true && ids.value.length > 0,
		queryFn: async ({queryKey: [, , asked], signal}) => {
			const now = Date.now()
			const missing = asked.filter(id => now - (queries.getQueryState(ofTask(id))?.dataUpdatedAt ?? 0) >= FRESH)
			const lots: number[][] = []
			for (let from = 0; from < missing.length; from += AT_ONCE) {
				lots.push(missing.slice(from, from + AT_ONCE))
			}
			// The server reads the ids as one value with commas between them, as for the schedules of tasks (issue #75).
			const answers = (await Promise.all(lots.map(async lot => (await criaTaskEstimatesList({
				query: {task_ids: lot},
				querySerializer: {array: {explode: false, style: 'form'}},
				signal,
			})).data ?? []))).flat()
			// Given up meanwhile, as when the person's setting changed: what was answered is of before.
			signal.throwIfAborted()
			const said = new Map(answers.map(each => [each.task_id, each.minutes ?? 0]))
			for (const id of missing) {
				queries.setQueryData(ofTask(id), said.get(id) ?? 0)
			}
			return asked.map(id => ({id, minutes: queries.getQueryData<number>(ofTask(id)) ?? 0}))
		},
		// The rows of a list come and go: what was known of the others stays meanwhile.
		placeholderData: keepPreviousData,
		staleTime: FRESH,
		retry: false,
	})
	return computed(() => new Map((estimates.data.value ?? [])
		.filter(each => each.minutes > 0)
		.map(each => [each.id, each.minutes])))
}

/** What a person has said of estimates: `enabled` is the server's, `wanted` their own. */
export interface EstimateSettings {
	enabled: boolean
	wanted: boolean
}

const settingsKey = ['ai', 'estimates'] as const

/** Whether the server estimates tasks, and whether the person wants theirs estimated. Asked once `ask` says so. */
export function useEstimateSettings(ask: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: settingsKey,
		enabled: () => toValue(ask),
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
		onSuccess: async saved => {
			queries.setQueryData(settingsKey, saved)
			// What was known of any task no longer holds, nor does an answer that is under way.
			await queries.cancelQueries({queryKey: ['estimates', 'of']})
			queries.removeQueries({queryKey: ['estimate']})
			void queries.invalidateQueries({queryKey: ['estimates', 'of']})
		},
	})
}
