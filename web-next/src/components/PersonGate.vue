<template>
	<slot v-if="!needed || user" />
	<div
		v-else-if="userFailed && !quiet"
		class="mx-auto flex max-w-xl flex-col items-start gap-3 px-5 py-8"
	>
		<p
			class="text-danger"
			role="alert"
		>
			Your account couldn't be loaded. Check your connection and try again.
		</p>
		<CButton @click="retryUser()">
			Try again
		</CButton>
	</div>
	<p
		v-else-if="!quiet"
		class="px-5 py-8 text-muted"
		role="status"
	>
		Loading…
	</p>
</template>

<script setup lang="ts">
import {retryUser, useSession} from '@/auth/session'
import CButton from '@/components/ui/CButton.vue'

/**
 * Holds a screen back until the person's account is loaded. Being signed
 * in is known before who it is: a screen that reads their time zone or
 * their inbox would start with the wrong ones, and ask the server twice.
 */
defineProps<{
	/** Whether the screen reads the person's settings. One that doesn't is shown at once. */
	needed: boolean
	/** Shows nothing while it waits: a second gate on a screen leaves the saying to the first. */
	quiet?: boolean
}>()

// While it is asked again, the screen says "Loading…" as it did the first time.
const {user, userFailed} = useSession()
</script>
