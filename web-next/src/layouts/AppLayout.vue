<template>
	<div class="flex h-full flex-col md:flex-row">
		<a
			href="#main"
			class="sr-only focus:not-sr-only focus:absolute focus:left-2 focus:top-2 focus:z-10 focus:rounded-card focus:bg-surface focus:px-3 focus:py-2"
		>
			Skip to content
		</a>

		<!-- Wide screens: a sidebar. -->
		<nav
			class="hidden w-60 shrink-0 flex-col border-r border-border bg-surface-alt p-3 md:flex"
			aria-label="Main"
		>
			<RouterLink
				:to="{name: 'today'}"
				class="mb-4 flex items-center gap-2 px-2 py-1 text-lg font-semibold"
			>
				<img
					src="/favicon.svg"
					alt=""
					width="28"
					height="28"
					class="rounded-md"
				>
				Cria
			</RouterLink>
			<ul class="flex flex-col gap-1">
				<li
					v-for="item in navigation"
					:key="item.name"
				>
					<RouterLink
						:to="{name: item.name}"
						class="flex min-h-tap items-center gap-3 rounded-card px-3 text-muted hover:bg-primary-soft hover:text-text"
						active-class="bg-primary-soft font-medium !text-primary-text"
					>
						<NavIcon :path="item.icon" />
						{{ item.label }}
					</RouterLink>
				</li>
			</ul>
			<div class="mt-auto flex flex-col gap-1 px-3 pb-1 text-sm text-muted">
				<p
					v-if="name"
					class="truncate font-medium text-text"
				>
					{{ name }}
				</p>
				<RouterLink
					:to="{name: 'about'}"
					class="hover:text-text"
				>
					About
				</RouterLink>
				<RouterLink
					:to="{name: 'look'}"
					class="hover:text-text"
				>
					Look and feel
				</RouterLink>
				<!-- Not a route of this app: the stock app, served beside it. -->
				<a
					:href="classicScreen(undefined)"
					class="hover:text-text"
				>Classic app</a>
				<button
					type="button"
					class="cursor-pointer text-left hover:text-text"
					@click="leave"
				>
					Sign out
				</button>
			</div>
		</nav>

		<main
			id="main"
			class="min-h-0 flex-1 overflow-y-auto"
			tabindex="-1"
		>
			<RouterView />
		</main>

		<CToasts />

		<!-- A phone: navigation at the bottom, within reach of a thumb. -->
		<nav
			class="flex shrink-0 border-t border-border bg-surface pb-[env(safe-area-inset-bottom)] md:hidden"
			aria-label="Main"
		>
			<RouterLink
				v-for="item in [...navigation, more]"
				:key="item.name"
				:to="{name: item.name}"
				class="flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 text-xs text-muted"
				active-class="font-medium !text-primary-text"
			>
				<NavIcon :path="item.icon" />
				{{ item.label }}
			</RouterLink>
		</nav>
	</div>
</template>

<script setup lang="ts">
import {RouterLink, RouterView, useRouter} from 'vue-router'
import {useQueryClient} from '@tanstack/vue-query'
import NavIcon from '@/components/NavIcon.vue'
import CToasts from '@/components/ui/CToasts.vue'
import {more, navigation} from '@/layouts/navigation'
import {leave as signOut} from '@/auth/leave'
import {useSession} from '@/auth/session'
import {classicScreen} from '@/router/classic'

const {name} = useSession()
const router = useRouter()
const queries = useQueryClient()

const leave = () => signOut(router, queries)
</script>
