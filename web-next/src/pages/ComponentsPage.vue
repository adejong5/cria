<template>
	<section class="mx-auto flex max-w-2xl flex-col gap-10 px-6 py-12">
		<header class="flex flex-col gap-2">
			<h1 class="text-2xl font-semibold">
				Look and feel
			</h1>
			<p class="text-muted">
				The themes, and the parts every screen is built from.
			</p>
		</header>

		<ThemePicker />

		<div class="flex flex-col gap-3">
			<h2 class="text-lg font-semibold">
				Buttons
			</h2>
			<div class="flex flex-wrap gap-2">
				<CButton look="primary">
					Add task
				</CButton>
				<CButton>Cancel</CButton>
				<CButton look="plain">
					Show more
				</CButton>
				<CButton look="danger">
					Delete
				</CButton>
				<CButton
					look="primary"
					busy
				>
					Saving
				</CButton>
				<CButton disabled>
					Not now
				</CButton>
			</div>
		</div>

		<div class="flex flex-col gap-1">
			<h2 class="mb-2 text-lg font-semibold">
				Tasks
			</h2>
			<div
				v-for="task in tasks"
				:key="task.title"
				class="flex items-center gap-1 border-b border-border"
			>
				<TaskCheckbox
					v-model="task.done"
					:label="'Done: ' + task.title"
					:priority="task.priority"
				/>
				<span :class="{'text-muted line-through': task.done}">{{ task.title }}</span>
				<CChip
					v-if="task.chip"
					class="ml-auto"
					:tone="task.tone"
				>
					{{ task.chip }}
				</CChip>
			</div>
		</div>

		<div class="flex flex-col gap-3">
			<h2 class="text-lg font-semibold">
				Chips
			</h2>
			<div class="flex flex-wrap gap-2">
				<CChip
					v-for="chip in chips"
					:key="chip"
					tone="primary"
					:remove-label="'Remove ' + chip"
					@remove="chips = chips.filter(other => other !== chip)"
				>
					{{ chip }}
				</CChip>
				<CChip>Plain</CChip>
				<CChip tone="accent">
					Accent
				</CChip>
			</div>
		</div>

		<div class="flex flex-col gap-3">
			<h2 class="text-lg font-semibold">
				Fields
			</h2>
			<CTextField
				v-model="name"
				label="Name of the list"
				hint="Shown in the sidebar."
			/>
			<CTextField
				v-model="email"
				label="Email"
				type="email"
				autocomplete="email"
				:error="email.includes('@') ? undefined : 'That doesn\'t look like an email address.'"
			/>
		</div>

		<div class="flex flex-col gap-3">
			<h2 class="text-lg font-semibold">
				Menu, dialog, panel, toast
			</h2>
			<div class="flex flex-wrap items-center gap-2">
				<CMenu
					label="More for this task"
					:items="menu"
					@choose="chosen => show('Chosen: ' + chosen)"
				/>
				<CButton @click="dialog = true">
					Open a dialog
				</CButton>
				<CButton @click="panel = true">
					Open a panel
				</CButton>
				<CButton @click="show('Task completed', {action: {label: 'Undo', run: () => show('Back on the list')}})">
					Show a toast
				</CButton>
				<CButton @click="show('That didn\'t save. Try again.', {problem: true})">
					Show a problem
				</CButton>
			</div>
		</div>

		<div class="flex flex-col gap-3">
			<h2 class="text-lg font-semibold">
				Nothing to show
			</h2>
			<div class="grid gap-3 sm:grid-cols-2">
				<div class="rounded-card border border-border bg-surface">
					<EmptyState title="No tasks in this list yet">
						Add the first one.
						<template #action>
							<CButton look="primary">
								Add task
							</CButton>
						</template>
					</EmptyState>
				</div>
				<div class="rounded-card border border-border bg-surface">
					<EmptyState
						title="All done for today"
						win
					>
						Enjoy the rest of it.
					</EmptyState>
				</div>
			</div>
		</div>

		<CDialog
			v-model:open="dialog"
			title="Delete this list?"
		>
			Its 12 tasks go with it. This can't be undone.
			<template #actions>
				<CButton @click="dialog = false">
					Keep it
				</CButton>
				<CButton
					look="danger"
					@click="dialog = false"
				>
					Delete
				</CButton>
			</template>
		</CDialog>

		<CDialog
			v-model:open="panel"
			title="Water the plants"
			side
		>
			<div class="flex flex-col gap-4">
				<CTextField
					v-model="name"
					label="Title"
				/>
				<p class="text-muted">
					A panel at the side on a wide screen, the whole screen on a phone.
				</p>
			</div>
		</CDialog>
	</section>
</template>

<script setup lang="ts">
import {reactive, ref} from 'vue'
import ThemePicker from '@/components/ThemePicker.vue'
import CButton from '@/components/ui/CButton.vue'
import CChip from '@/components/ui/CChip.vue'
import CDialog from '@/components/ui/CDialog.vue'
import CMenu from '@/components/ui/CMenu.vue'
import CTextField from '@/components/ui/CTextField.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import TaskCheckbox from '@/components/ui/TaskCheckbox.vue'
import {useToasts} from '@/components/ui/toasts'

const {show} = useToasts()

const tasks = reactive<{title: string, priority: 1 | 2 | 3 | 4, done: boolean, chip?: string, tone?: 'plain' | 'accent'}[]>([
	{title: 'Call the vet', priority: 1, done: false, chip: 'Today', tone: 'accent'},
	{title: 'Pay the water bill', priority: 2, done: false, chip: 'Fri'},
	{title: 'Book the train', priority: 3, done: false},
	{title: 'Water the plants', priority: 4, done: true},
])
const chips = ref(['Tomorrow', 'Groceries', 'P2'])
const name = ref('Groceries')
const email = ref('someone@example.com')
const dialog = ref(false)
const panel = ref(false)
const menu = [
	{id: 'move', label: 'Move to another list'},
	{id: 'duplicate', label: 'Duplicate'},
	{id: 'delete', label: 'Delete', danger: true},
] as const
</script>
