import type {QueryClient} from '@tanstack/vue-query'
import type {Router} from 'vue-router'
import {signOut} from '@/auth/session'

/** Signs out, forgets what was loaded for this person, and shows the sign-in page. */
export async function leave(router: Router, queries: QueryClient): Promise<void> {
	await signOut()
	queries.clear()
	await router.replace({name: 'login', query: {notice: 'signed-out'}})
}
