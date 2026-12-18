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
			<CButton
				look="primary"
				class="mb-3"
				aria-keyshortcuts="q"
				@click="adding = true"
			>
				Add a task
			</CButton>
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
			<!-- The lists take the room that is left, and scroll when there are many. -->
			<div class="-mx-1 min-h-0 flex-1 overflow-y-auto px-1">
				<ListTree v-if="wide" />
			</div>
			<div class="mt-2 flex flex-col gap-1 border-t border-border px-3 pb-1 pt-3 text-sm text-muted">
				<p
					v-if="name"
					class="truncate font-medium text-text"
				>
					{{ name }}
				</p>
				<RouterLink
					v-for="link in secondaryNavigation"
					:key="link.name"
					:to="{name: link.name}"
					class="hover:text-text"
				>
					{{ link.label }}
				</RouterLink>
				<!-- Not a route of this app: the stock app, served beside it. -->
				<a
					:href="CLASSIC_HOME"
					class="hover:text-text"
				>Classic app</a>
				<SignOutButton plain />
			</div>
		</nav>

		<main
			id="main"
			class="min-h-0 flex-1 overflow-y-auto"
			tabindex="-1"
		>
			<PersonGate :needed="route.meta.needsPerson === true">
				<RouterView />
			</PersonGate>
		</main>

		<QuickAddBar v-model:open="adding" />

		<CToasts />

		<!-- A phone: navigation at the bottom, within reach of a thumb. -->
		<nav
			class="flex shrink-0 border-t border-border bg-surface pb-[env(safe-area-inset-bottom)] md:hidden"
			aria-label="Main"
		>
			<RouterLink
				v-for="item in phoneNavigation"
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
import {ref} from 'vue'
import {RouterLink, RouterView, useRoute} from 'vue-router'
import NavIcon from '@/components/NavIcon.vue'
import PersonGate from '@/components/PersonGate.vue'
import QuickAddBar from '@/components/tasks/QuickAddBar.vue'
import CButton from '@/components/ui/CButton.vue'
import CToasts from '@/components/ui/CToasts.vue'
import {navigation, phoneNavigation, secondaryNavigation} from '@/layouts/navigation'
import SignOutButton from '@/components/SignOutButton.vue'
import ListTree from '@/components/lists/ListTree.vue'
import {useSession} from '@/auth/session'
import {CLASSIC_HOME} from '@/router/classic'
import {useWide} from '@/layouts/wide'

const {name} = useSession()
const route = useRoute()
const adding = ref(false)
// The sidebar's lists are made only where the sidebar shows: on a phone they are the Lists screen.
const wide = useWide()

</script>
