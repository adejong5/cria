import {useQuery, type QueryClient} from '@tanstack/vue-query'
import {info} from '@/client/generated/sdk.gen'

const serverInfo = {
	queryKey: ['info'],
	queryFn: async () => (await info()).data,
	staleTime: 5 * 60 * 1000,
} as const

/** What the server says about itself: its version and what it has turned on. Public. */
export function useServerInfo() {
	return useQuery(serverInfo)
}

/** What it said, where it has been asked already. */
export function heldServerInfo(queries: QueryClient) {
	return queries.getQueryData<Awaited<ReturnType<typeof serverInfo.queryFn>>>(serverInfo.queryKey)
}

/** The same, once, for code that needs it at one moment and not on the page. */
export function fetchServerInfo(queries: QueryClient) {
	return queries.fetchQuery(serverInfo)
}
