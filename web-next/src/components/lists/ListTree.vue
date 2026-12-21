<template>
	<div
		ref="root"
		class="flex flex-col gap-1"
	>
		<p
			v-if="lists.isError.value"
			class="px-3 text-sm text-danger"
			role="alert"
		>
			{{ sayProblem(lists.error.value, 'The lists can\'t be loaded.') }}
		</p>
		<p
			v-else-if="lists.isSuccess.value && rows.length === 0"
			class="px-3 text-sm text-muted"
		>
			No lists yet.
		</p>
		<ul
			v-else
			class="flex flex-col"
		>
			<li
				v-for="row in rows"
				:key="row.node.list.id"
				:data-list="row.node.list.id"
				class="relative flex min-h-tap items-center rounded-card"
				:class="dropLooks(row.node.list.id)"
				:style="{paddingLeft: `${row.depth * 0.875}rem`}"
				:draggable="canMove(row.node.list)"
				@dragstart="onDragStart($event, row.node.list)"
				@dragover="onDragOver($event, row.node.list)"
				@drop="onDrop($event, row.node.list)"
				@dragend="endDrag"
			>
				<!-- A group: a heading that folds what is inside it, and no screen of its own. -->
				<button
					v-if="isGroup(row.node)"
					type="button"
					data-group
					class="flex min-h-tap min-w-0 flex-1 cursor-pointer items-center rounded-card text-left font-semibold text-text hover:bg-primary-soft"
					:aria-expanded="!row.folded"
					@click="setFolded(row.node.list.id, !row.folded)"
				>
					<span class="inline-flex h-tap w-7 shrink-0 items-center justify-center text-muted">
						<svg
							viewBox="0 0 16 16"
							class="size-3.5 transition-transform"
							:class="row.folded ? '' : 'rotate-90'"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
							stroke-linecap="round"
							stroke-linejoin="round"
							aria-hidden="true"
						>
							<path d="M6 3l5 5-5 5" />
						</svg>
					</span>
					<span class="truncate px-2">{{ row.node.list.title }}</span>
					<SharedMark
						v-if="row.node.list.is_shared"
						class="mr-2"
					/>
				</button>
				<template v-else>
					<button
						v-if="row.node.children.length"
						type="button"
						class="inline-flex h-tap w-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted hover:text-text"
						:aria-expanded="!row.folded"
						:aria-label="`${row.folded ? 'Open' : 'Fold'} ${row.node.list.title}`"
						@click="setFolded(row.node.list.id, !row.folded)"
					>
						<svg
							viewBox="0 0 16 16"
							class="size-3.5 transition-transform"
							:class="row.folded ? '' : 'rotate-90'"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
							stroke-linecap="round"
							stroke-linejoin="round"
							aria-hidden="true"
						>
							<path d="M6 3l5 5-5 5" />
						</svg>
					</button>
					<span
						v-else
						class="w-7 shrink-0"
					/>
					<RouterLink
						:to="{name: 'list', params: {id: row.node.list.id}}"
						class="flex min-h-tap min-w-0 flex-1 items-center gap-2 rounded-card px-2 text-muted hover:bg-primary-soft hover:text-text"
						:class="row.node.list.id === looked ? 'bg-primary-soft font-medium !text-primary-text' : ''"
						:aria-current="row.node.list.id === looked ? 'page' : undefined"
						draggable="false"
					>
						<span
							class="size-2.5 shrink-0 rounded-full"
							:class="cssColour(row.node.list.hex_color) ? '' : 'border border-border-strong'"
							:style="{background: cssColour(row.node.list.hex_color)}"
							aria-hidden="true"
						/>
						<span class="truncate">{{ row.node.list.title }}</span>
						<SharedMark v-if="row.node.list.is_shared" />
					</RouterLink>
				</template>
				<CMenu
					v-if="menus.get(row.node.list.id)?.length"
					:label="`More for ${row.node.list.title}`"
					:items="menus.get(row.node.list.id) ?? []"
					align="end"
					@choose="act(row.node, $event)"
				/>
			</li>
		</ul>

		<button
			type="button"
			class="flex min-h-tap cursor-pointer items-center gap-2 rounded-card px-3 text-left text-muted hover:bg-primary-soft hover:text-text"
			@click="startNew(null)"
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
			New list
		</button>
		<button
			type="button"
			class="flex min-h-tap cursor-pointer items-center gap-2 rounded-card px-3 text-left text-muted hover:bg-primary-soft hover:text-text"
			@click="startNewGroup"
		>
			<svg
				viewBox="0 0 16 16"
				class="size-4"
				fill="none"
				stroke="currentColor"
				stroke-width="1.5"
				stroke-linecap="round"
				stroke-linejoin="round"
				aria-hidden="true"
			>
				<path d="M1.75 4.5c0-.7.55-1.25 1.25-1.25h3l1.5 1.75H13c.7 0 1.25.55 1.25 1.25v5.5c0 .7-.55 1.25-1.25 1.25H3c-.7 0-1.25-.55-1.25-1.25zM8 7.5v3M6.5 9h3" />
			</svg>
			New group
		</button>

		<!-- For a screen reader: where a list went when it was moved. -->
		<p
			class="sr-only"
			aria-live="polite"
		>
			{{ said }}
		</p>

		<ListDialog
			v-model:open="editing"
			:list="edited"
			:group="editedIsGroup"
			:start-in="startIn"
			:tree="tree"
			@created="onCreated"
		/>
		<DeleteListDialog
			v-model:open="deleting"
			:node="deleted"
			@deleted="onDeleted"
		/>
		<ShareListDialog
			v-model:open="sharing"
			:list="shared"
		/>
		<DepartmentsDialog
			v-if="stored"
			v-model:open="storing"
			:list="stored"
		/>
	</div>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, shallowRef, useTemplateRef, watch} from 'vue'
