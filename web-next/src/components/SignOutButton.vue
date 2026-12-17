<template>
	<button
		v-if="plain"
		type="button"
		class="cursor-pointer text-left hover:text-text disabled:opacity-60"
		:disabled="busy"
		@click="leave"
	>
		Sign out
	</button>
	<CButton
		v-else
		:busy="busy"
		@click="leave"
	>
		Sign out
	</CButton>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {useRouter} from 'vue-router'
import CButton from '@/components/ui/CButton.vue'
import {leave as signOut} from '@/auth/leave'

defineProps<{
	/** As a line of text among others, not a button with a frame. */
	plain?: boolean
}>()

const router = useRouter()
const busy = ref(false)

async function leave(): Promise<void> {
	busy.value = true
	try {
		await signOut(router)
	} finally {
		busy.value = false
	}
}
</script>
