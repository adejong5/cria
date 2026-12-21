import {onScopeDispose, watch} from 'vue'
import {useQueryClient} from '@tanstack/vue-query'
import {useRouter} from 'vue-router'
import {useSession} from '@/auth/session'
import {heardFromWorker, keepSubscribed} from '@/client/queries/notifications'
import {pushSupport} from '@/notifications/device'
import {isNews} from '@/worker/message'

/**
 * For the app as a whole (App.vue), whichever screen shows: takes up what the service worker says (a push
 * came in, something was done from a notification, a notification was
 * tapped and its task is to show), and keeps this browser subscribed for
 * the person who turned notifications on here.
 */
export function useWorkerNews(): void {
	const queries = useQueryClient()
	const router = useRouter()
	const {user} = useSession()

	watch(() => user.value?.id, id => {
		if (id !== undefined) {
			void keepSubscribed(queries, id)
		}
	}, {immediate: true})

	if (pushSupport() !== 'ok') {
		return
	}
	const hear = (event: MessageEvent): void => {
		if (!isNews(event.data)) {
			return
		}
		const news = event.data
		if (news.type === 'cria.open') {
			void router.push(news.path)
		} else {
			heardFromWorker(queries, news)
		}
	}
	const worker = navigator.serviceWorker
	worker.addEventListener('message', hear)
	onScopeDispose(() => worker.removeEventListener('message', hear))
}
