<template>
	<div
		ref="root"
		class="flex flex-col gap-3"
	>
		<!-- Not on an archived list: the server takes nothing new there. -->
		<QuickAdd
			v-if="takesTasks(list)"
			:label="inbox ? 'Add a task to your inbox' : `Add a task to ${list.title}`"
			:list="list.id"
		/>

		<ListNarrow
			v-model="narrow"
			:list="list.id"
			@save="saving = true"
		>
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
					v-for="each in offered"
					:key="each.value"
					:value="each.value"
				>
					{{ each.label }}
				</option>
			</select>
		</ListNarrow>

		<!-- A store's departments, also when nothing is left to get. Not on an archived list, as in the sidebar's menu. -->
		<CButton
			v-if="store && takesTasks(list)"
			look="plain"
			class="self-end"
			data-departments
			@click="storing = true"
		>
			Departments…
		</CButton>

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
			v-else-if="open.isSuccess.value && !openRows.length && !justDone.length && !open.hasNextPage.value"
			:title="narrowed ? 'Nothing open matches the filter' : inbox ? 'Your inbox is empty' : 'No tasks here yet'"
		>
			{{ narrowed ? 'Change the filter, or clear it, to see more.' : takesTasks(list) ? 'Add the first one above.' : 'Nothing is open in this list.' }}
		</EmptyState>
		<!-- A store, as it is walked. Every item is loaded: half a list is no use in a shop. -->
		<template v-else-if="store && open.data.value">
			<p
				v-if="departments.isPending.value || (open.hasNextPage.value && !open.isError.value && !tooMany)"
				class="text-muted"
				role="status"
			>
				Loading…
			</p>
			<StoreTasks
				v-else
				:list="list.id"
				:rows="openRows"
				:departments="departments.data.value ?? []"
				:today="today"
				:may-write="mayWrite"
				:asking="open.isFetching.value"
				@check="(row, to) => checking.set(row, to)"
			/>
			<MoreTasks
				:more="Boolean(open.hasNextPage.value) && (open.isError.value || tooMany)"
				:loading="open.isFetchingNextPage.value"
				:failed="open.isError.value"
				@load="open.fetchNextPage()"
			/>
		</template>
		<template v-else-if="open.data.value">
			<ul
				class="flex flex-col"
				aria-label="Open tasks"
			>
				<TaskRow
					v-for="item in openNested"
					:key="item.row.task.id"
					:row="item.row"
					v-bind="item.bind"
					:today="today"
					:may-check="mayWrite"
					:movable="movable"
					:draggable="movable"
					:class="dropLooks(item.row.task.id)"
					@fold="fold"
					@check="checking.set(item.row, $event)"
					@move="step(item.row, $event)"
					@indent="indent(item.row, $event)"
					@dragstart="onDragStart($event, item.row)"
					@dragover="onDragOver($event, item.row)"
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
			<!-- In a store what is checked off is in sight at the bottom unless it is hidden: a slip is put right there. -->
			<div
				v-if="store"
				class="flex items-center justify-between gap-2 border-b border-border-strong px-1"
			>
				<h2 class="font-semibold">
					Checked off
				</h2>
				<CButton
					look="plain"
					:aria-expanded="!checkedOff.hidden.value"
					data-checked-off-toggle
					@click="checkedOff.set(!checkedOff.hidden.value)"
				>
					{{ checkedOff.hidden.value ? 'Show' : 'Hide' }}
				</CButton>
			</div>
			<CButton
				v-else
				look="plain"
				class="self-start"
				:aria-expanded="doneShown.shown.value"
				@click="doneShown.set(!doneShown.shown.value)"
			>
				{{ doneShown.shown.value ? 'Hide completed' : 'Show completed' }}
			</CButton>
			<template v-if="doneWanted">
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
						v-for="item in doneNested"
						:key="item.row.task.id"
						:row="item.row"
						v-bind="item.bind"
						:today="today"
						:may-check="mayWrite"
						@fold="fold"
						@check="checking.set(item.row, $event)"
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

		<!-- Made when it is first wanted: most lists are never saved as a filter. -->
		<FilterDialog
			v-if="everSaving"
			v-model:open="saving"
			:start="toSave"
		/>
		<DepartmentsDialog
			v-if="everStoring"
			v-model:open="storing"
			:list="list"
		/>
	</div>
