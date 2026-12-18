<template>
	<div
		ref="root"
		class="flex flex-col gap-3"
	>
		<AddTask
			v-if="mayWrite"
			:label="inbox ? 'Add a task to your inbox' : `Add a task to ${list.title}`"
			:add="add"
		/>

		<div class="flex items-center justify-end gap-2 text-sm">
			<label
				:for="id + '-sort'"
				class="text-muted"
			>Sort</label>
			<select
				:id="id + '-sort'"
				v-model="sort"
				class="min-h-tap rounded-card border border-border-strong bg-surface px-2"
			>
				<option
					v-for="each in sorts"
					:key="each.value"
					:value="each.value"
				>
					{{ each.label }}
				</option>
			</select>
		</div>

		<p
			v-if="open.isError.value"
			class="text-danger"
			role="alert"
		>
			{{ sayProblem(open.error.value, 'The tasks couldn\'t be loaded.') }}
		</p>
		<!-- A failure says so above and leaves what is loaded: asking again after a change can fail too. -->
		<p
			v-if="open.isPending.value"
			class="text-muted"
			role="status"
		>
			Loading…
		</p>
		<EmptyState
			v-else-if="open.isSuccess.value && !openRows.length && !justDone.length"
			:title="inbox ? 'Your inbox is empty' : 'No tasks here yet'"
		>
			{{ mayWrite ? 'Add the first one above.' : 'Nothing is open in this list.' }}
		</EmptyState>
		<template v-else-if="open.data.value">
			<ul
				class="flex flex-col"
				aria-label="Open tasks"
			>
				<TaskRow
					v-for="row in openRows"
					:key="row.task.id"
					:row="row"
					:today="today"
					:may-check="mayWrite"
					:movable="movable"
					:draggable="movable"
					:class="dropLooks(row.task.id)"
					@check="checking.set(row, $event)"
					@move="step(row, $event)"
					@dragstart="onDragStart($event, row)"
					@dragover="onDragOver($event, row)"
					@drop="onDrop($event)"
					@dragend="endDrag"
				/>
			</ul>
			<MoreTasks
				:more="Boolean(open.hasNextPage.value)"
				:loading="open.isFetchingNextPage.value"
				:failed="open.isError.value"
				@load="open.fetchNextPage()"
			/>
		</template>

		<div
			v-if="open.data.value"
			class="flex flex-col gap-1"
		>
			<CButton
				look="plain"
				class="self-start"
				:aria-expanded="doneShown.shown.value"
				@click="doneShown.set(!doneShown.shown.value)"
			>
				{{ doneShown.shown.value ? 'Hide completed' : 'Show completed' }}
			</CButton>
			<template v-if="doneShown.shown.value">
				<p
					v-if="done.isError.value"
					class="text-sm text-danger"
					role="alert"
				>
					{{ sayProblem(done.error.value, 'The completed tasks couldn\'t be loaded.') }}
				</p>
				<p
					v-if="done.isSuccess.value && !doneRows.length"
					class="px-3 text-sm text-muted"
				>
					Nothing is completed here.
				</p>
				<ul
					v-else-if="done.data.value"
					class="flex flex-col"
					aria-label="Completed tasks"
				>
					<TaskRow
						v-for="row in doneRows"
						:key="row.task.id"
						:row="row"
						:today="today"
						:may-check="mayWrite"
						@check="checking.set(row, $event)"
					/>
				</ul>
				<MoreTasks
					:more="Boolean(done.hasNextPage.value)"
					:loading="done.isFetchingNextPage.value"
					:failed="done.isError.value"
					@load="done.fetchNextPage()"
				/>
			</template>
		</div>

		<p
			class="sr-only"
			aria-live="polite"
		>
			{{ said }}
		</p>
	</div>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, useId, useTemplateRef} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {CAN_WRITE} from '@/client/queries/lists'
import {useAddTask, useDoneTasks, useListTasks, useMoveTask} from '@/client/queries/tasks'
import AddTask from '@/components/tasks/AddTask.vue'
import MoreTasks from '@/components/tasks/MoreTasks.vue'
import TaskRow from '@/components/tasks/TaskRow.vue'
import CButton from '@/components/ui/CButton.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import {useToasts} from '@/components/ui/toasts'
import type {List} from '@/lists/tree'
import {useChecking} from '@/tasks/checking'
import {useDoneShown} from '@/tasks/doneShown'
import {useNow} from '@/tasks/now'
import {byDue, positionAt, type Row, rowsFrom} from '@/tasks/rows'
import {setSort, type Sort, sortOf, sorts} from '@/tasks/sorts'

/**
 * The tasks of one list: the open ones in the order chosen for it, then,
 * when they are shown, the finished ones. In its manual order a task is
 * moved by dragging it, or with the arrow keys on its handle.
 */
const props = defineProps<{
	list: List
	/** The list is the person's inbox. */
	inbox?: boolean
}>()

