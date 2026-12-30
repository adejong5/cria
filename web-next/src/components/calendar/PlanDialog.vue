<template>
	<CDialog
		v-model:open="open"
		title="Plan this task"
		:stay="busy"
	>
		<form
			:id="id"
			class="flex flex-col gap-4"
			data-planning
			@submit.prevent="save"
		>
			<p class="break-words font-medium">
				{{ row.task.title }}
			</p>
			<div class="grid grid-cols-2 gap-3">
				<label class="flex min-w-0 flex-col gap-1 text-sm font-medium">
					Day
					<input
						type="date"
						required
						:class="FIELD"
						:value="day"
						data-plan-day
						@change="setDay($event.target as HTMLInputElement)"
					>
				</label>
				<label class="flex min-w-0 flex-col gap-1 text-sm font-medium">
					Duration
					<select
						v-model="length"
						:class="FIELD"
						data-plan-length
					>
						<option
							v-for="each in lengths"
							:key="each"
							:value="each"
						>
							{{ sayLength(each) }}
						</option>
					</select>
				</label>
				<label class="flex min-w-0 flex-col gap-1 text-sm font-medium">
					Starts
					<input
						type="time"
						required
						:class="FIELD"
						:value="clockOf(minutes)"
						data-plan-start
						@change="setStart($event.target as HTMLInputElement)"
					>
				</label>
				<label class="flex min-w-0 flex-col gap-1 text-sm font-medium">
					Ends
					<input
						type="time"
						required
						:class="FIELD"
						:value="clockOf(minutesIn(stretch.end, zone))"
						data-plan-end
						@change="setEnd($event.target as HTMLInputElement)"
					>
				</label>
			</div>
			<p
				class="text-sm text-muted"
				aria-live="polite"
				data-plan-says
			>
				{{ says }}
			</p>
			<p
				v-if="google"
				class="text-sm text-muted"
				data-plan-google
			>
				{{ google }}
			</p>
			<p
				v-if="problem"
				class="text-sm text-danger"
				role="alert"
			>
				{{ problem }}
			</p>
		</form>

		<template #actions>
			<CButton
				:disabled="busy"
				@click="open = false"
			>
				Cancel
			</CButton>
			<CButton
				look="primary"
				type="submit"
				:form="id"
				:busy="busy"
				data-plan-save
			>
				Save
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {computed, ref, useId} from 'vue'
import {LENGTHS, lengthUntil, sayLength, stretchOf, USUAL_LENGTH} from '@/calendar/plan'
import {sayProblem} from '@/client/problem'
import {type Fields, type Timing, useChangeTask} from '@/client/queries/task'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {useToasts} from '@/components/ui/toasts'
import {type Day, dayIn, dayLabel, isDay, minutesIn, timeIn} from '@/tasks/days'
import {clockOf, minutesOf} from '@/tasks/edit'
import type {Row} from '@/tasks/rows'
import {instantOf} from '@/tasks/task'

/**
 * Asks when a task is to be done, before it is given that time: from
 * when, for how long, until when. Saving it makes the task due at the
 * start, until the end, which is what the server makes its event in
 * Google Calendar from. Made anew for each task that is planned: it
 * starts from the time it is given.
 */
const props = defineProps<{
	row: Row
	/** The day and time that were pointed at. */
	from: {day: Day, minutes: number}
	zone: string
	today: Day
	/** What becomes of it in Google Calendar, as a sentence. Empty: nothing to say. */
	google: string
}>()
const open = defineModel<boolean>('open', {default: false})

const FIELD = 'min-h-tap w-full min-w-0 rounded-control border border-border-strong bg-surface px-3 text-base font-normal text-text'

const id = useId()
const changes = useChangeTask()
const toasts = useToasts()

const day = ref<Day>(props.from.day)
const minutes = ref(props.from.minutes)
const length = ref(USUAL_LENGTH)
const stretch = computed(() => stretchOf(day.value, minutes.value, length.value, props.zone))
// A length that came from the end that was given is among the choices too.
const lengths = computed(() => [...new Set([...LENGTHS, length.value])].sort((a, b) => a - b))

/** A stretch as it is said: "Tomorrow, 2:00 PM to 3:00 PM", with the day it ends when that is another. */
const says = computed(() => {
	const {start, end} = stretch.value
	const lastDay = dayIn(end, props.zone)
	const ends = `${lastDay === day.value ? '' : `${dayLabel(lastDay, props.today)} `}${timeIn(end, props.zone)}`
	return `${dayLabel(day.value, props.today)}, ${timeIn(start, props.zone)} to ${ends}`
})

// A field that is emptied has no time to go by: it is put back to what it was.
function setDay(field: HTMLInputElement): void {
	if (isDay(field.value)) {
		day.value = field.value
	} else {
		field.value = day.value
	}
}

/** Another start: it lasts as long as before. */
function setStart(field: HTMLInputElement): void {
	const to = minutesOf(field.value)
	if (to === null) {
		field.value = clockOf(minutes.value)
	} else {
		minutes.value = to
	}
}

/** Another end: it starts when it did. */
function setEnd(field: HTMLInputElement): void {
	const to = minutesOf(field.value)
	if (to === null) {
		field.value = clockOf(minutesIn(stretch.value.end, props.zone))
	} else {
		length.value = lengthUntil(day.value, minutes.value, to, props.zone)
	}
}

const busy = ref(false)
const problem = ref('')

async function save(): Promise<void> {
	if (busy.value) {
		return
	}
	const {task, schedule} = props.row
	const {start, end} = stretch.value
	const said = says.value
	// As it was, for taking it back.
	const before: Fields = {due_date: instantOf(task.due_date)?.toISOString() ?? null, end_date: instantOf(task.end_date)?.toISOString() ?? null}
	const timing: Timing = {has_time: schedule?.has_time === true, timezone: schedule?.timezone ?? ''}
	busy.value = true
	problem.value = ''
	try {
		await changes.set(task.id, {due_date: start.toISOString(), end_date: end.toISOString()}, {has_time: true, timezone: props.zone})
	} catch (error) {
		problem.value = sayProblem(error, 'The task couldn\'t be planned. Try again.')
		return
	} finally {
		busy.value = false
	}
	open.value = false
	toasts.show(`Planned: ${said}`, {action: {label: 'Undo', run: () => {
		changes.set(task.id, before, timing).catch((error: unknown) => {
			toasts.show(sayProblem(error, 'That couldn\'t be undone.'), {problem: true})
		})
	}}})
}
</script>
