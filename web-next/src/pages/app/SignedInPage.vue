<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			Signing in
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
			:to="{name: 'login'}"
			class="text-sm text-primary-text underline"
		>
			Back to signing in
		</RouterLink>
	</div>
</template>

<script setup lang="ts">
import {onMounted, ref} from 'vue'
import {RouterLink, useRoute, useRouter} from 'vue-router'
import {finishSignIn} from '@/app/signIn'
import {safeNext} from '@/auth/next'
import {ApiProblem, sayProblem} from '@/client/problem'

// Where the browser comes back to, in the Android app, with the code of a
// sign-in (app/signIn.ts). The code is taken out of the address at once.

const router = useRouter()
const query = {...useRoute().query}
const problem = ref('')

onMounted(async () => {
	await router.replace({name: 'signed-in'})
	try {
		const how = await finishSignIn(query)
		await router.replace(typeof how === 'string' ? {name: 'login', query: {notice: how}} : safeNext(how.next))
	} catch (error) {
		problem.value = error instanceof ApiProblem && error.status < 500 && error.status !== 429
			? 'The server didn\'t take this sign-in. It may have taken too long. Start again.'
			: sayProblem(error)
	}
})
</script>
