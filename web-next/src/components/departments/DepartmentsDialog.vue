<template>
	<CDialog
		v-model:open="open"
		:title="`Departments of ${list.title}`"
	>
		<div
			ref="body"
			class="flex flex-col gap-4"
		>
			<p class="text-sm text-muted">
				A list with departments is a store. Put them in the order you walk it: the list can then be sorted that way.
			</p>
			<p
				v-if="all.isLoadingError.value"
				class="text-danger"
				role="alert"
			>
				{{ sayProblem(all.error.value, 'The departments couldn\'t be loaded.') }}
			</p>
			<p
				v-else-if="all.isPending.value"
				class="text-muted"
				role="status"
			>
				Loading…
			</p>
			<p
				v-else-if="!rows.length"
				class="text-muted"
			>
				None yet. Add the first one below.
			</p>
			<ul
				v-else
				class="flex flex-col"
				aria-label="Departments, in walking order"
			>
				<li
					v-for="(each, index) in rows"
					:key="each.id"
					class="flex min-h-tap items-center gap-1 border-b border-border"
					:class="dropLooks(each.id)"
					:data-department="each.id"
					:draggable="renaming !== each.id"
					@dragstart="onDragStart($event, each)"
					@dragover="onDragOver($event, each)"
					@drop="onDrop($event)"
					@dragend="endDrag"
				>
					<form
						v-if="renaming === each.id"
						class="flex min-w-0 flex-1 flex-wrap items-center gap-2 py-1"
						novalidate
						@submit.prevent="rename(each)"
					>
						<input
							ref="renameField"
							v-model="renamed"
							class="min-h-tap min-w-0 flex-1 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
							:aria-label="`Name of ${each.title}`"
							:aria-invalid="renameProblem ? 'true' : undefined"
							:aria-describedby="renameProblem ? id + '-rename-problem' : undefined"
							maxlength="250"
							@keydown.esc.stop.prevent="renaming = null"
						>
						<CButton
							look="primary"
							type="submit"
							:busy="busy"
						>
							Save
						</CButton>
						<CButton @click="renaming = null">
							Cancel
						</CButton>
						<p
							v-if="renameProblem"
							:id="id + '-rename-problem'"
							class="basis-full text-sm text-danger"
							role="alert"
						>
							{{ renameProblem }}
						</p>
					</form>
					<div
						v-else-if="deleting === each.id"
						class="flex min-w-0 flex-1 flex-wrap items-center gap-2 py-1"
						role="group"
						:aria-label="`Delete ${each.title}`"
					>
						<p class="min-w-0 flex-1 basis-full text-sm">
							Delete {{ each.title }}? Its items stay on the list, in no department.
						</p>
						<CButton
							look="danger"
							:busy="busy"
							data-confirm
							@click="remove(each)"
						>
							Delete
						</CButton>
						<CButton @click="deleting = null">
							Keep
						</CButton>
					</div>
					<template v-else>
						<span class="min-w-0 flex-1 break-words px-1">{{ each.title }}</span>
						<button
							type="button"
							class="inline-flex size-tap shrink-0 items-center justify-center rounded-card text-muted hover:text-text focus-visible:outline-2 focus-visible:outline-primary-text disabled:opacity-30"
							:aria-label="`Move ${each.title} up`"
							:disabled="index === 0"
							data-up
							@click="step(each, -1)"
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
								<path d="M4 10l4-4 4 4" />
							</svg>
						</button>
						<button
							type="button"
							class="inline-flex size-tap shrink-0 items-center justify-center rounded-card text-muted hover:text-text focus-visible:outline-2 focus-visible:outline-primary-text disabled:opacity-30"
							:aria-label="`Move ${each.title} down`"
							:disabled="index === rows.length - 1"
							data-down
							@click="step(each, 1)"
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
								<path d="M4 6l4 4 4-4" />
							</svg>
						</button>
						<CButton
							look="plain"
							:aria-label="`Rename ${each.title}`"
							data-rename
							@click="startRename(each)"
						>
							Rename
						</CButton>
						<CButton
							look="plain"
							:aria-label="`Delete ${each.title}…`"
							data-delete
							@click="deleting = each.id"
						>
							Delete…
						</CButton>
					</template>
				</li>
			</ul>

			<form
				class="flex items-end gap-2"
				novalidate
				@submit.prevent="add"
			>
				<CTextField
					ref="nameField"
					v-model="name"
					class="min-w-0 flex-1"
					label="New department"
					:error="problem"
				/>
				<!-- Not before the departments are known: which names are taken, and whether this is the first. -->
				<CButton
					look="primary"
					type="submit"
					:busy="adding"
					:disabled="all.data.value === undefined"
				>
					Add
				</CButton>
			</form>

			<!-- For a screen reader: where a department went when it was moved. -->
			<p
				class="sr-only"
				aria-live="polite"
			>
				{{ said }}
			</p>
		</div>

		<template #actions>
			<CButton @click="open = false">
				Done
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, useId, useTemplateRef, watch} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {type Department, useDepartmentChanges, useDepartments} from '@/client/queries/departments'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {useToasts} from '@/components/ui/toasts'
import type {List} from '@/lists/tree'
import {setSort} from '@/tasks/sorts'

/**
 * The departments of a list: adding, renaming and deleting them, and
 * putting them in the order the store is walked. One is moved a place at
 * a time with its two buttons, by keyboard or by touch, or dragged with
 * a mouse. The first department makes the list a store, and it is then
 * shown by department.
 */
const props = defineProps<{list: List}>()
const open = defineModel<boolean>('open', {default: false})

const id = useId()
const {user} = useSession()
const toasts = useToasts()
const all = useDepartments(() => props.list.id, open)
const changes = useDepartmentChanges(() => props.list.id)
const rows = computed(() => all.data.value ?? [])

