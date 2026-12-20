<template>
	<section class="mx-auto flex max-w-2xl flex-col gap-4 px-4 py-8">
		<div class="flex items-center justify-between gap-3 px-1">
			<h1 class="text-2xl font-semibold">
				{{ title }}
			</h1>
			<CMenu
				v-if="filter"
				:label="`More for ${filter.title}`"
				:items="actions"
				align="end"
				@choose="act"
			/>
		</div>
		<p
			v-if="saved.isError.value && !filter"
			role="alert"
			class="px-1 text-danger"
		>
			{{ sayProblem(saved.error.value, 'The filter couldn\'t be loaded.') }}
		</p>
		<p
			v-else-if="saved.isSuccess.value && !filter"
			class="px-1 text-muted"
		>
			It may have been deleted. A filter is only its maker's to see.
		</p>
		<FoundTasks
			v-else-if="filter"
			:tasks="tasks"
			empty-title="Nothing matches this filter"
		>
			<template #empty>
				Tasks show here as soon as they match what the filter asks.
			</template>
		</FoundTasks>

		<FilterDialog
			v-model:open="editing"
			:filter="filter?.id"
		/>
		<DeleteFilterDialog
			v-model:open="deleting"
			:filter="filter"
			@deleted="gone"
		/>
	</section>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import {sayProblem} from '@/client/problem'
import {useSavedFilters} from '@/client/queries/filters'
import {useFilterTasks} from '@/client/queries/tasks'
import DeleteFilterDialog from '@/components/filters/DeleteFilterDialog.vue'
import FilterDialog from '@/components/filters/FilterDialog.vue'
import FoundTasks from '@/components/tasks/FoundTasks.vue'
import CMenu from '@/components/ui/CMenu.vue'
import {useTabTitle} from '@/router/tabTitle'

// A saved filter and the tasks it finds: the same ones, in the same
// order, as the classic app shows for it (asked the same way). It is renamed, changed and
// deleted from here.

const route = useRoute()
const saved = useSavedFilters()
const wanted = computed(() => Number(route.params.id))
const filter = computed(() => saved.filters.value.find(each => each.id === wanted.value))
// Asked for once the filter's views are known (a moment after it is made): once, and in one order.
// Where the lists couldn't be asked for again, they aren't waited for: it is asked for in its own order.
const ready = computed(() => Boolean(filter.value?.settled) || saved.isError.value)
const tasks = useFilterTasks(() => ready.value ? filter.value?.project : undefined, () => filter.value?.view)
const title = computed(() => filter.value?.title ?? (saved.isSuccess.value ? 'This filter isn\'t here' : ''))

const actions = [{id: 'edit', label: 'Edit…'}, {id: 'delete', label: 'Delete…', danger: true}] as const
const editing = ref(false)
const deleting = ref(false)

function act(action: 'edit' | 'delete'): void {
	if (action === 'edit') {
		editing.value = true
	} else {
		deleting.value = true
	}
}

const router = useRouter()
/** Its screen is gone with it. */
function gone(): void {
	void router.replace({name: 'today'})
}

useTabTitle(() => filter.value?.title)
</script>
