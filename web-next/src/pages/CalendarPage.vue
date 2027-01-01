<template>
	<section class="mx-auto flex max-w-7xl flex-col gap-4 px-4 py-8">
		<header class="flex flex-wrap items-center gap-x-4 gap-y-2 px-1">
			<div class="mr-auto flex flex-col">
				<h1 class="text-2xl font-semibold">
					Calendar
				</h1>
				<p
					class="text-muted"
					aria-live="polite"
					data-week
				>
					{{ monthDay(days[0]!, today) }} – {{ monthDay(days[6]!, today) }}
				</p>
			</div>
			<div class="flex items-center gap-1">
				<CButton
					aria-label="The week before"
					data-week-before
					@click="go(addDays(selected, -7))"
				>
					<span aria-hidden="true">‹</span>
				</CButton>
				<CButton
					data-week-now
					@click="go(today)"
				>
					Today
				</CButton>
				<CButton
					aria-label="The week after"
					data-week-after
					@click="go(addDays(selected, 7))"
				>
					<span aria-hidden="true">›</span>
				</CButton>
			</div>
			<RouterLink
				:to="{name: 'calendar-settings'}"
				class="flex min-h-tap items-center rounded-control px-2 text-primary-text hover:bg-primary-soft"
			>
				Calendars…
			</RouterLink>
		</header>

		<!-- What the calendars have to say for themselves. The tasks show whatever it is. -->
		<div
			v-if="google.data.value?.configured && !google.data.value.linked"
			class="flex flex-wrap items-center gap-3 rounded-card border border-border bg-surface-alt px-4 py-3"
			data-offer
		>
			<p class="mr-auto">
				Link your Google account to see your calendars here, beside your tasks.
			</p>
			<RouterLink
				:to="{name: 'calendar-settings'}"
				class="flex min-h-tap items-center rounded-control bg-primary px-4 font-medium text-on-primary hover:brightness-110"
			>
				Link Google Calendar
			</RouterLink>
		</div>
		<p
			v-else-if="again"
			class="rounded-card border border-border bg-surface-alt px-4 py-3"
			role="alert"
		>
			Google no longer accepts the link to your account, so your calendars can't be shown.
			<RouterLink
				:to="{name: 'calendar-settings'}"
				class="font-medium text-primary-text underline"
			>
				Link it again
			</RouterLink>
		</p>
		<p
			v-else-if="events.isError.value"
			class="flex flex-wrap items-center gap-3 px-1 text-danger"
			role="alert"
		>
			{{ problem }}
			<CButton
				:busy="events.isFetching.value"
				@click="events.refetch()"
			>
				Try again
			</CButton>
		</p>
		<p
			v-else-if="linked && events.isPending.value"
			class="px-1 text-muted"
			role="status"
		>
			Loading your calendars…
		</p>
		<template v-else-if="events.data.value">
			<p
				v-if="!events.data.value.calendars.length"
				class="px-1 text-muted"
				data-none-chosen
			>
				No calendar is chosen to show.
				<RouterLink
					:to="{name: 'calendar-settings'}"
					class="font-medium text-primary-text underline"
				>
					Choose calendars
				</RouterLink>
			</p>
			<!-- A calendar that couldn't be read is named: the rest is there. -->
			<ul
				v-if="events.data.value.missing.length"
				class="flex flex-col gap-1 px-1 text-sm text-danger"
				role="alert"
				data-missing
			>
				<li
					v-for="each in events.data.value.missing"
					:key="`${each.id} ${each.reason}`"
				>
					{{ sayMissing(each) }}
				</li>
			</ul>
		</template>
		<p
			v-if="tasks.isError.value"
			class="px-1 text-danger"
			role="alert"
		>
			{{ sayProblem(tasks.error.value, 'The tasks couldn\'t be loaded.') }}
		</p>

		<div class="flex flex-col gap-6 xl:flex-row">
			<WeekGrid
				class="min-w-0 flex-1"
				:week="days"
				:days="columns"
				:selected="selected"
				:today="today"
				:zone="zone"
				:now="clock"
				:entries="entries"
				:dropping="dragged?.length ?? null"
				@select="go"
				@drop="onDrop"
				@pick="pickEntry"
				@release="dragged = null"
			/>

			<div class="flex shrink-0 flex-col gap-6 xl:w-80">
				<!-- What is due on the chosen day without a time: with one, it is in the week. -->
				<section
					class="flex flex-col gap-2"
					:aria-labelledby="id + '-day'"
					data-due
				>
					<h2
						:id="id + '-day'"
						class="border-b border-border px-1 pb-1 text-sm font-semibold"
					>
						{{ dayHeading(selected, today) }}
					</h2>
					<QuickAdd
						v-if="inbox !== undefined"
						label="Add a task for this day"
						:list="inbox"
						:due="selected"
					/>
					<p
						v-if="tasks.isPending.value"
						class="px-1 text-muted"
						role="status"
					>
						Loading…
					</p>
					<p
						v-else-if="!dayRows.length && !tasks.isError.value"
						class="px-1 text-muted"
					>
						{{ timedThatDay ? 'Nothing else is due this day.' : 'Nothing is due this day.' }}
					</p>
					<ul
						v-else
						class="flex flex-col"
					>
						<PlannableRow
							v-for="item in dayRows"
							:key="item.row.task.id"
							:row="item.row"
							v-bind="item.bind"
							:today="today"
							:list-name="names.get(item.row.task.project_id ?? 0)"
							:may-plan="mayCheck(item.row)"
							@fold="fold"
							@check="checking.set(item.row, $event)"
							@pick="pick(item.row)"
							@release="dragged = null"
							@plan="plan(item.row)"
						/>
					</ul>
					<MoreTasks
						:more="Boolean(tasks.hasNextPage.value) && !loadingRest"
						:loading="tasks.isFetchingNextPage.value"
						:failed="tasks.isError.value"
						@load="tasks.fetchNextPage()"
					/>
				</section>
				<PlanningTray
					@pick="pick"
					@release="dragged = null"
					@plan="plan"
				/>
			</div>
		</div>

		<PlanDialog
			v-if="planning"
			:key="planning.key"
			v-model:open="asking"
			:row="planning.row"
			:from="planning.from"
			:zone="zone"
			:today="today"
			:google="inGoogle"
			:estimate="planning.estimate"
		/>
	</section>
