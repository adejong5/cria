<template>
	<!-- A phone: the main button, over the page, above the navigation. -->
	<button
		v-if="ready"
		type="button"
		class="fixed bottom-[calc(4.5rem+env(safe-area-inset-bottom))] right-4 z-10 inline-flex size-14 cursor-pointer items-center justify-center rounded-full bg-primary text-on-primary shadow-lg md:hidden"
		aria-label="Add a task"
		data-quick-add
		@click="open = true"
	>
		<NavIcon :path="PLUS" />
	</button>
	<CDialog
		v-model:open="open"
		title="Add a task"
	>
		<!-- Made when it is opened, so that it starts empty and nothing is asked for it before. -->
		<QuickAdd
			v-if="open && ready"
			:label="label"
			:list="list"
			autofocus
			says
		/>
		<p class="mt-3 text-sm text-muted">
			Say when, where and how urgent: <span class="whitespace-nowrap">{{ example }}</span>
		</p>
	</CDialog>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted} from 'vue'
import {useRoute} from 'vue-router'
import {PREFIXES, type PrefixMode} from '@upstream/modules/quickAddMagic/prefixes'
import {useSession} from '@/auth/session'
import {takesTasks, useLists} from '@/client/queries/lists'
import NavIcon from '@/components/NavIcon.vue'
import QuickAdd from '@/components/tasks/QuickAdd.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {styleOf} from '@/quickadd/style'

/**
 * Quick add, from every screen: the Q key, the sidebar's button, and on a
 * phone the round button. A task goes to the list that is being looked
 * at, or to the inbox, unless the line names another. It stays open, for
 * several tasks in a row.
 */
const open = defineModel<boolean>('open', {default: false})

const PLUS = 'M12 5v14M5 12h14'

const route = useRoute()
const {user} = useSession()
const lists = useLists()
const ready = computed(() => user.value !== null)

const inbox = computed(() => user.value?.settings?.default_project_id || undefined)
// The list on screen, when tasks can be added to it.
const shown = computed(() => {
	const id = route.name === 'list' ? Number(route.params.id) : undefined
	return (lists.data.value ?? []).find(list => list.id === id && takesTasks(list))
})
const list = computed(() => shown.value?.id ?? inbox.value)
const label = computed(() => shown.value && shown.value.id !== inbox.value ? `Add a task to ${shown.value.title}` : 'Add a task to your inbox')

const example = computed(() => {
	const style = styleOf(user.value?.settings?.frontend_settings)
	const prefixes = style === 'off' ? undefined : PREFIXES[style as PrefixMode]
	return prefixes ? `Milk tomorrow at 5pm ${prefixes.project}Groceries ${prefixes.label}errands !3` : 'Milk'
})

// Q opens it, from anywhere but a place that is typed in or a dialog.
function onKey(event: KeyboardEvent): void {
	// A browser that fills a field in sends a key press without a key.
	if (event.key?.toLowerCase() !== 'q' || event.ctrlKey || event.metaKey || event.altKey || event.defaultPrevented || !ready.value) {
		return
	}
	const at = event.target instanceof Element ? event.target : null
	if (at?.closest('input, textarea, select, [contenteditable=""], [contenteditable="true"], dialog[open]')) {
		return
	}
	event.preventDefault()
	open.value = true
}

onMounted(() => document.addEventListener('keydown', onKey))
onBeforeUnmount(() => document.removeEventListener('keydown', onKey))
</script>
