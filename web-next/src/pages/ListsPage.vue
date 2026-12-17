<template>
	<section class="mx-auto flex max-w-xl flex-col gap-6 px-4 py-8">
		<h1 class="px-3 text-2xl font-semibold">
			Lists
		</h1>
		<ListTree />

		<div class="flex flex-col gap-2 px-3">
			<label class="flex min-h-tap cursor-pointer items-center gap-3">
				<input
					v-model="showArchived"
					type="checkbox"
					class="size-5 accent-(--cria-primary)"
				>
				Show archived lists
			</label>
			<template v-if="showArchived">
				<p
					v-if="archived.isError.value"
					class="text-sm text-danger"
					role="alert"
				>
					{{ sayProblem(archived.error.value, 'The archived lists can\'t be loaded.') }}
				</p>
				<p
					v-else-if="archived.isSuccess.value && !archived.data.value?.length"
					class="text-muted"
				>
					Nothing is archived.
				</p>
				<ul
					v-else
					class="flex flex-col"
				>
					<li
						v-for="list in archived.data.value"
						:key="list.id"
						class="flex min-h-tap items-center justify-between gap-3 border-b border-border"
					>
						<span class="truncate text-muted">{{ list.title }}</span>
						<CButton
							v-if="(list.max_permission ?? 0) >= CAN_ADMIN"
							look="plain"
							@click="bringBack(list)"
						>
							Bring back
						</CButton>
					</li>
				</ul>
			</template>
		</div>
	</section>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {useQueryClient} from '@tanstack/vue-query'
import CButton from '@/components/ui/CButton.vue'
import {useToasts} from '@/components/ui/toasts'
import ListTree from '@/components/lists/ListTree.vue'
import {sayProblem} from '@/client/problem'
import {CAN_ADMIN, useArchivedLists, useSaveList} from '@/client/queries/lists'
import type {List} from '@/lists/tree'

// Every list and group. On a phone this is where the sidebar's lists are.

const showArchived = ref(false)
const archived = useArchivedLists(() => showArchived.value)
const save = useSaveList()
const queries = useQueryClient()
const {show} = useToasts()

function bringBack(list: List): void {
	save.mutate({...list, is_archived: false}, {
		onSuccess: () => queries.invalidateQueries({queryKey: ['lists', 'archived']}),
		onError: error => show(sayProblem(error, `“${list.title ?? ''}” couldn't be brought back.`), {problem: true}),
	})
}
</script>
