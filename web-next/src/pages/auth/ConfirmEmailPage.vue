<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			Confirming your email address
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
import {authConfirmEmail} from '@/client/generated/sdk.gen'
import {ApiProblem, sayProblem} from '@/client/problem'
import {takeLinkToken} from '@/auth/linkTokens'
import {done} from '@/pages/auth/done'

const router = useRouter()
const problem = ref('')
/** From the link in the email, and out of the address bar at once. */
const token = takeLinkToken('userEmailConfirm', useRoute(), router)

onMounted(async () => {
	if (!token) {
		problem.value = 'This link has no confirmation code in it.'
		return
	}
	try {
		await authConfirmEmail({body: {token}})
		await done(router, 'email-confirmed', 'Your email address is confirmed.')
	} catch (error) {
		problem.value = error instanceof ApiProblem && error.status < 500 && error.status !== 429
			? 'This link no longer works. It may have been used already.'
			: sayProblem(error)
	}
})
</script>
