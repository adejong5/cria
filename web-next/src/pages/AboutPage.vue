<template>
	<section class="mx-auto flex max-w-xl flex-col gap-4 px-6 py-12">
		<h1 class="text-2xl font-semibold">
			About
		</h1>
		<p>Cria is a to-do app with sharable lists. Built on Vikunja.</p>
		<p
			v-if="isPending"
			class="text-muted"
		>
			Asking the server…
		</p>
		<p
			v-else-if="isError"
			role="alert"
			class="text-danger"
		>
			The server can't be reached right now.
		</p>
		<dl
			v-else
			class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1"
		>
			<dt class="text-muted">
				Server version
			</dt>
			<dd>{{ data?.version }}</dd>
		</dl>
		<RouterLink
			:to="{name: 'look'}"
			class="self-start text-primary-text hover:underline"
		>
			Look and feel: the themes and the parts the app is built from
		</RouterLink>
	</section>
</template>

<script setup lang="ts">
import {RouterLink} from 'vue-router'
import {useServerInfo} from '@/client/queries/info'

const {data, isPending, isError} = useServerInfo()
</script>
