<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			{{ request === null ? 'This sign-in can\'t go on' : heading }}
		</h1>
		<p
			v-if="refused"
			class="text-sm text-danger"
			role="alert"
		>
			{{ refused }}
		</p>
		<template v-else-if="sent">
			<p
				class="text-muted"
				role="status"
			>
				{{ sent === 'yes' ? 'Signed in. You can go back to the app now, and close this page.' : 'Nothing was signed in. You can close this page.' }}
			</p>
		</template>
		<template v-else-if="request">
			<p>
				{{ request.asker === 'app' ? 'An app on this device' : 'A program on this device' }} asks to use Cria as
				<strong class="font-semibold">{{ name || 'you' }}</strong>.
				It will be able to see and change everything you can.
			</p>
			<p class="text-sm text-muted">
				Only go on if you started this from the app yourself, just now.
			</p>
			<p
				v-if="problem"
				class="text-sm text-danger"
				role="alert"
			>
				{{ problem }}
			</p>
			<div class="flex flex-col gap-2">
				<CButton
					look="primary"
					:busy="busy"
					@click="allow"
				>
					Sign in to the app
				</CButton>
				<CButton
					:disabled="busy"
					@click="deny"
				>
					Don't sign in
				</CButton>
			</div>
		</template>
	</div>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useRoute} from 'vue-router'
import {oauthAuthorize} from '@/client/generated/sdk.gen'
import {sayProblem} from '@/client/problem'
import {backToApp, readAppRequest} from '@/auth/appSignIn'
import {useSession} from '@/auth/session'
import CButton from '@/components/ui/CButton.vue'

// An app sent the browser here to be signed in (auth/appSignIn.ts). The
// person is signed in to this site by now: the router asked first. Nothing
// is given to the app until they say so here: a link to this page could be
// made by anyone, and opened by a tap on it.

const {name} = useSession()
const read = readAppRequest(useRoute().query)
const request = typeof read === 'string' ? null : read
const refused = typeof read === 'string' ? read : ''
const heading = computed(() => request?.asker === 'app' ? 'Sign in to the app?' : 'Sign in to a program?')

const busy = ref(false)
const problem = ref('')
const sent = ref<'yes' | 'no' | ''>('')

async function allow() {
	if (request === null) {
		return
	}
	busy.value = true
	problem.value = ''
	try {
		const {data} = await oauthAuthorize({body: {
			response_type: 'code',
			client_id: request.clientId,
			redirect_uri: request.redirectUri,
			state: request.state,
			code_challenge: request.codeChallenge,
			code_challenge_method: 'S256',
		}})
		if (!data.code) {
			throw new Error('The server gave no code.')
		}
		sent.value = 'yes'
		window.location.assign(backToApp(request, {code: data.code}))
	} catch (error) {
		problem.value = sayProblem(error)
	} finally {
		busy.value = false
	}
}

function deny() {
	if (request === null) {
		return
	}
	sent.value = 'no'
	window.location.assign(backToApp(request, {error: 'access_denied'}))
}
</script>
