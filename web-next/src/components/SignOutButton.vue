<template>
	<CButton
		:busy="busy"
		@click="leave"
	>
		Sign out
	</CButton>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {useRouter} from 'vue-router'
import {useQueryClient} from '@tanstack/vue-query'
import CButton from '@/components/ui/CButton.vue'
import {leave as signOut} from '@/auth/leave'

const router = useRouter()
const queries = useQueryClient()
const busy = ref(false)

async function leave(): Promise<void> {
	busy.value = true
	try {
		await signOut(router, queries)
	} finally {
		busy.value = false
	}
}
</script>
