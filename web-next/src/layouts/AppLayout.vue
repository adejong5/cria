<template>
	<div class="flex h-full flex-col md:flex-row">
		<a
			href="#main"
			class="sr-only focus:not-sr-only focus:absolute focus:left-2 focus:top-2 focus:z-10 focus:rounded-card focus:bg-surface focus:px-3 focus:py-2"
		>
			Skip to content
		</a>

		<!-- Wide screens: a sidebar. -->
		<nav
			id="sidebar"
			class="hidden shrink-0 flex-col bg-surface-alt p-3 md:flex"
			:style="{width: `${sidebar}px`}"
			aria-label="Main"
		>
			<RouterLink
				:to="{name: 'today'}"
				class="mb-4 flex items-center gap-2 px-2 py-1 text-lg font-semibold"
			>
				<img
					src="/favicon.svg"
					alt=""
					width="28"
					height="28"
					class="rounded-md"
				>
				Cria
			</RouterLink>
			<div class="mb-3 flex gap-2">
				<CButton
					look="primary"
					class="min-w-0 flex-1"
					aria-keyshortcuts="q"
					@click="adding = true"
				>
					Add a task
				</CButton>
				<!-- Where the server has a language model that answers. -->
				<CButton
					v-if="answers"
					aria-keyshortcuts="a"
					title="Ask about your tasks"
					data-ask-open
					@click="askDialog?.show()"
				>
					<NavIcon :path="ASK" />
					Ask
				</CButton>
			</div>
			<ul class="flex flex-col gap-1">
				<li
					v-for="item in navigation"
					:key="item.name"
				>
					<RouterLink
						:to="{name: item.name}"
						class="flex min-h-tap items-center gap-3 rounded-card px-3 text-muted hover:bg-primary-soft hover:text-text"
						:class="marked === item.name ? 'bg-primary-soft font-medium !text-primary-text' : ''"
						:aria-current="marked === item.name ? 'page' : undefined"
					>
						<NavIcon :path="item.icon" />
						{{ item.label }}
					</RouterLink>
				</li>
			</ul>
			<!-- The lists take the room that is left, and scroll when there are many. -->
			<!-- "relative", here and on every part that scrolls: see the main part below. -->
			<div class="relative -mx-1 min-h-0 flex-1 overflow-y-auto px-1">
				<ListTree v-if="wide" />
				<FilterNav v-if="wide" />
			</div>
			<div class="mt-2 flex flex-col gap-1 border-t border-border px-3 pb-1 pt-3 text-sm text-muted">
				<p
					v-if="name"
					class="truncate font-medium text-text"
				>
					{{ name }}
				</p>
				<RouterLink
					v-for="link in secondaryNavigation"
					:key="link.name"
					:to="{name: link.name}"
					class="flex items-center gap-2 hover:text-text"
				>
					{{ link.label }}
					<!-- Only where it shows: on a phone the count is on More. -->
					<UnreadCount v-if="wide && link.name === 'notifications'" />
				</RouterLink>
				<!-- Not a route of this app: the stock app, served beside it. -->
				<a
					:href="CLASSIC_HOME"
					class="hover:text-text"
				>Classic app</a>
				<SignOutButton plain />
			</div>
		</nav>
		<!-- The sidebar's edge: dragged, or moved with the arrow keys, it makes the sidebar wider or narrower. A double click, or Enter, gives the usual width back. -->
		<div
			class="group relative hidden w-px shrink-0 cursor-col-resize touch-none bg-border focus-visible:outline-none md:block"
			role="separator"
			aria-orientation="vertical"
			aria-controls="sidebar"
			aria-label="Sidebar width"
			:aria-valuenow="sidebar"
			:aria-valuemin="SIDEBAR_MIN"
			:aria-valuemax="widest"
			tabindex="0"
			title="Drag to resize. Double-click for the usual width."
			data-sidebar-edge
			@pointerdown="startDrag"
			@pointermove="drag"
			@pointerup="endDrag"
			@pointercancel="endDrag"
			@lostpointercapture="endDrag"
			@dblclick="resetSidebar"
			@keydown="edgeKey"
		>
			<!-- Wider than the line it shows, so that it is easy to take hold of. -->
			<span
				class="absolute inset-y-0 -left-1 z-10 w-2 group-hover:bg-primary-soft group-focus-visible:bg-primary"
				:class="dragging ? '!bg-primary' : ''"
			/>
		</div>

		<!--
			"relative": what is hidden from sight but there for a screen reader ("sr-only": the field a file is chosen
			with, what a list says aloud after a move) is placed by the nearest part that says so. Without it that is
			the page, not this part: those things would stay where they were before this part was scrolled, far below
			the window on a long screen, and the page itself could be scrolled there, as it is when one of them is
			given the keyboard. A task's checkbox is placed by its own label besides (TaskCheckbox).
		-->
		<!-- A phone: room under the last thing on the page, so that it can be scrolled out from under the main button: the button, and the same gap above it as below. -->
		<main
			id="main"
			class="relative min-h-0 flex-1 overflow-y-auto pb-[calc(var(--spacing-main-button)+2*var(--spacing-main-button-gap))] md:pb-0"
			tabindex="-1"
		>
			<!-- By the screen that shows: one that needs no account stays as it is behind a task's panel. -->
			<PersonGate :needed="screen.meta.needsPerson === true">
				<!-- While a task's panel is open, the screen it was opened from stays. -->
				<RouterView :route="screen" />
			</PersonGate>
		</main>

		<!-- The panel reads the person's time zone: it waits for their account, and says so when that can't be loaded. -->
		<template v-if="task !== undefined">
			<component
				:is="TaskPanel"
				v-if="user && TaskPanel"
				:id="task"
				:key="task"
				@close="closeTask"
			/>
			<TaskPanelFailed
				v-else-if="userFailed || (user && panelFailed)"
				:id="task"
				:why="userFailed ? 'account' : 'code'"
				@close="closeTask"
			/>
		</template>

		<QuickAddBar
			v-model:open="adding"
			@ask="askDialog?.show()"
		/>
		<AskDialog ref="askDialog" />

		<CToasts />

		<!-- A phone: navigation at the bottom, within reach of a thumb. -->
		<nav
			class="flex shrink-0 border-t border-border bg-surface pb-[env(safe-area-inset-bottom)] md:hidden"
			aria-label="Main"
		>
			<RouterLink
				v-for="item in phoneNavigation"
				:key="item.name"
				:to="{name: item.name}"
				class="flex min-h-nav flex-1 flex-col items-center justify-center gap-0.5 text-xs text-muted"
				:class="marked === item.name ? 'font-medium !text-primary-text' : ''"
				:aria-current="marked === item.name ? 'page' : undefined"
			>
				<span class="relative">
					<NavIcon :path="item.icon" />
					<!-- The notifications are behind More. -->
					<UnreadCount
						v-if="!wide && item.name === 'more'"
						class="absolute -right-4 -top-1"
					/>
				</span>
				{{ item.label }}
			</RouterLink>
		</nav>
	</div>