import {RouterLink, useRouter} from 'vue-router'
import CMenu from '@/components/ui/CMenu.vue'
import DepartmentsDialog from '@/components/departments/DepartmentsDialog.vue'
import {useToasts} from '@/components/ui/toasts'
import DeleteListDialog from '@/components/lists/DeleteListDialog.vue'
import ListDialog from '@/components/lists/ListDialog.vue'
import ShareListDialog from '@/components/lists/ShareListDialog.vue'
import {ApiProblem, sayProblem} from '@/client/problem'
import SharedMark from '@/components/lists/SharedMark.vue'
import {CAN_ADMIN, CAN_WRITE, placed, type Save, takesTasks, useLists, useMakeGroup, useSaveList} from '@/client/queries/lists'
import {cssColour} from '@/lists/colours'
import {useFolded} from '@/lists/folded'
import {useSession} from '@/auth/session'
import {buildTree, findNode, inside, isGroup, type List, type ListNode, type Place, placeAfterStep, placeByDrop, rowsOf, type Step, stepsFrom, whereAll, type Zone, withoutInbox} from '@/lists/tree'
import {useScreen} from '@/layouts/screen'

// The lists and groups, as a tree that folds. A group is a heading with
// its lists under it; a list opens its tasks. Both are made, changed,
// archived and deleted from here, and moved: by dragging, or from the
// menu with the keyboard.

const root = useTemplateRef<HTMLElement>('root')
// The list that is looked at, also behind a task's panel: its row is marked.
const screen = useScreen()
const looked = computed(() => screen.value.name === 'list' ? Number(screen.value.params.id) : undefined)
const router = useRouter()
const lists = useLists()
const save = useSaveList()
const {folded, setFolded} = useFolded()
const {show} = useToasts()

const {user} = useSession()
const tree = computed(() => withoutInbox(buildTree(lists.data.value ?? []), user.value?.settings?.default_project_id))
const rows = computed(() => rowsOf(tree.value, folded.value))

function canMove(list: List): boolean {
	// Into another group needs the say over the list; so does this, to keep it simple.
	return (list.max_permission ?? 0) >= CAN_ADMIN
}

type Action = 'edit' | 'inside' | 'group' | 'departments' | 'share' | Step | 'archive' | 'delete'

const stepLabels: Record<Step, (into: ListNode | null) => string> = {
	up: () => 'Move up',
	down: () => 'Move down',
	into: into => `Move into “${into?.list.title ?? ''}”`,
	out: () => 'Move out of its group',
}

/**
 * Whether this person may move a list into a group (null: the top, which
 * is anyone's). The server wants the say over the group for that, as it
 * does over the list that is moved; writing to it is enough only for
 * making a new list in it.
 */
function mayPutInto(group: ListNode | null | undefined): boolean {
	return group === null || (group?.list.max_permission ?? 0) >= CAN_ADMIN
}

interface Entry {
	id: Action
	label: string
	danger?: boolean
}

