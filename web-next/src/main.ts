import {createApp} from 'vue'
import {VueQueryPlugin} from '@tanstack/vue-query'
import App from '@/App.vue'
import {router} from '@/router'
import {setupClient} from '@/client/http'
import {startTheme} from '@/theme/useTheme'
import '@/styles/main.css'

startTheme()
setupClient()

createApp(App)
	.use(router)
	.use(VueQueryPlugin)
	.mount('#app')
