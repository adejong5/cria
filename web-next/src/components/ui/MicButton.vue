<template>
	<!-- Where the server can write down what is said: tap, say it, tap. -->
	<CButton
		:look="listening ? 'danger' : 'quiet'"
		:busy="writing"
		:disabled="disabled"
		:aria-label="listening ? 'Stop, I\'m done' : 'Say it'"
		:title="listening ? 'Stop, I\'m done' : 'Say it'"
		:aria-pressed="listening"
		data-ai="mic"
	>
		<MicIcon class="size-5" />
	</CButton>
</template>

<script setup lang="ts">
import CButton from '@/components/ui/CButton.vue'
import MicIcon from '@/components/ui/MicIcon.vue'

// The microphone's button of a field that can be spoken into (tasks/dictation.ts).

defineProps<{
	/** The microphone is on: the button ends it. */
	listening: boolean
	/** What was said is being written down. */
	writing: boolean
	disabled?: boolean
}>()
</script>