</template>

<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, watch} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {CAN_WRITE, takesTasks} from '@/client/queries/lists'
import {Partly, useSubtasks} from '@/client/queries/subtasks'
import {useDepartments} from '@/client/queries/departments'
import {useDoneTasks, useListTasks, useMoveTask} from '@/client/queries/tasks'
import DepartmentsDialog from '@/components/departments/DepartmentsDialog.vue'
import StoreTasks from '@/components/departments/StoreTasks.vue'
import FilterDialog from '@/components/filters/FilterDialog.vue'
import ListNarrow from '@/components/tasks/ListNarrow.vue'
import QuickAdd from '@/components/tasks/QuickAdd.vue'
import MoreTasks from '@/components/tasks/MoreTasks.vue'
import TaskRow from '@/components/tasks/TaskRow.vue'
import CButton from '@/components/ui/CButton.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import {useToasts} from '@/components/ui/toasts'
import {fieldsOf, keeps, type Narrow, narrowedBy, narrowFilter, notNarrowed, savedQuery} from '@/filters/narrow'
import type {List} from '@/lists/tree'
import type {Task} from '@/tasks/task'
import {useChecking} from '@/tasks/checking'
import {useCheckedOffHidden, useDoneShown} from '@/tasks/doneShown'
import {isBelow, namedParent, parentsOf, treeOf} from '@/tasks/nest'
import {useNesting} from '@/tasks/nesting'
import {useNow} from '@/tasks/now'
import {positionBetween} from '@/lists/tree'
import {byDue, positionAt, type Row, rowsFrom} from '@/tasks/rows'
import {DEFAULT_SORT, setSort, type Sort, sortOf, sorts} from '@/tasks/sorts'

/**
 * The tasks of one list: the open ones in the order chosen for it, then,
 * when they are shown, the finished ones. A subtask shows under its
 * parent, however the list is sorted. In its manual order a task is
 * moved by dragging it, or with the arrow keys on its handle: among the
 * tasks it is beside, under another task, and out again.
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

// A list with departments is a store, and can be shown by department.
const listId = computed(() => props.list.id)
const departments = useDepartments(listId)
const isStore = computed(() => (departments.data.value?.length ?? 0) > 0)
// By department is offered for a store, and while it is the order shown: what is chosen is always among the choices.
const offered = computed(() => sorts.filter(each => each.value !== 'department' || isStore.value || sort.value === 'department'))

const sort = computed<Sort>({
	get: () => {
		const chosen = sortOf(user.value?.id, props.list.id)
		// By department is chosen, and its departments are gone or were never loaded: the usual order. Until they
		// are known, it stands; and it stands when asking again fails (poor signal in a shop) and they are held.
		const none = departments.isLoadingError.value || (departments.data.value !== undefined && !isStore.value)
		return chosen === 'department' && none ? DEFAULT_SORT : chosen
	},
	set: to => setSort(user.value?.id, props.list.id, to),
})
const store = computed(() => sort.value === 'department')
// A list that was a store and has no departments any more forgets that order, so that
// its tasks aren't asked for in it first the next time.
watch(() => departments.isSuccess.value && !departments.isFetching.value && !isStore.value && sortOf(user.value?.id, props.list.id) === 'department', gone => {
	if (gone) {
		setSort(user.value?.id, props.list.id, DEFAULT_SORT)
	}
}, {immediate: true})

// What the list is narrowed to, for now: gone when the list is left.
const narrow = ref<Narrow>(notNarrowed())
const narrowed = computed(() => narrowedBy(narrow.value) > 0)
// What "Save as a filter…" starts from. Held, so that the dialog is handed something new only when it changes.
const toSave = computed(() => ({title: '', query: savedQuery(narrow.value, props.list.id)}))
const asked = computed(() => ({narrowed: narrowFilter(narrow.value, today.value, zone.value), by: fieldsOf(narrow.value)}))
/** Of what the server sent, what is due on the days asked for (it is asked for somewhat more). */
const within = (rows: Row[]) => narrow.value.due === null ? rows : rows.filter(row => keeps(row, narrow.value, today.value))

