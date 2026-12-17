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
				:hint="PASSWORD_HINT"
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
			:to="{name: 'login', query: nextQuery(route.query.next)}"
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
import {ApiProblem, sayProblem} from '@/client/problem'
import {useToasts} from '@/components/ui/toasts'
import {nextQuery} from '@/auth/next'
import {PASSWORD_HINT, PASSWORD_MIN, PASSWORD_TOO_SHORT} from '@/auth/password'
import {CODE_EMAIL_NOT_CONFIRMED, signIn} from '@/auth/session'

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
const {show} = useToasts()

async function submit(): Promise<void> {
	problem.value = ''
	if (!username.value.trim() || !email.value.trim() || !password.value) {
		problem.value = 'Fill in all three.'
		return
	}
	if (password.value.length < PASSWORD_MIN) {
		problem.value = PASSWORD_TOO_SHORT
		return
	}
	busy.value = true
	try {
		if (await register()) {
			await enter()
		}
	} finally {
		busy.value = false
	}
}

/** Makes the account. Says what is wrong when the server won't. */
async function register(): Promise<boolean> {
	try {
		await authRegister({body: {username: username.value.trim(), email: email.value.trim(), password: password.value}})
		return true
	} catch (error) {
		problem.value = sayProblem(error)
		return false
	}
}

/** Signs in to the account just made, and goes on to the page first asked for. */
async function enter(): Promise<void> {
	try {
		// Signed in, the router sends them on to the page first asked for.
		await signIn({username: username.value.trim(), password: password.value})
	} catch (error) {
		if (error instanceof ApiProblem && error.code === CODE_EMAIL_NOT_CONFIRMED) {
			// The account is there, but it can't sign in yet.
			waitForEmail.value = true
		} else {
			// The account is there. Signing in is what didn't work.
			await router.replace({name: 'login', query: nextQuery(route.query.next)})
			show(sayProblem(error, 'Your account is made. Sign in to go on.'), {problem: true})
		}
	}
}
</script>