</template>

<script setup lang="ts">
import {computed, ref, shallowRef, useId, watch} from 'vue'
import {RouterLink, useRouter} from 'vue-router'
import {useSession} from '@/auth/session'
import {offeredTime, sayStretch, type Stretch, stretchOf, USUAL_LENGTH} from '@/calendar/plan'
import {usePlanning} from '@/calendar/planning'
import {daysOf, type Entry, weekOf} from '@/calendar/week'
import {sayProblem} from '@/client/problem'
import {askedTooOften, type Missing, needsLinkingAgain, notLinked, sayGoogleProblem, useGoogle, useLinkChecked, useWeekEvents} from '@/client/queries/calendar'
import {useEstimates} from '@/client/queries/estimates'
import {useWeekTasks} from '@/client/queries/tasks'
import PlanDialog from '@/components/calendar/PlanDialog.vue'
import PlannableRow from '@/components/calendar/PlannableRow.vue'
import PlanningTray from '@/components/calendar/PlanningTray.vue'
import WeekGrid from '@/components/calendar/WeekGrid.vue'
import MoreTasks from '@/components/tasks/MoreTasks.vue'
import QuickAdd from '@/components/tasks/QuickAdd.vue'
import CButton from '@/components/ui/CButton.vue'
import {useToasts} from '@/components/ui/toasts'
import {useScreen} from '@/layouts/screen'
import {useWide} from '@/layouts/wide'
import {useChecking} from '@/tasks/checking'
import {addDays, type Day, dayHeading, isDay, monthDay} from '@/tasks/days'
import {useListNames} from '@/tasks/listNames'
import {useNesting} from '@/tasks/nesting'
import {useClock, useNow} from '@/tasks/now'
import {dueOn, ownOnly, type Row, rowsFrom} from '@/tasks/rows'
import {instantOf} from '@/tasks/task'

// A week of the person's Google calendars with their own tasks in it:
// tasks with a time among the events, and beside the week what is due on
// the chosen day without one, and the tasks without a date. Either of
// those is given a time by dragging it onto the week. Without a linked account it is the tasks
// alone, and the offer to link.

const id = useId()
const router = useRouter()
// The screen, not the address: a task opened from here has its own address, and the week stays behind it.
const screen = useScreen()
const {user} = useSession()
const {zone, today} = useNow()
const clock = useClock()

// The chosen day is in the address, so that a week can be linked to and "back" leaves the calendar.
const selected = computed<Day>(() => isDay(screen.value.query.day) ? screen.value.query.day : today.value)
const days = computed(() => daysOf(weekOf(selected.value, user.value?.settings?.week_start ?? 0)))
const week = computed(() => days.value[0]!)

function go(day: Day): void {
	void router.replace({name: 'calendar', query: day === today.value ? {} : {day}})
}

// Seven columns need room: below that, the chosen day has the only one.
const whole = useWide('(min-width: 64rem)')
// Made when the week or the chosen day changes, not each time the page is drawn: the week is laid out by them.
const columns = computed(() => whole.value ? days.value : [selected.value])

const google = useGoogle()
const linked = computed(() => google.data.value?.linked === true && !google.data.value.needs_relink)
const events = useWeekEvents(week, zone, linked)
// Said by the link itself, or by the calendars when they were asked for.
const again = computed(() => google.data.value?.needs_relink === true || (events.isError.value && needsLinkingAgain(events.error.value)))
const problem = computed(() => {
	const error = events.error.value
	if (askedTooOften(error)) {
		return 'Your calendars were asked for too often. Wait a minute, then try again.'
	}
	if (notLinked(error)) {
		return 'No Google account is linked any more.'
	}
	return sayGoogleProblem(error, 'Your calendars couldn\'t be loaded.')
})
useLinkChecked(() => events.error.value)

