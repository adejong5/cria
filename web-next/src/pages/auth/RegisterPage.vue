<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			Create an account
		</h1>

		<p
			v-if="info.isSuccess.value && !registration"
			class="text-muted"
		>
			This server doesn't take new accounts.
		</p>

		<p
			v-else-if="waitForEmail"
			class="rounded-control bg-primary-soft px-3 py-2 text-primary-text"
			role="status"
		>
			Your account is made. Check your email for a link to confirm your address, then sign in.
		</p>

		<form
			v-else
			class="flex flex-col gap-4"
			novalidate
			@submit.prevent="submit"
		>
			<CTextField
				v-model="username"
				label="Username"
				autocomplete="username"
				required
			/>
			<CTextField
				v-model="email"
				label="Email"
				type="email"
				autocomplete="email"
				required
			/>
			<CTextField
				v-model="password"
				label="Password"
				type="password"
				autocomplete="new-password"
				hint="At least 8 characters."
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
				Create account
			</CButton>
		</form>

		<RouterLink
			:to="{name: 'login', query: route.query.next ? {next: route.query.next} : {}}"
			class="text-sm text-primary-text underline"
		>
			Sign in instead
		</RouterLink>
	</div>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {RouterLink, useRoute, useRouter} from 'vue-router'
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {authRegister} from '@/client/generated/sdk.gen'
import {useServerInfo} from '@/client/queries/info'
import {sayProblem} from '@/client/problem'
import {safeNext} from '@/auth/next'
import {signIn} from '@/auth/session'

const route = useRoute()
const router = useRouter()
const info = useServerInfo()
const registration = computed(() => (info.data.value?.auth?.local?.enabled && info.data.value.auth.local.registration_enabled) ?? false)

const username = ref('')
const email = ref('')
const password = ref('')
const busy = ref(false)
const problem = ref('')
const waitForEmail = ref(false)

async function submit(): Promise<void> {
	problem.value = ''
	if (!username.value.trim() || !email.value.trim() || !password.value) {
		problem.value = 'Fill in all three.'
		return
	}
	if (password.value.length < 8) {
		problem.value = 'The password needs at least 8 characters.'
		return
	}
	busy.value = true
	try {
		await authRegister({body: {username: username.value.trim(), email: email.value.trim(), password: password.value}})
	} catch (error) {
		problem.value = sayProblem(error)
		busy.value = false
		return
	}
	try {
		await signIn({username: username.value.trim(), password: password.value})
		await router.replace(safeNext(route.query.next))
	} catch {
		// The account is there, but it can't sign in yet: the server wants
		// the email address confirmed first.
		waitForEmail.value = true
	} finally {
		busy.value = false
	}
}
</script>
