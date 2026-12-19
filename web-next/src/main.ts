import {createApp} from 'vue'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import App from '@/App.vue'
import {router} from '@/router'
import {setupClient} from '@/client/http'
import {settling} from '@/client/queries/tasks'
import {onPersonChanged} from '@/auth/session'
import {startTheme} from '@/theme/useTheme'
import '@/styles/main.css'

startTheme()
setupClient()

const queryClient = new QueryClient()
// Schedules the server hasn't settled are asked for again behind the lists that show them.
settling(queryClient)
// Nothing loaded for one person is shown to the next.
onPersonChanged(() => queryClient.clear())

createApp(App)
	.use(router)
	.use(VueQueryPlugin, {queryClient})
	.mount('#app')
