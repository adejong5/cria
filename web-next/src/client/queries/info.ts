import {useQuery} from '@tanstack/vue-query'
import {info} from '@/client/generated/sdk.gen'

/** What the server says about itself: its version and what it has turned on. Public. */
export function useServerInfo() {
	return useQuery({
		queryKey: ['info'],
		queryFn: async () => (await info()).data,
		staleTime: 5 * 60 * 1000,
	})
}
