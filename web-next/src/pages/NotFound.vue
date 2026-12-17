<template>
	<section class="mx-auto flex max-w-xl flex-col items-center gap-3 px-6 py-16 text-center">
		<h1 class="text-2xl font-semibold">
			Nothing here
		</h1>
		<p class="text-muted">
			That page doesn't exist, or it has moved.
		</p>
		<RouterLink
			:to="{name: 'today'}"
			class="inline-flex min-h-tap items-center rounded-card bg-primary px-5 font-medium text-on-primary"
		>
			Back to Today
		</RouterLink>
		<a
			:href="classicScreen(undefined)"
			class="text-sm text-muted underline"
		>Open the classic app</a>
	</section>
</template>

<script setup lang="ts">
import {RouterLink} from 'vue-router'
import {classicScreen} from '@/router/classic'
</script>
