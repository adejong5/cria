<template>
	<form
		class="flex flex-col gap-5"
		novalidate
		@submit.prevent="submit"
	>
		<h1 class="text-lg font-semibold">
			Where is your Cria?
		</h1>
		<CTextField
			v-model="typed"
			label="Server address"
			inputmode="url"
			autocomplete="url"
			hint="The address you open Cria at in a browser, like cria.example.com"
			:error="problem"
			required
		/>
		<CButton
			look="primary"
			type="submit"
			:busy="busy"
		>
			Continue
		</CButton>
	</form>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {useRouter} from 'vue-router'
import {checkServer, onThisDevice, readAddress, serverAddress, setServerAddress, withinReach} from '@/app/server'
import {forgetSignIn} from '@/app/signIn'
import {setupClient} from '@/client/http'
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'

// The Android app's first screen: it is not served by a server, so the
// person says where theirs is. Shown again from the sign-in screen, to
// name another one.

const router = useRouter()
// The app's own pages come over https; the same build in a browser on a computer does not.
const IN_APP_PAGE = window.location.protocol === 'https:'
const typed = ref(serverAddress())
const problem = ref('')
const busy = ref(false)

async function submit() {
	const address = readAddress(typed.value)
	if (address === null) {
		problem.value = 'This is not an address. It looks like cria.example.com.'
		return
	}
	if (!withinReach(address)) {
		problem.value = 'The app reaches a server only over https, and this address is plain http. Give the https address of your server.'
		return
	}
	busy.value = true
	problem.value = ''
	try {
		const found = await checkServer(address)
		if (found === 'unreachable') {
			problem.value = IN_APP_PAGE && onThisDevice(address)
				? 'No answer from there. Plain http on the phone itself is for a debug build of the app with a server on a computer beside it: the app as it is released needs your server\'s https address.'
				: 'No answer from there. Check the address and your connection. If both are right, the server may not let this app in yet: whoever runs it can find how in Cria\'s docs.'
			return
		}
		if (found === 'other') {
			problem.value = 'Something answers there, but it is not a Cria server. If a login page or a password stands in front of your server, it has to let the API through: whoever runs it can find how in Cria\'s docs.'
			return
		}
		if (address !== serverAddress()) {
			// Another server: a sign-in at the one before stays on neither.
			forgetSignIn()
		}
		setServerAddress(address)
		// Every request from here on goes there.
		setupClient()
		await router.replace({name: 'login'})
	} finally {
		busy.value = false
	}
}
</script>
