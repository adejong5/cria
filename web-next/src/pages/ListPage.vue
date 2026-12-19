<template>
	<section class="mx-auto flex max-w-2xl flex-col gap-4 px-4 py-8">
		<h1 class="flex items-center gap-3 px-1 text-2xl font-semibold">
			<span
				v-if="colour && !inbox"
				class="size-3 shrink-0 rounded-full"
				:style="{background: colour}"
				aria-hidden="true"
			/>
			{{ heading }}
		</h1>
		<p
			v-if="lists.isError.value && !list"
			role="alert"
			class="px-1 text-danger"
		>
			{{ sayProblem(lists.error.value, 'The list couldn\'t be loaded.') }}
		</p>
		<p
			v-else-if="lists.isSuccess.value && !list"
			class="px-1 text-muted"
		>
			It may have been deleted or archived, or it isn't shared with you.
		</p>
		<ListTasks
			v-else-if="list"
			:key="list.id"
			:list="list"
			:inbox="inbox"
		/>
	</section>
</template>

<script setup lang="ts">
import {computed, watchEffect} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useLists} from '@/client/queries/lists'
import ListTasks from '@/components/tasks/ListTasks.vue'
import {cssColour} from '@/lists/colours'

// One list and its tasks. The inbox is a list too: the one new tasks go to
// when no other is named.

const route = useRoute()
const {user} = useSession()
const lists = useLists()
const inbox = computed(() => route.name === 'inbox')
const wanted = computed(() => inbox.value ? user.value?.settings?.default_project_id : Number(route.params.id))
const list = computed(() => lists.data.value?.find(each => each.id === wanted.value))
const colour = computed(() => cssColour(list.value?.hex_color))
const heading = computed(() => inbox.value ? 'Inbox' : list.value?.title ?? (lists.isSuccess.value ? 'This list isn\'t here' : ''))

// The tab says the list's name. Said again whenever the address changes:
// a task's panel, open over this screen, says the task's meanwhile.
const router = useRouter()
watchEffect(() => {
	if (router.currentRoute.value.name !== 'task' && !inbox.value && list.value?.title) {
		document.title = `${list.value.title} · Cria`
	}
})
</script>
