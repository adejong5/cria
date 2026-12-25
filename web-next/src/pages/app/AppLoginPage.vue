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
		<p>
			You sign in on your server's own page, which opens in a browser:
			<span class="font-medium break-all">{{ server }}</span>
		</p>
		<p
			v-if="problem"
			class="text-sm text-danger"
			role="alert"
		>
			{{ problem }}
		</p>
		<CButton
			look="primary"
			:busy="busy"
			@click="begin"
		>
			Sign in
		</CButton>
		<RouterLink
			:to="{name: 'server'}"
			class="text-sm text-primary-text underline"
		>
			Use another server
		</RouterLink>
	</div>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {RouterLink, useRoute} from 'vue-router'
import {openOutside} from '@/app/outside'
import {serverAddress} from '@/app/server'
import {beginSignIn} from '@/app/signIn'
import {safeNext} from '@/auth/next'
import {signInNotice} from '@/auth/notices'
import CButton from '@/components/ui/CButton.vue'

// The Android app's sign-in screen. There is no form here: the person
// signs in on the server's own site, in a browser, and comes back signed
// in (app/signIn.ts).

const route = useRoute()
const server = serverAddress()
const busy = ref(false)
const problem = ref('')

/** What just happened on the way here: what the app's sign-in says, or what any sign-in page says. */
const notice = computed(() => {
	switch (route.query.notice) {
		case 'refused':
			return 'Nothing was signed in.'
		case 'not-ours':
			return 'That sign-in didn\'t start here, or took too long. Start again.'
		default:
			return signInNotice(route.query.notice)
	}
})

async function begin() {
	busy.value = true
	problem.value = ''
	try {
		// The page the person was on their way to is where they land, once signed in.
		openOutside(await beginSignIn(safeNext(route.query.next)))
	} catch {
		problem.value = 'The sign-in couldn\'t be started. Try again.'
	} finally {
		busy.value = false
	}
}
</script>
