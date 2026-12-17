import type {Router} from 'vue-router'
import {signOut} from '@/auth/session'

let leaving: Promise<void> | null = null

/**
 * Signs out and shows the sign-in page. What was loaded for this person is
 * forgotten as the session ends (main.ts). A second click while the first is
 * under way does nothing more.
 */
export function leave(router: Router): Promise<void> {
	leaving ??= (async () => {
		try {
			await signOut()
			await router.replace({name: 'login', query: {notice: 'signed-out'}})
		} finally {
			leaving = null
		}
	})()
	return leaving
}