/** Every list's menu, worked out in one pass for the tree as it is, not with every row drawn. */
const menus = computed(() => {
	const where = whereAll(tree.value)
	const all = new Map<number, Entry[]>()
	for (const [id, here] of where) {
		const list = here.among[here.index]!.list
		const may = list.max_permission ?? 0
		const items: Entry[] = []
		if (may >= CAN_WRITE) {
			items.push({id: 'edit', label: 'Edit…'})
			if (list.is_group) {
				items.push({id: 'inside', label: 'New list in this group…'})
			}
			if (takesTasks(list)) {
				items.push({id: 'departments', label: 'Departments…'})
			}
		}
		if (canMove(list)) {
			for (const {step, into} of stepsFrom(here, where)) {
				// Only where the server will have it: it asks about the
				// group when a list comes into it, not when one moves within it.
				if (step === 'up' || step === 'down' || mayPutInto(into)) {
					items.push({id: step, label: stepLabels[step](into)})
				}
			}
		}
		// A list with lists inside it, from before groups were told apart.
		if (may >= CAN_ADMIN && !list.is_group && here.among[here.index]!.children.length) {
			items.push({id: 'group', label: 'Make it a group'})
		}
		// Whoever sees a list may see who else does; sharing it takes the say over it.
		if (may >= CAN_ADMIN) {
			items.push({id: 'share', label: 'Share…'})
		} else if (list.is_shared) {
			items.push({id: 'share', label: 'Shared with…'})
		}
		if (may >= CAN_ADMIN) {
			items.push({id: 'archive', label: 'Archive'}, {id: 'delete', label: 'Delete…', danger: true})
		}
		all.set(id, items)
	}
	return all
})

/** Where a drop or a step would put a list, when that is somewhere this person may put it. */
function allowed(place: Place | null): Place | null {
	return place && (place.stays || mayPutInto(place.parent === null ? null : findNode(tree.value, place.parent))) ? place : null
}

/** The server's word for a list that can't be a group: it has tasks. */
const HAS_TASKS = 90041

const makeGroup = useMakeGroup()
const editing = ref(false)
const edited = ref<List>()
// Whether the dialog makes or changes a group, not a list.
const editedIsGroup = ref(false)
const startIn = ref<number | null>(null)
const deleting = ref(false)
const deleted = ref<ListNode>()
const sharing = ref(false)
const shared = ref<List>()
// The list whose departments are changed. Made when it is first wanted: most lists are no store.
const storing = ref(false)
const stored = ref<List>()
const said = ref('')

function startNew(inGroup: number | null): void {
	edited.value = undefined
	editedIsGroup.value = false
	startIn.value = inGroup
	editing.value = true
}

function startNewGroup(): void {
	edited.value = undefined
	editedIsGroup.value = true
	startIn.value = null
	editing.value = true
}

/** Makes a group of a list with lists inside it. The server says why not: it has tasks. */
async function turnIntoGroup(list: List): Promise<void> {
	try {
		await makeGroup.mutateAsync(list.id)
		if (looked.value === list.id) {
			void router.replace({name: 'lists'})
		}
	} catch (error) {
		const has = error instanceof ApiProblem && error.code === HAS_TASKS
		show(has
			? `“${list.title ?? ''}” has tasks, or has some in the trash. A group holds none: move them to a list first.`
			: sayProblem(error, `“${list.title ?? ''}” couldn't be made a group.`), {problem: true})
	}
}

function act(node: ListNode, action: Action): void {
	switch (action) {
		case 'edit':
			edited.value = node.list
			editedIsGroup.value = isGroup(node)
			editing.value = true
			break
		case 'group':
			void turnIntoGroup(node.list)
			break
		case 'inside':
			startNew(node.list.id)
			break
		case 'departments':
			stored.value = node.list
			storing.value = true
			break
		case 'share':
			shared.value = node.list
			sharing.value = true
			break
		case 'archive':
			void archive(node)
			break
		case 'delete':
			deleted.value = node
			deleting.value = true
			break
		default:
			step(node.list, action)
	}
}

/** Puts a list in its new place, and says so when the server won't have it. */
function moveTo(list: List, place: Place): Promise<boolean> {
	if (place.parent !== null) {
		// What it goes into is shown open.
		setFolded(place.parent, false)
	}
	return saved(placed(list, place), `“${list.title ?? ''}” couldn't be moved.`)
}

/**
 * Saves a list and says so when that fails. Each call waits for its own
 * answer: of two moves one after the other, each hears whether it worked.
 */
async function saved(change: Save, failed: string): Promise<boolean> {
	try {
		await save.mutateAsync(change)
		return true
	} catch (error) {
		show(sayProblem(error, failed), {problem: true})
		return false
	}
}

function step(list: List, by: Step): void {
	const place = allowed(placeAfterStep(tree.value, list.id, by))
	if (!place) {
		return
	}
	const group = place.parent === null ? '' : findNode(tree.value, place.parent)?.list.title ?? ''
	const moving = {id: list.id, from: placeShown(list.id)}
	keepKeyboardOn.value = moving
	const words = {
		up: `${list.title} moved up.`,
		down: `${list.title} moved down.`,
		into: `${list.title} moved into ${group}.`,
		out: `${list.title} moved out of its group.`,
	}[by]
	// Said once the server has taken the move: what it refuses isn't told as done.
	void moveTo(list, place).then(taken => {
		// Whatever came of it, the keyboard isn't taken later for this move.
		if (keepKeyboardOn.value === moving) {
			keepKeyboardOn.value = null
		}
		return say(taken ? words : `${list.title} couldn't be moved, and is back where it was.`)
	})
}

