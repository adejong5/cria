<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			Reset your password
		</h1>

		<p
			v-if="sent"
			class="rounded-control bg-primary-soft px-3 py-2 text-primary-text"
			role="status"
		>
			If an account uses that address, a link to set a new password is on its way to it.
		</p>

		<form
			v-else
			class="flex flex-col gap-4"
			novalidate
			@submit.prevent="submit"
		>
			<CTextField
				v-model="email"
				label="Email"
				type="email"
				autocomplete="email"
				hint="The address of your account."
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
				Send the link
			</CButton>
		</form>

		<RouterLink
			:to="{name: 'login'}"
			class="text-sm text-primary-text underline"
		>
			Back to signing in
		</RouterLink>
	</div>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {RouterLink} from 'vue-router'
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {authPasswordToken} from '@/client/generated/sdk.gen'
import {ApiProblem, sayProblem} from '@/client/problem'

const email = ref('')
const busy = ref(false)
const problem = ref('')
const sent = ref(false)

async function submit(): Promise<void> {
	problem.value = ''
	if (!email.value.includes('@')) {
		problem.value = 'Enter the email address of your account.'
		return
	}
	busy.value = true
	try {
		await authPasswordToken({body: {email: email.value.trim()}})
		sent.value = true
	} catch (error) {
		// The server says when no account uses the address. This page
		// doesn't pass that on: it says the same either way.
		if (error instanceof ApiProblem && error.status === 404) {
			sent.value = true
		} else {
			problem.value = sayProblem(error)
		}
	} finally {
		busy.value = false
	}
}
</script>
