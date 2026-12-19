<template>
	<img
		v-if="address"
		:src="address"
		:alt="alt"
		class="size-full object-contain"
		data-thumb
	>
	<!-- No small copy to show (the server makes none of this kind), or not yet. -->
	<span
		v-else
		class="flex size-full items-center justify-center text-sm text-muted"
		:aria-busy="preview.isPending.value"
	>{{ preview.isError.value ? 'No preview' : '…' }}</span>
</template>

<script setup lang="ts">
import {onBeforeUnmount, ref, watch} from 'vue'
import {type PreviewSize, usePreview} from '@/client/queries/attachments'

/**
 * A picture's small copy. Its bytes are asked for with the person's
 * sign-in and shown by an address that stands for them in this page
 * only, which is given back when it is no longer shown.
 */
const props = defineProps<{
	task: number
	attachment: number
	size: PreviewSize
	alt: string
}>()

const preview = usePreview(() => props.task, () => props.attachment, () => props.size)
const address = ref('')

function letGo(): void {
	if (address.value) {
		URL.revokeObjectURL(address.value)
		address.value = ''
	}
}

watch(() => preview.data.value, bytes => {
	letGo()
	if (bytes) {
		address.value = URL.createObjectURL(bytes)
	}
}, {immediate: true})
onBeforeUnmount(letGo)
</script>