function sayMissing(missing: Missing): string {
	return {
		not_found: `“${missing.name}” is no longer among your Google calendars.`,
		unavailable: `“${missing.name}” couldn't be read just now. Its events are missing.`,
		truncated: `“${missing.name}” has more events than can be shown. Some are missing.`,
	}[missing.reason]
}

const tasks = useWeekTasks(week, zone)
/** A week has few tasks; one with more than this many pages of them offers the rest. */
const MOST_PAGES = 10
// The whole week is laid out: its pages are asked for one after the other.
const loadingRest = computed(() => tasks.hasNextPage.value === true && !tasks.isError.value && (tasks.data.value?.pages.length ?? 0) < MOST_PAGES)
watch(() => loadingRest.value && !tasks.isFetching.value, more => {
	if (more) {
		void tasks.fetchNextPage()
	}
}, {immediate: true})

// The person's own, as on Today: not what is someone else's to do.
const rows = computed(() => ownOnly(rowsFrom(tasks.data.value?.pages, zone.value), user.value?.id)
	.filter(row => row.due !== null && !row.task.done))
const timed = computed(() => rows.value.filter(row => row.due!.time !== null))

const {names, mayCheck} = useListNames()

const entries = computed<Entry[]>(() => {
	const shown = new Set(timed.value.map(row => row.task.id))
	return [
		...timed.value.map(row => {
			const start = row.due!.instant
			const end = instantOf(row.task.end_date)
			return {
				key: `task:${row.task.id}`,
				title: row.task.title ?? '',
				start,
				end: end && end.getTime() > start.getTime() ? end : new Date(start.getTime() + USUAL_LENGTH * 60_000),
				allDay: false,
				task: row.task.id,
				movable: mayCheck(row),
			}
		}),
		// A task with a time has an event in the calendar: where the task shows, its event doesn't beside it.
		...(linked.value ? events.data.value?.entries ?? [] : []).filter(entry => entry.task === undefined || !shown.has(entry.task)),
	]
})

const {nest, fold} = useNesting()
const dayRows = computed(() => nest(dueOn(rows.value.filter(row => row.due!.time === null), selected.value)))
const timedThatDay = computed(() => timed.value.some(row => row.due!.day === selected.value))
const checking = useChecking()

// Giving a task a time: it is dragged onto the week, or its button is pressed, and a dialog asks before anything is saved.
// One that has a time is moved to the new one at once, as long as it was, and can be put back.
// `estimate` is how long the task is guessed to take, where it has a guess and no time of its own.
const dragged = shallowRef<{row: Row, length: number, estimate?: number} | null>(null)
const planning = shallowRef<{key: number, row: Row, from: {day: Day, minutes: number}, estimate?: number} | null>(null)
// How long the tasks that can be planned from here are guessed to take: those due on the chosen day without a time.
// The tray says its own.
const estimates = useEstimates(() => dayRows.value.map(item => item.row.task.id))
const asking = ref(false)
const give = usePlanning()
const toasts = useToasts()

function plan(row: Row, estimate = estimates.value.get(row.task.id), day = selected.value, minutes = offeredTime(day, clock.value, zone.value)): void {
	planning.value = {key: (planning.value?.key ?? 0) + 1, row, from: {day, minutes}, estimate}
	asking.value = true
}

function onDrop(day: Day, minutes: number): void {
	const drag = dragged.value
	dragged.value = null
	if (drag && drag.row.due?.time) {
		void move(drag.row, stretchOf(day, minutes, drag.length, zone.value))
	} else if (drag) {
		plan(drag.row, drag.estimate, day, minutes)
	}
}

// A task without a time of its own is as long as it is estimated to take, and half an hour without an estimate.
function pick(row: Row, estimate = estimates.value.get(row.task.id)): void {
	dragged.value = {row, length: estimate ?? USUAL_LENGTH, estimate}
}

function pickEntry(entry: Entry): void {
	const row = timed.value.find(each => each.task.id === entry.task)
	if (row) {
		dragged.value = {row, length: Math.round((entry.end.getTime() - entry.start.getTime()) / 60_000)}
	}
}

async function move(row: Row, to: Stretch): Promise<void> {
	if (to.start.getTime() === row.due?.instant.getTime()) {
		return
	}
	try {
		await give(row, to, zone.value, `Moved: ${sayStretch(to, zone.value, today.value)}`)
	} catch (error) {
		toasts.show(sayProblem(error, 'The task couldn\'t be moved.'), {problem: true})
	}
}

/** What becomes of the planned task in Google Calendar: its event is on the calendar of whoever made the task. */
const inGoogle = computed(() => {
	const maker = planning.value?.row.task.created_by?.id
	if (!google.data.value?.configured) {
		return ''
	}
	if (maker !== undefined && maker !== user.value?.id) {
		return 'It goes on the Google Calendar of whoever made the task, if theirs is linked.'
	}
	return linked.value
		? 'It goes on your Google Calendar too.'
		: 'It won\'t be on Google Calendar: your Google account isn\'t linked.'
})

const inbox = computed(() => user.value?.settings?.default_project_id || undefined)
</script>
