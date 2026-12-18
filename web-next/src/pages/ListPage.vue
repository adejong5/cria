<template>
	<section class="mx-auto flex max-w-xl flex-col gap-3 px-6 py-10">
		<h1 class="flex items-center gap-3 text-2xl font-semibold">
			<span
				v-if="colour"
				class="size-3 shrink-0 rounded-full"
				:style="{background: colour}"
				aria-hidden="true"
			/>
			{{ list?.title ?? (lists.isSuccess.value ? 'This list isn\'t here' : '') }}
		</h1>
		<p
			v-if="lists.isError.value && !list"
			role="alert"
			class="text-danger"
		>
			{{ sayProblem(lists.error.value, 'The list couldn\'t be loaded.') }}
		</p>
		<p
			v-else-if="lists.isSuccess.value && !list"
			class="text-muted"
		>
			It may have been deleted or archived, or it isn't shared with you.
		</p>
		<template v-else-if="list">
			<p class="text-muted">
				The tasks of a list aren't shown here yet. Until they are, the classic app has them.
			</p>
			<a
				:href="`${CLASSIC_PREFIX}/projects/${list.id}`"
				class="inline-flex min-h-tap items-center self-start rounded-card bg-primary px-5 font-medium text-on-primary"
			>Open in the classic app</a>
		</template>
	</section>
</template>

<script setup lang="ts">
import {computed, watchEffect} from 'vue'
import {useRoute} from 'vue-router'
import {sayProblem} from '@/client/problem'
import {useLists} from '@/client/queries/lists'
import {cssColour} from '@/lists/colours'
import {CLASSIC_PREFIX} from '@/router/classic'

// One list. Its tasks come with the task lists; until then, its name and a way to them.

const route = useRoute()
const lists = useLists()
const list = computed(() => lists.data.value?.find(each => each.id === Number(route.params.id)))
const colour = computed(() => cssColour(list.value?.hex_color))

watchEffect(() => {
	if (list.value?.title) {
		document.title = `${list.value.title} · Cria`
	}
})
</script>
