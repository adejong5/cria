<template>
	<div class="flex flex-col gap-5">
		<h1 class="text-lg font-semibold">
			{{ request === null ? 'This sign-in can\'t go on' : words.heading }}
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
				{{ sent.said }}
			</p>
			<!-- The way back is a link the device has to know: when nothing opened, the person tries it themselves. -->
			<a
				:href="sent.back"
				class="text-sm text-primary-text underline"
			>
				{{ words.back }}
			</a>
		</template>
		<template v-else-if="request">
			<!-- Which account it is has to be seen before it is given: nothing is offered until it is known. -->
			<p v-if="user">
				{{ words.who }} asks to use Cria as
				<strong class="font-semibold break-all">{{ account }}</strong>.
				It will be able to see and change everything you can.
			</p>
			<p
				v-else-if="userFailed"
				class="text-sm text-danger"
				role="alert"
			>
				Who is signed in here couldn't be loaded, so nothing can be signed in. Load the page again.
			</p>
			<p
				v-else
				class="text-muted"
				role="status"
			>
				One moment…
			</p>
			<p class="text-sm text-muted">
				Only go on if you started this from {{ words.it }} yourself, just now.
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
					:disabled="!user"
					@click="allow"
				>
					{{ words.yes }}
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
import {computed, ref, watch} from 'vue'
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

const {user, userFailed} = useSession()
const route = useRoute()
/** The account by its username, which is its own alone, with the name beside it when it has another. */
const account = computed(() => {
	const {username = '', name = ''} = user.value ?? {}
	return name && name !== username ? `${username} (${name})` : username
})
// Inside another page, that page could put the button under a finger. The
// server tells browsers not to show the app that way; this is for when
// something in between dropped what it said.
const framed = window.top !== window.self
// Read from the address as it is now: an app that asks again in the same
// tab is answered for what it asks then, not for what it asked first.
const read = computed(() => framed ? 'This page can\'t be used inside another page. Open it by itself.' : readAppRequest(route.query))
const request = computed(() => typeof read.value === 'string' ? null : read.value)
const refused = computed(() => typeof read.value === 'string' ? read.value : '')

/** What the asker is called, in each place it is named. */
const words = computed(() => request.value?.asker === 'program'
	? {
		heading: 'Sign in to a program?',
		who: 'A program on this device',
		it: 'the program',
		yes: 'Sign in to the program',
		back: 'Go back to the program',
		finish: 'Go back to the program to finish. If nothing happened there, go back from here. You can close this page after.',
	}
	: {
		heading: 'Sign in to the app?',
		who: 'An app on this device',
		it: 'the app',
		yes: 'Sign in to the app',
		back: 'Open the app',
		finish: 'Go back to the app to finish. If it didn\'t open by itself, open it from here. You can close this page after.',
	})

const busy = ref(false)
const problem = ref('')
/** Once answered: what is said, and the way back to the asker, which the browser was sent to. */
const sent = ref<{said: string, back: string} | null>(null)

// Another request: the answer to the one before is not its answer.
watch(read, () => {
	sent.value = null
	problem.value = ''
})

async function allow() {
	const asked = request.value
	if (asked === null || !user.value) {
		return
	}
	busy.value = true
	problem.value = ''
	try {
		const {data} = await oauthAuthorize({body: {
			response_type: 'code',
			client_id: asked.clientId,
			redirect_uri: asked.redirectUri,
			state: asked.state,
			code_challenge: asked.codeChallenge,
			code_challenge_method: 'S256',
		}})
		if (!data.code) {
			throw new Error('The server gave no code.')
		}
		// Asked anew while this was on its way: the code is for a request that is no longer the one shown.
		if (request.value !== asked) {
			return
		}
		// Not "signed in": whether it is depends on the asker taking it from here.
		const back = backToApp(asked, {code: data.code})
		sent.value = {said: words.value.finish, back}
		window.location.assign(back)
	} catch (error) {
		problem.value = sayProblem(error)
	} finally {
		busy.value = false
	}
}

function deny() {
	const asked = request.value
	if (asked === null) {
		return
	}
	const back = backToApp(asked, {error: 'access_denied'})
	sent.value = {said: 'Nothing was signed in. You can close this page.', back}
	window.location.assign(back)
}
</script>
