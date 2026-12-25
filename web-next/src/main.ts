import {createApp} from 'vue'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import App from '@/App.vue'
import {IN_APP} from '@/app/mode'
import {router} from '@/router'
import {setupClient} from '@/client/http'
import {onPersonChanged} from '@/auth/session'
import {startTheme} from '@/theme/useTheme'
import '@/styles/main.css'

startTheme()
setupClient()
if (IN_APP) {
	// Asked for only here: the build a server serves never loads it.
	(await import('@/app/signIn')).setupAppSignIn((await import('@/app/native')).keeperHere())
}

const queryClient = new QueryClient()
// Nothing loaded for one person is shown to the next.
onPersonChanged(() => queryClient.clear())

createApp(App)
	.use(router)
	.use(VueQueryPlugin, {queryClient})
	.mount('#app')

if (IN_APP) {
	// After the router has a first page to show: a link the app was started
	// with leads on from there.
	import('@/app/shell').then(shell => shell.setupShell(router)).catch((error: unknown) => {
		// Without it the back button and the way back from a sign-in don't work.
		console.error('The app\'s shell could not be set up', error)
	})
}