const open = useListTasks(listId, sort, view, asked)
const doneShown = useDoneShown()
const checkedOff = useCheckedOffHidden()
const doneWanted = computed(() => store.value ? !checkedOff.hidden.value : doneShown.shown.value)
const done = useDoneTasks(listId, doneWanted, asked)

// A store is shown whole: the next page is asked for as soon as one has come. Up to this many
// pages, which is some hundreds of things to get: past that, what is loaded shows, and the rest
// is asked for by hand, as in any list.
const STORE_PAGES = 10
const tooMany = computed(() => (open.data.value?.pages.length ?? 0) >= STORE_PAGES)
watch(() => store.value && open.hasNextPage.value && !open.isFetching.value && !open.isError.value && !tooMany.value, more => {
	if (more) {
		void open.fetchNextPage()
	}
}, {immediate: true})

const allOpen = computed(() => within(rowsFrom(open.data.value?.pages, zone.value)))
const openRows = computed(() => {
	const rows = allOpen.value.filter(row => !row.task.done)
	return sort.value === 'due' ? byDue(rows) : rows
})
/** Checked off a moment ago: still among the open ones until the list is asked for again. */
const justDone = computed(() => allOpen.value.filter(row => row.task.done))
const doneRows = computed(() => {
	const just = new Set(justDone.value.map(row => row.task.id))
	return [...justDone.value, ...within(rowsFrom(done.data.value?.pages, zone.value)).filter(row => row.task.done && !just.has(row.task.id))]
})

// Subtasks under their parents: the open ones among the open, the finished among the finished.
// Not in a store: there every item is under its department.
const {nest, fold} = useNesting()
const openTree = computed(() => treeOf(openRows.value))
const openNested = computed(() => nest(openRows.value, openTree.value))
const doneNested = computed(() => nest(doneRows.value))

// Keeping what the list is narrowed to, as a filter of its own.
const saving = ref(false)
const everSaving = ref(false)
watch(saving, now => {
	everSaving.value ||= now
})
// Changing the list's departments, from where it is shown as a store.
const storing = ref(false)
const everStoring = ref(false)
watch(storing, now => {
	everStoring.value ||= now
})

const checking = useChecking()
const toasts = useToasts()
const subtasks = useSubtasks()
// Moving a task, in the manual order.

// Not while the list is narrowed: a task's place is among all of the list's tasks, also the ones not shown.
const movable = computed(() => sort.value === 'manual' && view.value !== undefined && mayWrite.value && !narrowed.value)
const moving = useMoveTask(listId, view)
const said = ref('')

/** The rows a row is beside: those under the same parent, or at the top with it. */
function beside(row: Row): Row[] {
	return openTree.value.childrenOf.get(openTree.value.parentOf.get(row.task.id) ?? null) ?? []
}

/** Says where a task is now, once the server has it there, or that it is back, or how far it got. */
function sayMoved(row: Row, moved: Promise<unknown>, says: () => string): void {
	// Each move hears its own answer: several can be on their way at once,
	// and what is passed to `mutate` is only told about the last of them.
	moved.then(() => {
		said.value = says()
	}, (error: unknown) => {
		// A move done in part says where the task is now: it isn't back.
		if (error instanceof Partly) {
			said.value = error.message
			toasts.show(`${error.message} ${sayProblem(error.cause, '')}`.trim(), {problem: true})
			return
		}
		said.value = `${row.task.title} couldn't be moved, and is back where it was.`
		toasts.show(sayProblem(error, 'The task couldn\'t be moved.'), {problem: true})
	})
}

