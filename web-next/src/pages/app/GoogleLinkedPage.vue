<template>
	<div class="flex flex-col gap-5 p-4">
		<h1 class="text-lg font-semibold">
			Linking your Google account
		</h1>
		<p
			v-if="problem"
			class="text-sm text-danger"
			role="alert"
		>
			{{ problem }}
		</p>
		<p
			v-else
			class="text-muted"
			role="status"
		>
			One moment…
		</p>
		<RouterLink
			v-if="problem"
			:to="{name: 'calendar-settings'}"
			class="text-sm text-primary-text underline"
		>
			Back to Google Calendar
		</RouterLink>
	</div>
</template>

<script setup lang="ts">
import {onMounted, ref} from 'vue'
import {RouterLink, useRoute, useRouter} from 'vue-router'
import {finishLinking} from '@/app/linking'
import {sayProblem} from '@/client/problem'

// Where the browser comes back to, in the Android app, with what Google
// answered to a linking (app/linking.ts). It is taken out of the address
// at once, and how the linking went is said where the link is.

const router = useRouter()
const query = {...useRoute().query}
const problem = ref('')

onMounted(async () => {
	await router.replace({name: 'google-linked'})
	try {
		await router.replace({name: 'calendar-settings', query: {google: await finishLinking(query)}})
	} catch (error) {
		problem.value = sayProblem(error, 'Linking couldn\'t be finished. Start again.')
	}
})
</script>
