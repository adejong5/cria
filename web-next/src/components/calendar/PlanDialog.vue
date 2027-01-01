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
				v-if="estimate !== undefined"
				class="text-sm text-muted"
				data-plan-estimate
			>
				{{ length === estimate ? `${sayLength(estimate)} is a guess by AI from the task's words. Pick another if it's off.` : `AI guessed ${sayLength(estimate)}.` }}
			</p>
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
import {LENGTHS, lengthUntil, sayLength, sayStretch, stretchOf, USUAL_LENGTH} from '@/calendar/plan'
import {usePlanning} from '@/calendar/planning'
import {sayProblem} from '@/client/problem'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {type Day, isDay, minutesIn} from '@/tasks/days'
import {clockOf, minutesOf} from '@/tasks/edit'
import type {Row} from '@/tasks/rows'

/**
 * Asks when a task is to be done, before it is given that time: from
 * when, for how long, until when. Saving it makes the task due at the
 * start, until the end, which is what the server makes its event in
 * Google Calendar from. Made anew for each task that is planned: it
 * starts from the time it is given, and lasts as long as the task is
 * estimated to take, where it has an estimate.
 */
const props = defineProps<{
	row: Row
	/** The day and time that were pointed at. */
	from: {day: Day, minutes: number}
	zone: string
	today: Day
	/** What becomes of it in Google Calendar, as a sentence. Empty: nothing to say. */
	google: string
	/** How long the server's model guesses the task takes, in minutes: what the duration starts at. Left out: no guess. */
	estimate?: number
}>()
const open = defineModel<boolean>('open', {default: false})

const FIELD = 'min-h-tap w-full min-w-0 rounded-control border border-border-strong bg-surface px-3 text-base font-normal text-text'

const id = useId()
const give = usePlanning()

const day = ref<Day>(props.from.day)
const minutes = ref(props.from.minutes)
// A guess is where the duration starts; what the person picks is what is saved.
const length = ref(props.estimate ?? USUAL_LENGTH)
const stretch = computed(() => stretchOf(day.value, minutes.value, length.value, props.zone))
// A length that came from the end that was given is among the choices too.
const lengths = computed(() => [...new Set([...LENGTHS, length.value])].sort((a, b) => a - b))

const says = computed(() => sayStretch(stretch.value, props.zone, props.today))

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
	busy.value = true
	problem.value = ''
	try {
		await give(props.row, stretch.value, props.zone, `Planned: ${says.value}`)
	} catch (error) {
		problem.value = sayProblem(error, 'The task couldn\'t be planned. Try again.')
		return
	} finally {
		busy.value = false
	}
	open.value = false
}
</script>
