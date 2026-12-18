import {computed, type MaybeRefOrGetter, toValue} from 'vue'
import {useQuery} from '@tanstack/vue-query'
import {projectsUsersSearch} from '@/client/generated/sdk.gen'
import type {User} from '@/client/generated/types.gen'

/** Someone a task can be given to: a person with an id. */
export type Person = User & {id: number}

/**
 * The people a list's tasks can be given to: everyone who can see the
 * list. Asked for only once it is `wanted`, where that is said.
 */
export function useListPeople(list: MaybeRefOrGetter<number | undefined>, wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: computed(() => ['people', 'of', toValue(list)] as const),
		// Asked without letters, the search gives all of them, in one answer.
		queryFn: async ({queryKey: [, , id]}): Promise<Person[]> => ((await projectsUsersSearch({path: {project: id!}, query: {q: ''}})).data.items ?? [])
			.filter((person): person is Person => person.id !== undefined),
		enabled: computed(() => toValue(list) !== undefined && toValue(wanted)),
		staleTime: 60_000,
	})
}
