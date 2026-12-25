<template>
	<!-- Nothing until the first address is settled: not a flash of the wrong frame. -->
	<component
		:is="route.meta.public === true || route.meta.bare === true ? AuthLayout : AppLayout"
		v-if="route.matched.length > 0"
	/>
</template>

<script setup lang="ts">
import {useRoute} from 'vue-router'
import AppLayout from '@/layouts/AppLayout.vue'
import AuthLayout from '@/layouts/AuthLayout.vue'
import {useWorkerNews} from '@/notifications/news'
import {useAccountTheme} from '@/theme/account'

// The frame around a screen: the app's navigation, or just the logo for
// the pages that need no sign-in and for those that stand apart from the
// app (`meta.bare`). Each frame shows the screen itself.

const route = useRoute()

// What the service worker says: a push came in, a notification was tapped.
// Here, where every screen is: a tap also leads on from the sign-in page.
useWorkerNews()

// The theme is the person's, wherever they sign in.
useAccountTheme()
</script>
