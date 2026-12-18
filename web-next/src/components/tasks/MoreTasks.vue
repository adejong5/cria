<template>
	<div
		v-if="more"
		ref="root"
		class="flex justify-center py-2"
	>
		<CButton
			look="plain"
			:busy="loading"
			@click="emit('load')"
		>
			Show more
		</CButton>
	</div>
</template>

<script setup lang="ts">
import {onBeforeUnmount, useTemplateRef, watch} from 'vue'
import CButton from '@/components/ui/CButton.vue'

/**
 * The end of what is loaded of a long list. Scrolling to it loads the
 * next part; so does its button, for a keyboard and where the browser
 * can't tell what is in view.
 */
const props = defineProps<{
	/** Whether there is more to load. */
	more: boolean
	loading: boolean
	/**
	 * Whether the last try to load failed. Then only the button loads:
	 * coming into view doesn't, or a server that is down would be asked
	 * over and over.
	 */
	failed?: boolean
}>()
const emit = defineEmits<{load: []}>()

const root = useTemplateRef<HTMLElement>('root')
let watcher: IntersectionObserver | undefined

watch(root, element => {
	watcher?.disconnect()
	if (element && typeof IntersectionObserver !== 'undefined') {
		watcher = new IntersectionObserver(seen => {
			if (seen.some(entry => entry.isIntersecting) && props.more && !props.loading && !props.failed) {
				emit('load')
			}
		}, {rootMargin: '300px'})
		watcher.observe(element)
	}
}, {immediate: true, flush: 'post'})

// Still in view once a part has loaded: the next is wanted too. Asked
// after the parent has said how the load went (`failed`).
watch(() => props.loading, loading => {
	if (!loading && !props.failed && root.value && watcher) {
		watcher.unobserve(root.value)
		watcher.observe(root.value)
	}
}, {flush: 'post'})

onBeforeUnmount(() => watcher?.disconnect())
</script>