/** Puts a task at `index` among the tasks it is beside, and says where it is now. */
function moveTo(row: Row, index: number): boolean {
	const tasks = beside(row).map(each => each.task)
	const position = positionAt(tasks, row.task.id, index)
	if (position === null) {
		return false
	}
	sayMoved(row, moving.mutateAsync({task: row.task.id, position}), () => {
		// How many there are is only known once the whole list is loaded: of subtasks too.
		return open.hasNextPage.value
			? `${row.task.title} is now number ${index + 1}.`
			: `${row.task.title} is now ${index + 1} of ${tasks.length}.`
	})
	return true
}

/** How long after a move with the keyboard its handle is given the keyboard back, when a redraw took it. */
const HANDLE_KEPT_MS = 2000

/**
 * The task moved last with the keyboard, and until when its handle is
 * given the keyboard back. Nothing is drawn from it: not a ref.
 */
let kept: {task: number, until: number} | null = null

function handleOf(task: number): HTMLElement | null {
	return root.value?.querySelector<HTMLElement>(`[data-task="${task}"] [data-handle]`) ?? null
}

// The row is moved in the page a moment after the key, not at once (what
// was being loaded is called off first), and again when the server's
// answer is drawn. A browser takes the keyboard from what is moved in the
// page, and the next arrow key would go nowhere: it is given back each
// time the rows are drawn, for a short while, when it fell to nothing.
watch(openRows, () => {
	if (kept === null) {
		return
	}
	if (Date.now() > kept.until) {
		kept = null
	} else if (document.activeElement === null || document.activeElement === document.body) {
		handleOf(kept.task)?.focus()
	}
}, {flush: 'post'})

// Not once the person went on to something else: a tap or a click anywhere,
// or the keyboard on anything but that handle. What falls to nothing after
// that (a row checked off, say) is theirs, and stays there.
function letGo(event: Event): void {
	if (kept !== null && (event.type === 'pointerdown' || event.target !== handleOf(kept.task))) {
		kept = null
	}
}
onMounted(() => {
	document.addEventListener('pointerdown', letGo, true)
	document.addEventListener('focusin', letGo)
})
onBeforeUnmount(() => {
	document.removeEventListener('pointerdown', letGo, true)
	document.removeEventListener('focusin', letGo)
})

/** After a move with the keyboard: the keyboard stays on the row's handle, also once the row is moved in the page. */
async function keepHandle(row: Row): Promise<void> {
	kept = {task: row.task.id, until: Date.now() + HANDLE_KEPT_MS}
	await nextTick()
	handleOf(row.task.id)?.focus()
}

async function step(row: Row, by: -1 | 1): Promise<void> {
	const from = beside(row).findIndex(each => each.task.id === row.task.id)
	if (moveTo(row, from + by)) {
		await keepHandle(row)
	}
}

/** The row with a task, among the open ones. */
function rowOf(task: number | null): Row | null {
	return task === null ? null : openRows.value.find(each => each.task.id === task) ?? null
}

/** The parent a task is said to be under: the one it is shown under here, or else the one its row names. */
function parentOf(row: Row): Task | null {
	return rowOf(openTree.value.parentOf.get(row.task.id) ?? null)?.task ?? namedParent(row.task)
}

/**
 * Puts a task under another, or under none (`to` null), and then, when a
 * `position` is given, at that place in the manual order. One after the
 * other: a task that couldn't go under its new parent isn't moved
 * either. It is said once, when all of it is done, or how far it got
 * when a later step failed. A task can't go under itself or under what
 * is under it.
 */
