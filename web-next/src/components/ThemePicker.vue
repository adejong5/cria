<template>
	<div class="flex flex-col gap-5">
		<fieldset>
			<legend class="mb-2 text-sm font-medium">
				Theme
			</legend>
			<div class="grid gap-2 sm:grid-cols-2">
				<label
					v-for="theme in themes"
					:key="theme.id"
					class="relative flex min-h-tap cursor-pointer items-center gap-3 rounded-card border bg-surface px-3 py-2 has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-primary-text"
					:class="choice.theme === theme.id ? 'border-primary-text' : 'border-border'"
				>
					<input
						type="radio"
						:name="id + '-theme'"
						class="sr-only"
						:value="theme.id"
						:checked="choice.theme === theme.id"
						@change="choose({theme: theme.id})"
					>
					<!-- The theme's own two colours, whichever theme is in use. -->
					<span
						class="flex shrink-0"
						aria-hidden="true"
					>
						<span
							class="size-6 rounded-full border border-border"
							:style="{background: theme[mode].primary}"
						/>
						<span
							class="-ml-2 size-6 rounded-full border border-border"
							:style="{background: theme[mode].accent}"
						/>
					</span>
					<span class="flex flex-col">
						<span class="font-medium">{{ theme.name }}</span>
						<span class="text-sm text-muted">{{ theme.colours }}</span>
					</span>
				</label>
			</div>
		</fieldset>

		<fieldset>
			<legend class="mb-2 text-sm font-medium">
				Light or dark
			</legend>
			<div class="inline-flex rounded-control border border-border-strong bg-surface p-0.5">
				<label
					v-for="option in modes"
					:key="option.id"
					class="relative inline-flex min-h-tap cursor-pointer items-center rounded-control px-4 has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-primary-text"
					:class="choice.mode === option.id ? 'bg-primary-soft font-medium text-primary-text' : 'text-text'"
				>
					<input
						type="radio"
						:name="id + '-mode'"
						class="sr-only"
						:value="option.id"
						:checked="choice.mode === option.id"
						@change="choose({mode: option.id})"
					>
					{{ option.label }}
				</label>
			</div>
		</fieldset>
	</div>
</template>

<script setup lang="ts">
import {useId} from 'vue'
import {themes} from '@/theme/themes'
import {type ModeChoice, useTheme} from '@/theme/useTheme'

/**
 * Choosing a theme, and light or dark. The choice shows at once.
 *
 * Each label is `relative`: its hidden radio is placed by it. Placed by
 * the page instead, a radio far down a long screen makes the page itself
 * longer than the window, and choosing it scrolls the whole app away.
 */
const {choice, mode, choose} = useTheme()

// For the names of the two groups of options: a second picker on a page has its own.
const id = useId()

const modes: {id: ModeChoice, label: string}[] = [
	{id: 'system', label: 'As the device'},
	{id: 'light', label: 'Light'},
	{id: 'dark', label: 'Dark'},
]
</script>
