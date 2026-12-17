import type {Router} from 'vue-router'
import {useSession} from '@/auth/session'
import {useToasts} from '@/components/ui/toasts'

/**
 * Where a link from an email leads once it has done its work. Signed out:
 * to the sign-in page, which says what happened (`notice`). Signed in
 * already (someone who changed their address, say): the sign-in page would
 * only send them on, so they go to the start page and are told there.
 */
export async function done(router: Router, notice: string, said: string): Promise<void> {
	if (useSession().signedIn.value) {
		await router.replace('/')
		useToasts().show(said)
		return
	}
	await router.replace({name: 'login', query: {notice}})
}
