<template>
	<!-- Always on the page, so that a screen reader hears what is added to it. -->
	<div class="pointer-events-none fixed inset-x-0 bottom-20 z-30 flex flex-col items-center gap-2 px-4 md:bottom-6">
		<div
			class="flex flex-col items-center gap-2"
			role="status"
			aria-live="polite"
		>
			<CToastCard
				v-for="toast in calm"
				:key="toast.id"
				:toast="toast"
			/>
		</div>
		<div
			class="flex flex-col items-center gap-2"
			role="alert"
		>
			<CToastCard
				v-for="toast in problems"
				:key="toast.id"
				:toast="toast"
			/>
		</div>
	</div>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import CToastCard from '@/components/ui/CToastCard.vue'
import {useToasts} from '@/components/ui/toasts'

const {toasts} = useToasts()
const calm = computed(() => toasts.value.filter(toast => !toast.problem))
const problems = computed(() => toasts.value.filter(toast => toast.problem))
</script>
