<template>
	<CDialog
		:open="open && !aside"
		title="Ask"
		@update:open="shown"
	>
		<!-- Made when it is opened: it starts empty, and a question that is being answered is given up when it is closed. -->
		<AskPanel
			v-if="open"
			@task="aside = true"
		/>
	</CDialog>
</template>

<script setup lang="ts">
import {ref, watch} from 'vue'
import {useRoute} from 'vue-router'
import {useAi} from '@/client/queries/ai'
import AskPanel from '@/components/ask/AskPanel.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {useShortcut} from '@/layouts/shortcut'

/**
 * A question about one's tasks, from every screen: the A key, the
 * sidebar's button, and on a phone the half of the round button that
 * asks. It is over the screen that shows, which stays as it is.
 */
const open = ref(false)

// A task of the answer opens in the task's panel, which is part of the
// page: nothing of the page can be reached under a dialog. So the dialog
// steps aside when a task of the answer is opened, with what it has, and
// is there again when no task shows any more. By the opening, not by the
// address: Ask can be over a task already, and the address then changes to
// another task's, or not at all.
const route = useRoute()
const aside = ref(false)
watch(() => route.name === 'task', task => {
	if (!task) {
		aside.value = false
	}
})

/** The dialog was opened or closed: by the person, unless it only stepped aside. */
function shown(is: boolean): void {
	if (!aside.value) {
		open.value = is
	}
}

/** Opens it, and brings it back when it had stepped aside. */
function show(): void {
	aside.value = false
	open.value = true
}
defineExpose({show})

// Where the server has a language model that answers: nothing else leads here.
const {ready} = useAi()
useShortcut('a', show, () => ready.value)
</script>