const root = useTemplateRef<HTMLElement>('body')
const nameField = useTemplateRef<InstanceType<typeof CTextField>>('nameField')
const renameField = useTemplateRef<HTMLInputElement[]>('renameField')
const name = ref('')
const problem = ref('')
const adding = ref(false)
const renaming = ref<number | null>(null)
const renamed = ref('')
const renameProblem = ref('')
const deleting = ref<number | null>(null)
const busy = ref(false)
const said = ref('')

watch(open, now => {
	if (now) {
		name.value = ''
		problem.value = ''
		renaming.value = null
		deleting.value = null
	}
})

const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase()

async function add(): Promise<void> {
	if (all.data.value === undefined) {
		return
	}
	problem.value = ''
	const title = name.value.trim()
	if (!title) {
		problem.value = 'Give the department a name.'
		return
	}
	if (rows.value.some(each => same(each.title, title))) {
		problem.value = 'This list already has a department with this name.'
		return
	}
	adding.value = true
	try {
		const first = rows.value.length === 0
		await changes.add(title)
		name.value = ''
		said.value = `${title} was added, last.`
		if (first) {
			// The list is a store from now on, and shows as one.
			setSort(user.value?.id, props.list.id, 'department')
		}
	} catch (error) {
		problem.value = sayProblem(error, 'The department couldn\'t be added. Try again.')
	} finally {
		adding.value = false
		nameField.value?.focus()
	}
}

async function startRename(department: Department): Promise<void> {
	deleting.value = null
	renamed.value = department.title
	renameProblem.value = ''
	renaming.value = department.id
	await nextTick()
	renameField.value?.[0]?.focus()
}

/** Puts the keyboard on one of a department's buttons, when it was on what is gone now. */
async function focusOn(department: number, button: string): Promise<void> {
	await nextTick()
	const row = root.value?.querySelector(`[data-department="${department}"]`)
	const wanted = row?.querySelector<HTMLButtonElement>(`[${button}]:not(:disabled)`)
	;(wanted ?? row?.querySelector<HTMLButtonElement>('button:not(:disabled)') ?? nameField.value)?.focus()
}

async function rename(department: Department): Promise<void> {
	renameProblem.value = ''
	const title = renamed.value.trim()
	if (!title) {
		renameProblem.value = 'Give the department a name.'
		return
	}
	if (rows.value.some(each => each.id !== department.id && same(each.title, title))) {
		renameProblem.value = 'This list already has a department with this name.'
		return
	}
	busy.value = true
	try {
		if (title !== department.title) {
			await changes.rename(department, title)
		}
		renaming.value = null
		await focusOn(department.id, 'data-rename')
	} catch (error) {
		renameProblem.value = sayProblem(error, 'The department couldn\'t be renamed. Try again.')
	} finally {
		busy.value = false
	}
}

async function remove(department: Department): Promise<void> {
	busy.value = true
	try {
		await changes.remove(department)
		deleting.value = null
		said.value = `${department.title} was deleted.`
		await nextTick()
		nameField.value?.focus()
	} catch (error) {
		toasts.show(sayProblem(error, 'The department couldn\'t be deleted.'), {problem: true})
	} finally {
		busy.value = false
	}
}

/** Puts a department at `index` among them all, and says where it is now, or that it is back. */
async function moveTo(department: Department, index: number): Promise<void> {
	const others = rows.value.filter(each => each.id !== department.id)
	const now = [...others.slice(0, index), department, ...others.slice(index)]
	if (now.every((each, at) => each.id === rows.value[at]?.id)) {
		return
	}
	try {
		await changes.order(now.map(each => each.id))
		said.value = `${department.title} is now ${index + 1} of ${now.length}.`
	} catch (error) {
		said.value = `${department.title} couldn't be moved, and is back where it was.`
		toasts.show(sayProblem(error, 'The department couldn\'t be moved.'), {problem: true})
	}
}

async function step(department: Department, by: -1 | 1): Promise<void> {
	const from = rows.value.findIndex(each => each.id === department.id)
	await moveTo(department, from + by)
	// The keyboard stays with the department, on the button that was pressed while that still does something.
	await focusOn(department.id, by < 0 ? 'data-up' : 'data-down')
}

const dragged = ref<Department | null>(null)
const over = ref<{department: number, after: boolean} | null>(null)

function onDragStart(event: DragEvent, department: Department): void {
	dragged.value = department
	event.dataTransfer?.setData('text/plain', department.title)
	if (event.dataTransfer) {
		event.dataTransfer.effectAllowed = 'move'
	}
}

function onDragOver(event: DragEvent, department: Department): void {
	if (!dragged.value) {
		return
	}
	// Saying so is what allows the drop.
	event.preventDefault()
	const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
	const after = event.clientY - box.top > box.height / 2
	if (over.value?.department !== department.id || over.value.after !== after) {
		over.value = {department: department.id, after}
	}
}

function onDrop(event: DragEvent): void {
	event.preventDefault()
	const department = dragged.value
	const target = over.value
	endDrag()
	if (!department || !target || target.department === department.id) {
		return
	}
	const others = rows.value.filter(each => each.id !== department.id)
	void moveTo(department, others.findIndex(each => each.id === target.department) + (target.after ? 1 : 0))
}

function endDrag(): void {
	dragged.value = null
	over.value = null
}

function dropLooks(department: number): string {
	if (dragged.value?.id === department) {
		return 'opacity-50'
	}
	if (over.value?.department === department) {
		return over.value.after ? 'shadow-[0_2px_0_0_var(--cria-primary)]' : 'shadow-[0_-2px_0_0_var(--cria-primary)]'
	}
	return ''
}
</script>
