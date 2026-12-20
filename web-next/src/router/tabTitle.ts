import {watchEffect} from 'vue'
import {useRouter} from 'vue-router'

/**
 * Has the browser's tab say the name of what a screen shows (a list, a
 * label, a filter), once that is known. Said again whenever the address
 * changes: a task's panel, open over the screen, says the task's name
 * meanwhile, and the screen's is back when the panel closes.
 */
export function useTabTitle(name: () => string | undefined): void {
	const router = useRouter()
	watchEffect(() => {
		const said = name()
		if (router.currentRoute.value.name !== 'task' && said) {
			document.title = `${said} · Cria`
		}
	})
}
