<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			Set a new password
		</h1>

		<template v-if="!token">
			<p class="text-muted">
				This link has no reset code in it. Ask for a new one.
			</p>
			<RouterLink
				:to="{name: 'forgot-password'}"
				class="text-sm text-primary-text underline"
			>
				Reset your password
			</RouterLink>
		</template>

		<form
			v-else
			class="flex flex-col gap-4"
			novalidate
			@submit.prevent="submit"
		>
			<CTextField
				v-model="password"
				label="New password"
				type="password"
				autocomplete="new-password"
				:hint="`${PASSWORD_HINT} You are signed out everywhere else.`"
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
				Set password
			</CButton>
		</form>
	</div>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {RouterLink, useRoute, useRouter} from 'vue-router'
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {authPasswordReset} from '@/client/generated/sdk.gen'
import {sayProblem} from '@/client/problem'
import {takeLinkToken} from '@/auth/linkTokens'
import {PASSWORD_HINT, PASSWORD_MIN, PASSWORD_TOO_SHORT} from '@/auth/password'
import {done} from '@/pages/auth/done'

const router = useRouter()

/** From the link in the email, and out of the address bar at once. */
const token = takeLinkToken('userPasswordReset', useRoute(), router)
const password = ref('')
const busy = ref(false)
const problem = ref('')

async function submit(): Promise<void> {
	problem.value = ''
	if (password.value.length < PASSWORD_MIN) {
		problem.value = PASSWORD_TOO_SHORT
		return
	}
	busy.value = true
	try {
		await authPasswordReset({body: {token, new_password: password.value}})
		await done(router, 'password-set', 'Your new password is set.')
	} catch (error) {
		problem.value = sayProblem(error)
	} finally {
		busy.value = false
	}
}
</script>