const id = useId()
const root = useTemplateRef<HTMLElement>('root')
const {user} = useSession()
const {zone, today} = useNow()

const mayWrite = computed(() => (props.list.max_permission ?? 0) >= CAN_WRITE)
// The manual order is the order of the list's own list view.
const view = computed(() => props.list.views?.find(each => each.view_kind === 'list')?.id)

const sort = computed<Sort>({
	get: () => sortOf(user.value?.id, props.list.id),
	set: to => setSort(user.value?.id, props.list.id, to),
})

const listId = computed(() => props.list.id)
const open = useListTasks(listId, sort, view)
const doneShown = useDoneShown()
const done = useDoneTasks(listId, doneShown.shown)

const allOpen = computed(() => rowsFrom(open.data.value?.pages, zone.value))
const openRows = computed(() => {
	const rows = allOpen.value.filter(row => !row.task.done)
	return sort.value === 'due' ? byDue(rows) : rows
})
/** Checked off a moment ago: still among the open ones until the list is asked for again. */
const justDone = computed(() => allOpen.value.filter(row => row.task.done))
const doneRows = computed(() => {
	const just = new Set(justDone.value.map(row => row.task.id))
	return [...justDone.value, ...rowsFrom(done.data.value?.pages, zone.value).filter(row => row.task.done && !just.has(row.task.id))]
})

const checking = useChecking()
const toasts = useToasts()
const adding = useAddTask()
const add = (title: string) => adding.mutateAsync({list: props.list.id, title})

// Moving a task, in the manual order.

const movable = computed(() => sort.value === 'manual' && view.value !== undefined && mayWrite.value)
const moving = useMoveTask(listId, view)
const said = ref('')

/** Puts a task at `index` among the others, and says where it is now. */
function moveTo(row: Row, index: number): boolean {
	const tasks = openRows.value.map(each => each.task)
	const position = positionAt(tasks, row.task.id, index)
	if (position === null) {
		return false
	}
	// Each move hears its own answer: several can be on their way at once,
	// and what is passed to `mutate` is only told about the last of them.
	moving.mutateAsync({task: row.task.id, position}).then(() => {
		// How many there are is only known once the whole list is loaded.
		said.value = open.hasNextPage.value
			? `${row.task.title} is now number ${index + 1}.`
			: `${row.task.title} is now ${index + 1} of ${tasks.length}.`
	}, (error: unknown) => {
		said.value = `${row.task.title} couldn't be moved, and is back where it was.`
		toasts.show(sayProblem(error, 'The task couldn\'t be moved.'), {problem: true})
	})
	return true
}

async function step(row: Row, by: -1 | 1): Promise<void> {
	const from = openRows.value.findIndex(each => each.task.id === row.task.id)
	if (!moveTo(row, from + by)) {
		return
	}
	// The row is moved in the page, and the keyboard stays on its handle.
	await nextTick()
	root.value?.querySelector<HTMLElement>(`[data-task="${row.task.id}"] [data-handle]`)?.focus()
}

const dragged = ref<Row | null>(null)
/** The row under the pointer, and whether the dragged one would land before or after it. */
const over = ref<{task: number, after: boolean} | null>(null)

function onDragStart(event: DragEvent, row: Row): void {
	if (!movable.value) {
		return
	}
	dragged.value = row
	event.dataTransfer?.setData('text/plain', row.task.title ?? '')
	if (event.dataTransfer) {
		event.dataTransfer.effectAllowed = 'move'
	}
}

function onDragOver(event: DragEvent, row: Row): void {
	if (!dragged.value) {
		return
	}
	// Saying so is what allows the drop.
	event.preventDefault()
	const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
	const after = event.clientY > box.top + box.height / 2
	// The browser says "over" many times a second: the list is drawn again only when the place changes.
	if (over.value?.task !== row.task.id || over.value.after !== after) {
		over.value = {task: row.task.id, after}
	}
}

function onDrop(event: DragEvent): void {
	event.preventDefault()
	const row = dragged.value
	const target = over.value
	endDrag()
	if (!row || !target || target.task === row.task.id) {
		return
	}
	// Counted without the dragged task, as positionAt wants it.
	const others = openRows.value.filter(each => each.task.id !== row.task.id)
	const at = others.findIndex(each => each.task.id === target.task)
	if (at >= 0) {
		moveTo(row, target.after ? at + 1 : at)
	}
}

function endDrag(): void {
	dragged.value = null
	over.value = null
}

function dropLooks(task: number): string {
	if (dragged.value?.task.id === task) {
		return 'opacity-50'
	}
	if (over.value?.task === task) {
		return over.value.after ? 'shadow-[0_2px_0_0_var(--cria-primary)]' : 'shadow-[0_-2px_0_0_var(--cria-primary)]'
	}
	return ''
}
</script>
