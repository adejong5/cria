import DefaultTheme from 'vitepress/theme'
import type {Theme} from 'vitepress'
import '@fontsource-variable/plus-jakarta-sans'
import './cria.css'
import Status from './Status.vue'
import ConfigReference from './ConfigReference.vue'

export default {
	extends: DefaultTheme,
	enhanceApp({app}) {
		app.component('Status', Status)
		app.component('ConfigReference', ConfigReference)
	},
} satisfies Theme
