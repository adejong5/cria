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
			<AuthCodeStep
				ref="codeField"
				v-model="totp"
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
import {nextTick, onMounted, ref, useTemplateRef} from 'vue'
import {RouterLink, useRoute, useRouter} from 'vue-router'
import CButton from '@/components/ui/CButton.vue'
import AuthCodeStep from '@/components/auth/AuthCodeStep.vue'
import {useQueryClient} from '@tanstack/vue-query'
import {fetchServerInfo} from '@/client/queries/info'
import {sayProblem} from '@/client/problem'
import {beginOpenId, finishOpenId} from '@/auth/openid'
import {signInWithOpenId} from '@/auth/session'

// Where an OpenID provider sends the browser back to, with a code to finish the sign-in.

const route = useRoute()
const router = useRouter()
const queries = useQueryClient()

// Read now: they are taken out of the address bar below.
const provider = String(route.params.provider)
const code = typeof route.query.code === 'string' ? route.query.code : ''
const refused = typeof route.query.error === 'string'
const state = route.query.state
const busy = ref(false)
const problem = ref('')
const needsCode = ref(false)
const codeField = useTemplateRef<InstanceType<typeof AuthCodeStep>>('codeField')
const totp = ref('')
let next = '/'

/**
 * With the authenticator code: to the provider once more. Its code from this
 * round is used up, so the two can only be sent together after a new round.
 */
async function finish(): Promise<void> {
	problem.value = ''
	if (!totp.value.trim()) {
		problem.value = 'Enter the code.'
		return
	}
	busy.value = true
	try {
		const data = await fetchServerInfo(queries)
		const found = data.auth?.openid_connect?.providers?.find(candidate => candidate.key === provider)
		if (!found) {
			problem.value = 'Signing in didn\'t work. Try again.'
			return
		}
		// A provider without a web address is refused there, and said below.
		window.location.assign(beginOpenId(found, next, totp.value.trim()))
	} catch (error) {
		problem.value = sayProblem(error, 'Signing in didn\'t work. Try again.')
	} finally {
		busy.value = false
	}
}

onMounted(async () => {
	// The code and state are of no more use in the address bar.
	await router.replace({path: route.path})
	const outcome = await finishOpenId({provider, code, refused, state}, signInWithOpenId)
	next = outcome.next
	switch (outcome.is) {
		case 'in':
			await router.replace(next)
			break
		case 'code':
			needsCode.value = true
			problem.value = outcome.problem
			await nextTick()
			codeField.value?.focus()
			break
		case 'failed':
			problem.value = outcome.problem
	}
})
</script>
