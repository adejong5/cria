<template>
	<section class="mx-auto flex max-w-xl flex-col gap-6 px-6 py-10">
		<h1 class="text-2xl font-semibold">
			{{ name || 'More' }}
		</h1>
		<nav
			class="flex flex-col"
			aria-label="More"
		>
			<RouterLink
				v-for="link in links"
				:key="link.name"
				:to="{name: link.name}"
				class="flex min-h-tap items-center border-b border-border"
			>
				{{ link.label }}
			</RouterLink>
			<a
				:href="classicScreen(undefined)"
				class="flex min-h-tap items-center border-b border-border"
			>Classic app</a>
		</nav>
		<SignOutButton />
	</section>
</template>

<script setup lang="ts">
import {RouterLink} from 'vue-router'
import SignOutButton from '@/components/SignOutButton.vue'
import {useSession} from '@/auth/session'
import {classicScreen} from '@/router/classic'

/** On a phone, what the sidebar has below the main screens. */
const {name} = useSession()

const links = [
	{name: 'look', label: 'Look and feel'},
	{name: 'about', label: 'About'},
] as const
</script>
