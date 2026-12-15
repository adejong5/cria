import DefaultTheme from 'vitepress/theme'
import type {Theme} from 'vitepress'
import '@fontsource-variable/plus-jakarta-sans'
import './cria.css'
import Status from './Status.vue'

export default {
	extends: DefaultTheme,
	enhanceApp({app}) {
		app.component('Status', Status)
	},
} satisfies Theme
