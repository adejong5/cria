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
		:class="{'px-3!': inset, 'border-transparent! bg-transparent!': inset && !listening}"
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
	/**
	 * The button is inside the field it speaks into: it has no outline or
	 * ground of its own while the microphone is off, and is as narrow as its
	 * sign. The field places it.
	 */
	inset?: boolean
}>()
</script>
