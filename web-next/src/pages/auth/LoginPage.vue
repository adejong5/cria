<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			Sign in
		</h1>

		<p
			v-if="notice"
			class="rounded-control bg-primary-soft px-3 py-2 text-sm text-primary-text"
			role="status"
		>
			{{ notice }}
		</p>

		<p
			v-if="info.isError.value"
			class="text-sm text-danger"
			role="alert"
		>
			The server can't be reached right now.
		</p>

		<form
			v-if="local"
			class="flex flex-col gap-4"
			novalidate
			@submit.prevent="submit"
		>
			<template v-if="!needsCode">
				<CTextField
					v-model="username"
					label="Username or email"
					autocomplete="username"
					required
				/>
				<CTextField
					v-model="password"
					label="Password"
					type="password"
					autocomplete="current-password"
					required
				/>
				<label class="flex min-h-tap cursor-pointer items-center gap-3">
					<input
						v-model="long"
						type="checkbox"
						class="size-5 accent-(--cria-primary)"
					>
					Stay signed in
				</label>
			</template>
			<template v-else>
				<AuthCodeStep
					ref="codeField"
					v-model="code"
				/>
			</template>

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
			<CButton
				v-if="needsCode"
				look="plain"
				@click="startOver"
			>
				Back
			</CButton>
		</form>

		<div
			v-if="providers.length && !needsCode"
			class="flex flex-col gap-2"
		>
			<p
				v-if="local"
				class="text-center text-sm text-muted"
			>
				or
			</p>
			<CButton
				v-for="provider in providers"
				:key="provider.key"
				@click="goTo(provider)"
			>
				Sign in with {{ provider.name || provider.key }}
			</CButton>
		</div>

		<p
			v-if="info.isSuccess.value && !local && !providers.length"
			class="text-muted"
		>
			This server has no way to sign in turned on.
		</p>

		<div
			v-if="local && !needsCode"
			class="flex flex-col gap-1 text-sm"
		>
			<RouterLink
				:to="{name: 'forgot-password'}"
				class="text-primary-text underline"
			>
				Forgot your password?
			</RouterLink>
			<RouterLink
				v-if="registration"
				:to="{name: 'register', query: nextQuery(route.query.next)}"
				class="text-primary-text underline"
			>
				Create an account
			</RouterLink>
		</div>
	</div>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, useTemplateRef} from 'vue'
import {RouterLink, useRoute} from 'vue-router'
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'
import AuthCodeStep from '@/components/auth/AuthCodeStep.vue'
import {useServerInfo} from '@/client/queries/info'
import type {Provider} from '@/client/generated/types.gen'
import {ApiProblem, sayProblem} from '@/client/problem'
import {nextQuery, safeNext} from '@/auth/next'
import {webAddress} from '@/auth/webAddress'
import {beginOpenId} from '@/auth/openid'
import {CODE_NEEDED, signIn} from '@/auth/session'

const route = useRoute()
const info = useServerInfo()

const local = computed(() => info.data.value?.auth?.local?.enabled ?? false)
const registration = computed(() => info.data.value?.auth?.local?.registration_enabled ?? false)
const providers = computed(() => info.data.value?.auth?.openid_connect?.enabled
	// A provider whose address isn't one can't be gone to: it gets no button.
	? (info.data.value.auth.openid_connect.providers ?? []).filter(provider => provider.key && webAddress(provider.auth_url) !== '')
	: [])

/** What just happened on the way here. */
const notice = computed(() => {
	switch (route.query.notice) {
		case 'password-set':
			return 'Your password is changed. Sign in with the new one.'
		case 'email-confirmed':
			return 'Your email address is confirmed. You can sign in now.'
		case 'signed-out':
			return 'You are signed out.'
		case 'codes-on':
			return 'Two-factor codes are on. Sign in again; you will be asked for a code.'
		default:
			return ''
	}
})

const username = ref('')
const password = ref('')
const long = ref(false)
const code = ref('')
const needsCode = ref(false)
const busy = ref(false)
const problem = ref('')
const codeField = useTemplateRef<InstanceType<typeof AuthCodeStep>>('codeField')

const next = computed(() => safeNext(route.query.next))

function startOver(): void {
	needsCode.value = false
	code.value = ''
	problem.value = ''
}

async function submit(): Promise<void> {
	problem.value = ''
	if (!username.value.trim() || !password.value) {
		problem.value = 'Enter your username and your password.'
		return
	}
	if (needsCode.value && !code.value.trim()) {
		problem.value = 'Enter the code.'
		return
	}
	busy.value = true
	try {
		await signIn({
			username: username.value.trim(),
			password: password.value,
			code: needsCode.value ? code.value.trim() : undefined,
			long: long.value,
		})
		// Signed in, the router sends them on to the page first asked for.
	} catch (error) {
		if (error instanceof ApiProblem && error.code === CODE_NEEDED && !needsCode.value) {
			needsCode.value = true
			await nextTick()
			codeField.value?.focus()
			return
		}
		problem.value = sayProblem(error)
	} finally {
		busy.value = false
	}
}

function goTo(provider: Provider): void {
	try {
		window.location.assign(beginOpenId(provider, next.value))
	} catch {
		problem.value = 'Signing in there isn\'t possible right now.'
	}
}
</script>