/**
 * Tells a screen reader. The same words twice (a list moved down, and down
 * again) are no change to read out, so the place is emptied first.
 */
async function say(words: string): Promise<void> {
	said.value = ''
	await nextTick()
	said.value = words
}

// A row that is moved goes elsewhere on the page, and the browser lets go
// of the keyboard when it does: it is put back on the row's menu button,
// so that the next step is one key away.
const keepKeyboardOn = shallowRef<{id: number, from: string} | null>(null)

/** Where a list's row is shown: which row from the top, and how deep. */
function placeShown(id: number): string {
	const index = rows.value.findIndex(row => row.node.list.id === id)
	return `${index}:${rows.value[index]?.depth ?? ''}`
}

watch(rows, async () => {
	const moving = keepKeyboardOn.value
	// Rows are drawn again for more than the move (a group opening for it):
	// the keyboard is put back once the row is in its new place.
	if (moving === null || placeShown(moving.id) === moving.from) {
		return
	}
	keepKeyboardOn.value = null
	await nextTick()
	// In this tree: the sidebar and the Lists screen each have one.
	root.value?.querySelector<HTMLElement>(`[data-list="${moving.id}"] button[aria-haspopup="menu"]`)?.focus()
}, {flush: 'post'})

async function archive(node: ListNode): Promise<void> {
	const list = node.list
	if (!await saved({list: {...list, is_archived: true}}, `“${list.title ?? ''}” couldn't be archived.`)) {
		return
	}
	leaveIfOpen(node)
	show(`“${list.title ?? ''}” is archived.`, {
		action: {
			label: 'Undo',
			run: () => void saved({list: {...list, is_archived: false}}, 'The list couldn\'t be brought back.'),
		},
	})
}

/** A list that is gone can't stay open: on to all the lists. */
function leaveIfOpen(node: ListNode): void {
	const gone = [node.list.id, ...inside(node).map(list => list.id)]
	if (looked.value !== undefined && gone.includes(looked.value)) {
		void router.replace({name: 'lists'})
	}
}

function onDeleted(): void {
	if (deleted.value) {
		leaveIfOpen(deleted.value)
	}
}

function onCreated(list: List): void {
	if (list.is_group) {
		// A group has no screen of its own: it is there, open, in the tree.
		setFolded(list.id, false)
		return
	}
	if (list.parent_project_id) {
		setFolded(list.parent_project_id, false)
	}
	void router.push({name: 'list', params: {id: list.id}})
}

// Dragging a list: onto the upper or lower half of another to go before
// or after it; onto the middle of a group to go into it.
const dragged = ref<number | null>(null)
/** The place under the pointer, and whether the dragged list may be dropped there. */
const over = ref<{id: number, zone: Zone, may: boolean} | null>(null)

function zoneOf(event: DragEvent, target: List): Zone {
	const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
	const at = (event.clientY - box.top) / box.height
	if (!target.is_group) {
		return at < 0.5 ? 'before' : 'after'
	}
	return at < 0.25 ? 'before' : at > 0.75 ? 'after' : 'into'
}

function onDragStart(event: DragEvent, list: List): void {
	dragged.value = list.id
	if (event.dataTransfer) {
		event.dataTransfer.effectAllowed = 'move'
		event.dataTransfer.setData('text/plain', list.title ?? '')
	}
}

function onDragOver(event: DragEvent, target: List): void {
	const zone = zoneOf(event, target)
	// This comes many times a second: over the same place as before, the
	// answer is the same, and nothing is worked out or drawn again.
	if (over.value?.id !== target.id || over.value.zone !== zone) {
		const may = dragged.value !== null && allowed(placeByDrop(tree.value, dragged.value, target.id, zone)) !== null
		over.value = {id: target.id, zone, may}
	}
	if (over.value.may) {
		// Saying so is what allows the drop.
		event.preventDefault()
	}
}

function onDrop(event: DragEvent, target: List): void {
	const id = dragged.value
	const moved = id === null ? undefined : findNode(tree.value, id)
	const place = moved ? allowed(placeByDrop(tree.value, moved.list.id, target.id, zoneOf(event, target))) : null
	endDrag()
	if (moved && place) {
		event.preventDefault()
		void moveTo(moved.list, place)
	}
}

function endDrag(): void {
	dragged.value = null
	over.value = null
}

function dropLooks(id: number): string {
	if (dragged.value === id) {
		return 'opacity-50'
	}
	if (over.value?.id !== id || !over.value.may) {
		return ''
	}
	return {
		before: 'shadow-[inset_0_2px_0_0_var(--cria-primary)]',
		after: 'shadow-[inset_0_-2px_0_0_var(--cria-primary)]',
		into: 'outline-2 -outline-offset-2 outline-primary',
	}[over.value.zone]
}
</script>
