import {createApp} from 'vue'
import {VueQueryPlugin} from '@tanstack/vue-query'
import App from '@/App.vue'
import {router} from '@/router'
import {setupClient} from '@/client/http'
import '@/styles/main.css'

setupClient()

createApp(App)
	.use(router)
	.use(VueQueryPlugin)
	.mount('#app')
