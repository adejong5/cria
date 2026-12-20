<template>
	<div
		class="flex flex-col gap-1"
		data-filters
	>
		<h2 class="px-3 pt-3 text-xs font-semibold uppercase tracking-wide text-muted">
			Filters
		</h2>
		<ul
			v-if="filters.length"
			class="flex flex-col"
		>
			<li
				v-for="filter in filters"
				:key="filter.id"
				:data-filter="filter.id"
				class="flex min-h-tap items-center rounded-card"
			>
				<RouterLink
					:to="{name: 'filter', params: {id: filter.id}}"
					class="flex min-h-tap min-w-0 flex-1 items-center gap-2 rounded-card px-3 text-muted hover:bg-primary-soft hover:text-text"
					:class="filter.id === looked ? 'bg-primary-soft font-medium !text-primary-text' : ''"
					:aria-current="filter.id === looked ? 'page' : undefined"
				>
					<svg
						viewBox="0 0 16 16"
						class="size-3.5 shrink-0"
						fill="none"
						stroke="currentColor"
						stroke-width="1.5"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
					>
						<path d="M2 3.5h12L9.5 8.5v4l-3 1.5v-5.5z" />
					</svg>
					<span class="truncate">{{ filter.title }}</span>
				</RouterLink>
			</li>
		</ul>
		<button
			type="button"
			class="flex min-h-tap cursor-pointer items-center gap-2 rounded-card px-3 text-left text-muted hover:bg-primary-soft hover:text-text"
			data-filter-new
			@click="making = true"
		>
			<svg
				viewBox="0 0 16 16"
				class="size-4"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				aria-hidden="true"
			>
				<path d="M8 3v10M3 8h10" />
			</svg>
			New filter
		</button>

		<FilterDialog
			v-model:open="making"
			@created="opened"
		/>
	</div>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {RouterLink, useRouter} from 'vue-router'
import {useSavedFilters} from '@/client/queries/filters'
import FilterDialog from '@/components/filters/FilterDialog.vue'
import {useScreen} from '@/layouts/screen'

// The saved filters, under the lists: each opens like a list. They are
// changed and deleted on their own screen.

const {filters} = useSavedFilters()
// The filter that is looked at, also behind a task's panel: its row is marked.
const screen = useScreen()
const looked = computed(() => screen.value.name === 'filter' ? Number(screen.value.params.id) : undefined)
const router = useRouter()
const making = ref(false)

/** A new filter is opened, to see what it finds. */
function opened(id: number): void {
	void router.push({name: 'filter', params: {id}})
}
</script>
