<template>
	<section class="mx-auto flex max-w-xl flex-col gap-6 px-4 py-8">
		<h1 class="px-3 text-2xl font-semibold">
			Lists
		</h1>
		<ListTree />
		<FilterNav />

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
						data-archived
						class="flex min-h-tap items-center justify-between gap-3 border-b border-border"
					>
						<span class="truncate text-muted">{{ list.title }}</span>
						<!-- A list inside an archived group comes back with the group, not before it. -->
						<span
							v-if="groupOf(list)"
							class="shrink-0 text-sm text-muted"
						>in “{{ groupOf(list)?.title }}”</span>
						<CButton
							v-else-if="(list.max_permission ?? 0) >= CAN_ADMIN"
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
import {computed, ref} from 'vue'
import CButton from '@/components/ui/CButton.vue'
import {useToasts} from '@/components/ui/toasts'
import FilterNav from '@/components/filters/FilterNav.vue'
import ListTree from '@/components/lists/ListTree.vue'
import {sayProblem} from '@/client/problem'
import {CAN_ADMIN, useArchivedLists, useSaveList} from '@/client/queries/lists'
import type {List} from '@/lists/tree'

// Every list and group. On a phone this is where the sidebar's lists are.

const showArchived = ref(false)
const archived = useArchivedLists(() => showArchived.value)
const save = useSaveList()
const {show} = useToasts()

const archivedById = computed(() => new Map((archived.data.value ?? []).map(each => [each.id, each])))

/** The archived group an archived list is in, if it is in one. */
function groupOf(list: List): List | undefined {
	return archivedById.value.get(list.parent_project_id ?? 0)
}

function bringBack(list: List): void {
	// Saving asks for the lists again, the archived ones among them.
	save.mutate({list: {...list, is_archived: false}}, {
		onError: error => show(sayProblem(error, `“${list.title ?? ''}” couldn't be brought back.`), {problem: true}),
	})
}
</script>
