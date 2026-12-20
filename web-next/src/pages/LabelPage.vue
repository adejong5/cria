<template>
	<section class="mx-auto flex max-w-2xl flex-col gap-4 px-4 py-8">
		<p class="px-1 text-sm">
			<RouterLink
				:to="{name: 'labels'}"
				class="text-primary-text hover:underline"
			>
				Labels
			</RouterLink>
		</p>
		<h1 class="flex items-center gap-3 px-1 text-2xl font-semibold">
			<span
				v-if="colour"
				class="size-3 shrink-0 rounded-full"
				:style="{background: colour}"
				aria-hidden="true"
			/>
			{{ heading }}
		</h1>
		<p
			v-if="labels.isError.value && !label"
			role="alert"
			class="px-1 text-danger"
		>
			{{ sayProblem(labels.error.value, 'The label couldn\'t be loaded.') }}
		</p>
		<p
			v-else-if="labels.isSuccess.value && !label"
			class="px-1 text-muted"
		>
			It may have been deleted, or it is on no task you can see.
		</p>
		<FoundTasks
			v-else-if="label"
			:key="label.id"
			:label="label.id"
			empty-title="No open tasks with this label"
		>
			<template #empty>
				Put it on a task from the task's details, or type it while adding one.
			</template>
		</FoundTasks>
	</section>
</template>

<script setup lang="ts">
import {computed, watchEffect} from 'vue'
import {RouterLink, useRoute, useRouter} from 'vue-router'
import {sayProblem} from '@/client/problem'
import {useLabels} from '@/client/queries/labels'
import FoundTasks from '@/components/tasks/FoundTasks.vue'
import {cssColour} from '@/lists/colours'

// The open tasks with one label, in every list.

const route = useRoute()
const labels = useLabels()
const wanted = computed(() => Number(route.params.id))
const label = computed(() => labels.data.value?.find(each => each.id === wanted.value))
const colour = computed(() => cssColour(label.value?.hex_color))
const heading = computed(() => label.value?.title ?? (labels.isSuccess.value ? 'This label isn\'t here' : ''))

// The tab says the label's name; a task's panel, open over this screen, says the task's meanwhile.
const router = useRouter()
watchEffect(() => {
	if (router.currentRoute.value.name !== 'task' && label.value) {
		document.title = `${label.value.title} · Cria`
	}
})
</script>
