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
}>()
const emit = defineEmits<{load: []}>()

const root = useTemplateRef<HTMLElement>('root')
let watcher: IntersectionObserver | undefined

watch(root, element => {
	watcher?.disconnect()
	if (element && typeof IntersectionObserver !== 'undefined') {
		watcher = new IntersectionObserver(seen => {
			if (seen.some(entry => entry.isIntersecting) && props.more && !props.loading) {
				emit('load')
			}
		}, {rootMargin: '300px'})
		watcher.observe(element)
	}
}, {immediate: true, flush: 'post'})

// Still in view once a part has loaded: the next is wanted too.
watch(() => props.loading, loading => {
	if (!loading && root.value && watcher) {
		watcher.unobserve(root.value)
		watcher.observe(root.value)
	}
})

onBeforeUnmount(() => watcher?.disconnect())
</script>
