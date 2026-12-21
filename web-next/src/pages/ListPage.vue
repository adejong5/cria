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
		<!-- A group has no tasks of its own: its lists, to go on from. -->
		<div
			v-else-if="list?.is_group"
			data-group-lists
			class="flex flex-col gap-2 px-1"
		>
			<p class="text-muted">
				{{ within.length ? 'A group of lists:' : 'A group, with no lists in it yet.' }}
			</p>
			<ul class="flex flex-col">
				<li
					v-for="each in within"
					:key="each.id"
				>
					<RouterLink
						:to="{name: 'list', params: {id: each.id}}"
						class="flex min-h-tap items-center rounded-card px-2 hover:bg-primary-soft"
					>
						{{ each.title }}
					</RouterLink>
				</li>
			</ul>
		</div>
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
import {RouterLink, useRoute} from 'vue-router'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useLists} from '@/client/queries/lists'
import ListTasks from '@/components/tasks/ListTasks.vue'
import {cssColour} from '@/lists/colours'
import {buildTree, findNode} from '@/lists/tree'
import {useTabTitle} from '@/router/tabTitle'

// One list and its tasks. The inbox is a list too: the one new tasks go to
// when no other is named. A group, which the sidebar doesn't lead to, shows
// its lists.

const route = useRoute()
const {user} = useSession()
const lists = useLists()
const inbox = computed(() => route.name === 'inbox')
const wanted = computed(() => inbox.value ? user.value?.settings?.default_project_id : Number(route.params.id))
const list = computed(() => lists.data.value?.find(each => each.id === wanted.value))
/** The lists of a group, in their order. Worked out for a group only. */
const within = computed(() => list.value?.is_group
	? (findNode(buildTree(lists.data.value ?? []), list.value.id)?.children ?? []).map(node => node.list)
	: [])
const colour = computed(() => cssColour(list.value?.hex_color))
const heading = computed(() => inbox.value ? 'Inbox' : list.value?.title ?? (lists.isSuccess.value ? 'This list isn\'t here' : ''))

// The tab says the list's name; the inbox's is the screen's own.
useTabTitle(() => inbox.value ? undefined : list.value?.title)
</script>
