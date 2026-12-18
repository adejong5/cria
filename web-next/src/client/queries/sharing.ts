import {type MaybeRefOrGetter, computed, toValue} from 'vue'
import {useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {
	projectTeamsCreate, projectTeamsDelete, projectTeamsList, projectTeamsUpdate,
	projectUsersCreate, projectUsersDelete, projectUsersList, projectUsersUpdate,
	teamsList, usersSearch,
} from '@/client/generated/sdk.gen'
import type {Team, TeamWithPermission, User, UserWithPermission} from '@/client/generated/types.gen'
import {everyPage} from '@/client/pages'
import {again} from '@/client/queries/lists'
import type {Right} from '@/lists/rights'

// Who a list is shared with: people, and teams of people.

const shares = (list: number | undefined) => ['shares', list] as const

/** The shortest search for a person that is sent to the server. */
export const SEARCH_FROM = 2

/** The people a list is shared with, the owner not among them. Asked for only while `list` is set. */
export function useSharedPeople(list: MaybeRefOrGetter<number | undefined>) {
	return useQuery({
		queryKey: computed(() => [...shares(toValue(list)), 'people'] as const),
		queryFn: () => everyPage<UserWithPermission>(async page => (await projectUsersList({path: {project: toValue(list)!}, query: {page}})).data),
		enabled: computed(() => toValue(list) !== undefined),
	})
}

/** The teams a list is shared with. */
export function useSharedTeams(list: MaybeRefOrGetter<number | undefined>) {
	return useQuery({
		queryKey: computed(() => [...shares(toValue(list)), 'teams'] as const),
		queryFn: () => everyPage<TeamWithPermission>(async page => (await projectTeamsList({path: {project: toValue(list)!}, query: {page}})).data),
		enabled: computed(() => toValue(list) !== undefined),
	})
}

/** The teams this person is in: the ones a list can be shared with. */
export function useTeams(wanted: MaybeRefOrGetter<boolean>) {
	return useQuery({
		queryKey: ['teams'],
		queryFn: () => everyPage<Team>(async page => (await teamsList({query: {page}})).data),
		enabled: computed(() => toValue(wanted)),
	})
}

/**
 * People found by a few letters of their name. Whom the server lets be
 * found is its own rule (a setting of each person's): with none found, a
 * whole username or email address still is.
 */
export function useFindPeople(letters: MaybeRefOrGetter<string>) {
	const asked = computed(() => toValue(letters).trim())
	return useQuery({
		queryKey: computed(() => ['people', 'find', asked.value] as const),
		queryFn: async (): Promise<User[]> => (await usersSearch({query: {q: asked.value}})).data.items ?? [],
		enabled: computed(() => asked.value.length >= SEARCH_FROM),
		staleTime: 30_000,
	})
}

export type Share =
	| {list: number, person: string, right: Right}
	| {list: number, team: number, right: Right}

export type Unshare =
	| {list: number, person: string}
	| {list: number, team: number}

/**
 * After a change to who a list is shared with: the shares are asked for
 * again. So are the lists, which say whether each is shared, when someone
 * was added or taken away (`lists`): what someone may do changes nothing there.
 */
function useAfterChange({lists}: {lists: boolean}) {
	const queries = useQueryClient()
	return async (list: number): Promise<void> => {
		await Promise.all([
			queries.invalidateQueries({queryKey: shares(list)}),
			lists ? again(queries, 0) : undefined,
		])
	}
}

/** Shares a list with a person or a team. */
export function useShare() {
	const after = useAfterChange({lists: true})
	return useMutation({
		mutationFn: async (share: Share) => {
			if ('person' in share) {
				await projectUsersCreate({path: {project: share.list}, body: {username: share.person, permission: share.right}})
			} else {
				await projectTeamsCreate({path: {project: share.list}, body: {team_id: share.team, permission: share.right}})
			}
		},
		onSettled: (_data, _error, share) => after(share.list),
	})
}

/** Changes what a person or a team may do with a list. */
export function useChangeShare() {
	const after = useAfterChange({lists: false})
	return useMutation({
		mutationFn: async (share: Share) => {
			if ('person' in share) {
				await projectUsersUpdate({path: {project: share.list, user: share.person}, body: {permission: share.right}})
			} else {
				await projectTeamsUpdate({path: {project: share.list, team: share.team}, body: {permission: share.right}})
			}
		},
		onSettled: (_data, _error, share) => after(share.list),
	})
}

/** Stops sharing a list with a person or a team. */
export function useUnshare() {
	const after = useAfterChange({lists: true})
	return useMutation({
		mutationFn: async (share: Unshare) => {
			if ('person' in share) {
				await projectUsersDelete({path: {project: share.list, user: share.person}})
			} else {
				await projectTeamsDelete({path: {project: share.list, team: share.team}})
			}
		},
		onSettled: (_data, _error, share) => after(share.list),
	})
}
