<template>
	<!-- A phone: the main button, over the page, above the navigation. Where the server has a language model, it has a half that asks. Its height and place decide the room AppLayout leaves under a page. -->
	<div
		v-if="ready"
		class="fixed bottom-[calc(4.5rem+env(safe-area-inset-bottom))] right-4 z-10 inline-flex h-14 items-stretch overflow-hidden rounded-full bg-primary text-on-primary shadow-lg md:hidden"
	>
		<template v-if="answers">
			<button
				type="button"
				class="inline-flex w-13 cursor-pointer items-center justify-center pl-1.5"
				aria-label="Ask about your tasks"
				data-ask-open
				@click="emit('ask')"
			>
				<NavIcon :path="ASK" />
			</button>
			<span
				class="my-3.5 w-px bg-on-primary opacity-40"
				aria-hidden="true"
			/>
		</template>
		<button
			type="button"
			class="inline-flex cursor-pointer items-center justify-center"
			:class="answers ? 'w-13 pr-1.5' : 'w-14'"
			aria-label="Add a task"
			data-quick-add
			@click="open = true"
		>
			<NavIcon :path="PLUS" />
		</button>
	</div>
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
import {computed} from 'vue'
import {useSession} from '@/auth/session'
import {useAi} from '@/client/queries/ai'
import {takesTasks, useLists} from '@/client/queries/lists'
import NavIcon from '@/components/NavIcon.vue'
import QuickAdd from '@/components/tasks/QuickAdd.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {ASK} from '@/layouts/navigation'
import {useScreen} from '@/layouts/screen'
import {useShortcut} from '@/layouts/shortcut'
import {prefixesOf, styleOf} from '@/quickadd/style'

/**
 * Quick add, from every screen: the Q key, the sidebar's button, and on a
 * phone the round button. A task goes to the list that is being looked
 * at, or to the inbox, unless the line names another. It stays open, for
 * several tasks in a row.
 *
 * The round button is where a question is asked from too: `ask` says
 * that it is wanted (AskDialog).
 */
const open = defineModel<boolean>('open', {default: false})
const emit = defineEmits<{ask: []}>()

const PLUS = 'M12 5v14M5 12h14'

const screen = useScreen()
const {user} = useSession()
const lists = useLists()
const ready = computed(() => user.value !== null)
const {ready: answers} = useAi()

const inbox = computed(() => user.value?.settings?.default_project_id || undefined)
// The list on screen, when tasks can be added to it.
const shown = computed(() => {
	const id = screen.value.name === 'list' ? Number(screen.value.params.id) : undefined
	return (lists.data.value ?? []).find(list => list.id === id && takesTasks(list))
})
const list = computed(() => shown.value?.id ?? inbox.value)
const label = computed(() => shown.value && shown.value.id !== inbox.value ? `Add a task to ${shown.value.title}` : 'Add a task to your inbox')

const example = computed(() => {
	const prefixes = prefixesOf(styleOf(user.value?.settings?.frontend_settings))
	return prefixes ? `Milk tomorrow at 5pm ${prefixes.project}Groceries ${prefixes.label}errands !2` : 'Milk'
})

// Q opens it.
useShortcut('q', () => {
	open.value = true
}, () => ready.value)
</script>
