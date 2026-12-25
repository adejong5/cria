import {onScopeDispose, watch} from 'vue'
import {useQueryClient} from '@tanstack/vue-query'
import {useRouter} from 'vue-router'
import {onPersonChanged, useSession} from '@/auth/session'
import {heardFromWorker, keepSubscribed, leavePush} from '@/client/queries/notifications'
import {appDevice, closeNotesHere, pushSupport, wantedBy} from '@/notifications/device'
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
		if (id === undefined) {
			return
		}
		// Someone else turned notifications on here, and their sign-in may
		// still be alive at the server (signing in doesn't end the one
		// before): their pushes are not for this person. The browser's
		// subscription ends, and what is showing is taken down.
		const wanted = wantedBy()
		if (wanted !== null && wanted !== id) {
			void leavePush()
			return
		}
		void keepSubscribed(queries, id)
	}, {immediate: true})

	if (pushSupport() !== 'ok') {
		return
	}
	// However the sign-in ended (here, in another tab, in the classic app,
	// by the server), and when someone else signs in: what is showing was
	// the person's before, and its buttons would act for whoever is here
	// now. The subscription is kept unless they signed out here
	// (leavePush): the server pushes nothing to an ended sign-in, and the
	// same person signing in again gets their notifications back.
	onScopeDispose(onPersonChanged(() => {
		void closeNotesHere().catch(() => undefined)
	}))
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
	// In the Android app the native part is what a browser's worker is.
	const app = appDevice()
	if (app) {
		onScopeDispose(app.listen(news => hear(new MessageEvent('message', {data: news}))))
		return
	}
	const worker = navigator.serviceWorker
	worker.addEventListener('message', hear)
	onScopeDispose(() => worker.removeEventListener('message', hear))
}