</template>

<script setup lang="ts">
import {type Component, computed, nextTick, onScopeDispose, ref, shallowRef, useTemplateRef, watch} from 'vue'
import {type RouteLocationNormalizedLoaded, RouterLink, RouterView, useRoute, useRouter} from 'vue-router'
import NavIcon from '@/components/NavIcon.vue'
import PersonGate from '@/components/PersonGate.vue'
import {useAi} from '@/client/queries/ai'
import AskDialog from '@/components/ask/AskDialog.vue'
import UnreadCount from '@/components/UnreadCount.vue'
import QuickAddBar from '@/components/tasks/QuickAddBar.vue'
import TaskPanelFailed from '@/components/tasks/TaskPanelFailed.vue'
import CButton from '@/components/ui/CButton.vue'
import CToasts from '@/components/ui/CToasts.vue'
import {ASK, navigation, phoneNavigation, secondaryNavigation} from '@/layouts/navigation'
import SignOutButton from '@/components/SignOutButton.vue'
import FilterNav from '@/components/filters/FilterNav.vue'
import ListTree from '@/components/lists/ListTree.vue'
import {useSession} from '@/auth/session'
import {CLASSIC_HOME} from '@/router/classic'
import {provideScreen} from '@/layouts/screen'
import {useWide} from '@/layouts/wide'
import {SIDEBAR_MAX, SIDEBAR_MIN, SIDEBAR_STEP, useSidebarWidth} from '@/layouts/sidebarWidth'


// The panel's code is loaded when a task is first opened: its editor is
// the largest part of the app. When that fails (an update took the file
// away, the connection dropped) it is said in the panel's place, and
// tried again with the next task.
const TaskPanel = shallowRef<Component>()
const panelFailed = ref(false)

