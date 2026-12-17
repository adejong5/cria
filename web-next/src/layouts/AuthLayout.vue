<template>
	<div class="flex min-h-full flex-col items-center justify-center gap-6 px-4 py-10">
		<div class="flex items-center gap-3 text-2xl font-semibold">
			<img
				src="/favicon.svg"
				alt=""
				width="40"
				height="40"
				class="rounded-control"
			>
			Cria
		</div>
		<main class="w-full max-w-sm rounded-card border border-border bg-surface p-6">
			<RouterView />
		</main>
		<CToasts />
	</div>
</template>

<script setup lang="ts">
import {RouterView} from 'vue-router'
import CToasts from '@/components/ui/CToasts.vue'
</script>