function putUnder(row: Row, to: Row | null, position?: number): boolean {
	const from = parentOf(row)
	// A move leaves a task with the one parent it is moved to, or none:
	// every other is given up, also one that isn't shown here (in another
	// list, or one of several from the classic app).
	const all = parentsOf(row.task)
	const there = all.length === (to ? 1 : 0) && all[0]?.id === to?.task.id
	if (there || to?.task.id === row.task.id || (to && isBelow(openTree.value, to.task.id, row.task.id))) {
		return false
	}
	// Under a task whose subtasks are folded away, it would be gone from
	// sight, and the keyboard with it: they are shown.
	if (to) {
		fold(to.task.id, false)
	}
	const now = to
		? `${row.task.title} is now a subtask of ${to.task.title}`
		: `${row.task.title} is no longer a subtask of ${from?.title}`
	const done = subtasks.put(row.task, to?.task ?? null, all).then(async () => {
		if (position === undefined) {
			return
		}
		try {
			await moving.mutateAsync({task: row.task.id, position})
		} catch (error) {
			// Its parent is changed all the same.
			throw new Partly(`${now}, but couldn't be put in its place.`, error)
		}
	})
	sayMoved(row, done, () => `${now}.`)
	return true
}

/**
 * With the keyboard: under the task above it among those it is beside,
 * or out from under its parent, to beside that.
 */
async function indent(row: Row, by: -1 | 1): Promise<void> {
	let moved: boolean
	if (by === 1) {
		const all = beside(row)
		const above = all[all.findIndex(each => each.task.id === row.task.id) - 1]
		moved = above !== undefined && putUnder(row, above)
	} else {
		// Out from under a parent that is shown here: under what that one is
		// under. From one that isn't shown: under none.
		const shownUnder = rowOf(openTree.value.parentOf.get(row.task.id) ?? null)
		const to = shownUnder ? rowOf(openTree.value.parentOf.get(shownUnder.task.id) ?? null) : null
		moved = parentOf(row) !== null && putUnder(row, to)
	}
	if (moved) {
		await keepHandle(row)
	}
}

const dragged = ref<Row | null>(null)
/** The row under the pointer, and where the dragged one would land: before it, after it, or under it as a subtask. */
const over = ref<{task: number, where: 'before' | 'after' | 'under'} | null>(null)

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
	// The upper and the lower quarter of a row are beside it, the middle is onto it.
	const at = (event.clientY - box.top) / (box.height || 1)
	const where = at < 0.25 ? 'before' : at > 0.75 ? 'after' : 'under'
	// The browser says "over" many times a second: the list is drawn again only when the place changes.
	if (over.value?.task !== row.task.id || over.value.where !== where) {
		over.value = {task: row.task.id, where}
	}
}

function onDrop(event: DragEvent): void {
	event.preventDefault()
	const row = dragged.value
	const target = over.value
	endDrag()
	const onto = rowOf(target?.task ?? null)
	if (!row || !target || !onto || onto.task.id === row.task.id || isBelow(openTree.value, onto.task.id, row.task.id)) {
		return
	}
	if (target.where === 'under') {
		putUnder(row, onto)
		return
	}
	// Beside the row it was dropped at: under the same parent, which may be another than before.
	const parent = openTree.value.parentOf.get(onto.task.id) ?? null
	const others = (openTree.value.childrenOf.get(parent) ?? []).filter(each => each.task.id !== row.task.id)
	const index = others.findIndex(each => each.task.id === onto.task.id) + (target.where === 'after' ? 1 : 0)
	// Already beside it: only its place changes, as with the arrow keys. What
	// it is under that isn't shown here (in another list) is left alone.
	if (parent === (openTree.value.parentOf.get(row.task.id) ?? null)) {
		moveTo(row, index)
		return
	}
	putUnder(row, rowOf(parent), positionBetween(others[index - 1]?.task.position, others[index]?.task.position))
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
		return {
			before: 'shadow-[0_-2px_0_0_var(--cria-primary)]',
			after: 'shadow-[0_2px_0_0_var(--cria-primary)]',
			under: 'bg-primary-soft',
		}[over.value.where]
	}
	return ''
}
</script>
