<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			Signing in
		</h1>

		<form
			v-if="needsCode"
			class="flex flex-col gap-4"
			novalidate
			@submit.prevent="finish"
		>
			<p class="text-muted">
				Enter the code from your authenticator app.
			</p>
			<CTextField
				v-model="totp"
				label="Code"
				autocomplete="one-time-code"
				inputmode="numeric"
				required
			/>
			<p
				v-if="problem"
				class="text-sm text-danger"
				role="alert"
			>
				{{ problem }}
			</p>
			<CButton
				look="primary"
				type="submit"
				:busy="busy"
			>
				Sign in
			</CButton>
		</form>

		<template v-else>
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
		</template>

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
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {ApiProblem, sayProblem} from '@/client/problem'
import {safeNext} from '@/auth/next'
import {endOpenId, redirectUrl} from '@/auth/openid'
import {CODE_NEEDED, signInWithOpenId} from '@/auth/session'

/** Where an OpenID provider sends the browser back to, with a code to finish the sign-in. */
const route = useRoute()
const router = useRouter()

const provider = String(route.params.provider)
const code = typeof route.query.code === 'string' ? route.query.code : ''
const busy = ref(false)
const problem = ref('')
const needsCode = ref(false)
const totp = ref('')
let next = '/'

async function finish(): Promise<void> {
	problem.value = ''
	busy.value = true
	try {
		await signInWithOpenId(provider, code, redirectUrl(provider), needsCode.value ? totp.value.trim() : undefined)
		await router.replace(next)
	} catch (error) {
		if (error instanceof ApiProblem && error.code === CODE_NEEDED && !needsCode.value) {
			needsCode.value = true
			return
		}
		problem.value = sayProblem(error, 'Signing in didn\'t work. Try again.')
	} finally {
		busy.value = false
	}
}

onMounted(async () => {
	const attempt = endOpenId(route.query.state)
	next = safeNext(attempt.next)
	// The code and state are of no more use in the address bar.
	await router.replace({path: route.path})
	if (typeof route.query.error === 'string' || !code) {
		problem.value = 'The sign-in was cancelled, or the provider refused it.'
		return
	}
	if (!attempt.ours) {
		// Not an answer to a question this browser asked: someone else's
		// link, or a page loaded twice.
		problem.value = 'This sign-in wasn\'t started here, or it was already used. Start again.'
		return
	}
	await finish()
})
</script>
