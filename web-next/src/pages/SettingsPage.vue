<template>
	<section class="mx-auto flex max-w-xl flex-col gap-8 px-6 py-10">
		<h1 class="text-2xl font-semibold">
			Settings
		</h1>
		<ProfileSection />
		<GeneralSection />
		<AppSection />
		<RemindersSection />
		<HoursSection />
		<EstimatesSection />
		<nav
			class="flex flex-col border-t border-border pt-6"
			aria-label="More settings"
		>
			<RouterLink
				v-for="link in MORE"
				:key="link.name"
				:to="{name: link.name}"
				class="flex min-h-tap flex-col justify-center border-b border-border py-2"
			>
				<span class="text-primary-text">{{ link.label }}</span>
				<span class="text-sm text-muted">{{ link.about }}</span>
			</RouterLink>
		</nav>
		<SecuritySection />
		<TokensSection />
	</section>
</template>

<script setup lang="ts">
import {RouterLink} from 'vue-router'
import AppSection from '@/components/settings/AppSection.vue'
import EstimatesSection from '@/components/settings/EstimatesSection.vue'
import GeneralSection from '@/components/settings/GeneralSection.vue'
import HoursSection from '@/components/settings/HoursSection.vue'
import ProfileSection from '@/components/settings/ProfileSection.vue'
import RemindersSection from '@/components/settings/RemindersSection.vue'
import SecuritySection from '@/components/settings/SecuritySection.vue'
import TokensSection from '@/components/settings/TokensSection.vue'

// The person's own settings, on one page. Each section saves for itself
// (components/settings/). Two have pages of their own, which were there
// first: they are linked from here.

const MORE = [
	{name: 'notification-settings', label: 'Notifications', about: 'Push on this device, and what to be notified about.'},
	{name: 'calendar-settings', label: 'Google Calendar', about: 'Which of your calendars show, and timed tasks as events.'},
] as const
</script>