const {name, user, userFailed} = useSession()
const route = useRoute()
const adding = ref(false)
const askDialog = useTemplateRef('askDialog')
const {ready: answers} = useAi()
// The sidebar's lists are made only where the sidebar shows: on a phone they are the Lists screen.
const wide = useWide()

// The sidebar is as wide as the person dragged its edge, on this device.
// While it is dragged, the edge keeps the pointer, and the width follows
// it from where it took hold; it is stored when the pointer lets go.
const {width: sidebar, most: widest, show: showSidebar, keep: keepSidebar, reset: resetSidebar} = useSidebarWidth()
const dragging = ref(false)
let sidebarLeft = 0
// A press on the edge that moves nowhere changes nothing.
let dragged = false

function startDrag(event: PointerEvent): void {
	if (event.button !== 0) {
		return
	}
	const edge = event.currentTarget as HTMLElement
	// From where the pointer took hold, which is beside the line as often as on it.
	sidebarLeft = event.clientX - sidebar.value
	try {
		edge.setPointerCapture(event.pointerId)
	} catch {
		// The pointer is gone already: the edge follows it while it is over the edge.
	}
	dragging.value = true
	dragged = false
	// No text is selected on the way.
	event.preventDefault()
}

function drag(event: PointerEvent): void {
	if (!dragging.value) {
		return
	}
	// Let go where the edge didn't hear of it: the drag is over.
	if ((event.buttons & 1) === 0) {
		endDrag()
		return
	}
	dragged = true
	showSidebar(event.clientX - sidebarLeft)
}

function endDrag(): void {
	if (dragging.value) {
		dragging.value = false
		if (dragged) {
			keepSidebar()
		}
	}
}

function edgeKey(event: KeyboardEvent): void {
	// With one of these it is the browser's own: Alt and the left arrow is "back".
	if (event.altKey || event.ctrlKey || event.metaKey) {
		return
	}
	const moves: Partial<Record<string, number>> = {
		ArrowLeft: sidebar.value - SIDEBAR_STEP,
		ArrowRight: sidebar.value + SIDEBAR_STEP,
		Home: SIDEBAR_MIN,
		End: SIDEBAR_MAX,
	}
	const to = moves[event.key]
	if (to !== undefined) {
		event.preventDefault()
		keepSidebar(to)
	} else if (event.key === 'Enter') {
		event.preventDefault()
		resetSidebar()
	}
}

// A task has an address of its own (/tasks/12) and is shown as a panel
// beside the screen it was opened from: that screen stays where it is,
// as the last address that wasn't a task's. A task opened by its address
// alone has none, and the route's own screen shows (Today).
const router = useRouter()
const task = computed(() => route.name === 'task' ? Number(route.params.id) : undefined)
const behind = shallowRef<RouteLocationNormalizedLoaded>()
watch(task, async id => {
	if (id === undefined || TaskPanel.value) {
		return
	}
	panelFailed.value = false
	try {
		TaskPanel.value = (await import('@/components/tasks/TaskPanel.vue')).default
	} catch {
		panelFailed.value = true
	}
}, {immediate: true})
onScopeDispose(router.afterEach((to, from, failure) => {
	if (failure) {
		return
	}
	if (to.name !== 'task') {
		behind.value = undefined
	} else if (from.name !== 'task' && from.matched.length > 0) {
		behind.value = from
	}
}))

// What goes by the screen that shows, not by the task's address, asks
// for it (layouts/screen.ts): the navigation marks that screen (each
// entry is a screen by its name), and quick add puts a task in the list
// that is looked at.
const screen = computed(() => behind.value ?? route)
provideScreen(screen)
// A task opened by its address alone has Today behind it.
const marked = computed(() => screen.value.name === 'task' ? 'today' : screen.value.name)

/**
 * Closes the panel: back to the screen it was opened from. That is one
 * step back when the panel was opened from it just now, so that "back"
 * doesn't open the task again.
 */
async function closeTask(): Promise<void> {
	const id = task.value
	const to = behind.value
	if (to && window.history.state?.back === to.fullPath) {
		router.back()
	} else {
		await router.replace(to?.fullPath ?? {name: 'today'})
	}
	// The keyboard returns to the row the task was opened from, when it is still there.
	await nextTick()
	document.querySelector<HTMLElement>(`li[data-task="${id}"] a`)?.focus()
}

</script>
