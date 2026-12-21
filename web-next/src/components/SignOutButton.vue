<template>
	<button
		v-if="plain"
		type="button"
		class="cursor-pointer text-left hover:text-text disabled:opacity-60"
		:disabled="busy"
		@click="press"
	>
		Sign out
	</button>
	<CButton
		v-else
		:busy="busy"
		@click="press"
	>
		Sign out
	</CButton>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import CButton from '@/components/ui/CButton.vue'
import {signOut} from '@/auth/session'
import {leavePush} from '@/client/queries/notifications'

defineProps<{
	/** As a line of text among others, not a button with a frame. */
	plain?: boolean
}>()

const busy = ref(false)

// The router takes it from there: it shows the sign-in page.
async function press(): Promise<void> {
	busy.value = true
	try {
		// This browser gets no more pushes for them.
		await leavePush()
		await signOut()
	} finally {
		busy.value = false
	}
}
</script>
