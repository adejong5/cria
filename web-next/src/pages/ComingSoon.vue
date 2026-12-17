<template>
	<section class="mx-auto flex max-w-xl flex-col items-center gap-3 px-6 py-16 text-center">
		<h1 class="text-2xl font-semibold">
			{{ title }}
		</h1>
		<p class="text-muted">
			This screen isn't built yet. Until it is, the classic app has it.
		</p>
		<a
			:href="classic"
			class="inline-flex min-h-tap items-center rounded-card bg-primary px-5 font-medium text-on-primary"
		>Open in the classic app</a>
	</section>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useRoute} from 'vue-router'
import {classicScreen} from '@/router/classic'
import {screenTitle} from '@/router'

const route = useRoute()
const title = computed(() => screenTitle(route) || 'Cria')
const classic = computed(() => classicScreen(route.name))
</script>
