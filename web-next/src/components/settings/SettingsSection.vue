<template>
	<section
		class="flex flex-col gap-4 border-t border-border pt-6"
		:aria-labelledby="id"
		:data-section="name"
	>
		<h2
			:id="id"
			class="text-lg font-semibold"
		>
			{{ title }}
		</h2>
		<slot />
		<p
			v-if="failed"
			class="text-danger"
			role="alert"
		>
			{{ failed }}
		</p>
		<p
			v-else-if="saved"
			class="text-sm text-muted"
			role="status"
			data-saved
		>
			{{ saved }}
		</p>
	</section>
</template>

<script setup lang="ts">
import {useId} from 'vue'

/** A section of the settings page: its heading, what is in it, and how the last change went. */
defineProps<{
	/** For links to the section, and tests. */
	name: string
	title: string
	/** What was saved last, as a sentence. */
	saved?: string
	/** What went wrong with the last change. */
	failed?: string
}>()

const id = useId()
</script>
