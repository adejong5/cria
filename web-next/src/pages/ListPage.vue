<template>
	<section class="mx-auto flex max-w-2xl flex-col gap-4 px-4 py-8">
		<div class="flex items-center gap-2">
			<h1 class="flex min-w-0 flex-1 items-center gap-3 px-1 text-2xl font-semibold">
				<span
					v-if="colour && !inbox"
					class="size-3 shrink-0 rounded-full"
					:style="{background: colour}"
					aria-hidden="true"
				/>
				{{ heading }}
			</h1>
			<!-- Not for the inbox, by whatever address: it is none of the list of lists, and has no menu there either. -->
			<ListMenu
				v-if="wanted && !isInbox"
				:id="wanted"
				:key="wanted"
			/>
		</div>
		<p
			v-if="lists.isError.value && !list"
			role="alert"
			class="px-1 text-danger"
		>
			{{ sayProblem(lists.error.value, 'The list couldn\'t be loaded.') }}
		</p>
		<!-- Not while a change is on its way: a list being archived is gone from the lists until the server answers. -->
		<p
			v-else-if="lists.isSuccess.value && !list && !changing"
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
import {computed} from 'vue'
import {useIsMutating} from '@tanstack/vue-query'
import {useRoute} from 'vue-router'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {CHANGING_LIST, useLists} from '@/client/queries/lists'
import ListMenu from '@/components/lists/ListMenu.vue'
import ListTasks from '@/components/tasks/ListTasks.vue'
import {cssColour} from '@/lists/colours'
import {useTabTitle} from '@/router/tabTitle'

// One list and its tasks. The inbox is a list too: the one new tasks go to
// when no other is named.

const route = useRoute()
const {user} = useSession()
const lists = useLists()
const inbox = computed(() => route.name === 'inbox')
// The inbox is a list too, and can be opened by its id as any list can.
const isInbox = computed(() => inbox.value || wanted.value === user.value?.settings?.default_project_id)
const wanted = computed(() => inbox.value ? user.value?.settings?.default_project_id : Number(route.params.id))
const list = computed(() => lists.data.value?.find(each => each.id === wanted.value))
const colour = computed(() => cssColour(list.value?.hex_color))
// Only what changes a list: a task checked meanwhile says nothing about whether the list is there.
// Any list's change, on purpose: a group that is archived or deleted takes the lists inside it along.
const changing = useIsMutating({mutationKey: CHANGING_LIST})
const heading = computed(() => inbox.value ? 'Inbox' : list.value?.title ?? (lists.isSuccess.value && !changing.value ? 'This list isn\'t here' : ''))

// The tab says the list's name; the inbox's is the screen's own.
useTabTitle(() => inbox.value ? undefined : list.value?.title)
</script>
