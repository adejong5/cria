<template>
	<div class="flex flex-col gap-1">
		<span
			:id="id"
			class="text-sm font-medium"
		>Reminders</span>
		<ul
			v-if="said.length"
			class="flex flex-wrap gap-1.5"
			:aria-labelledby="id"
			data-reminders
		>
			<li
				v-for="(each, index) in said"
				:key="index"
			>
				<CChip
					:remove-label="mayWrite ? `Remove the reminder: ${each}` : undefined"
					@remove="remove(index)"
				>
					{{ each }}
				</CChip>
			</li>
		</ul>
		<p
			v-else-if="!mayWrite"
			class="text-muted"
		>
			None
		</p>
		<details
			v-if="mayWrite"
			ref="details"
		>
			<summary class="inline-flex min-h-9 cursor-pointer list-none items-center rounded-control px-2 text-sm text-primary-text hover:bg-primary-soft [&::-webkit-details-marker]:hidden">
				Add a reminder
			</summary>
			<form
				class="mt-1 flex flex-col gap-2 rounded-card border border-border bg-surface p-2"
				novalidate
				@submit.prevent="add"
			>
				<select
					v-model="kind"
					class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
					aria-label="When to remind"
				>
					<option value="at">
						At a set time
					</option>
					<option
						v-for="anchor in offered"
						:key="anchor.value"
						:value="anchor.value"
					>
						Counted from {{ anchor.label }}
					</option>
				</select>
				<div
					v-if="kind === 'at'"
					class="flex flex-wrap gap-2"
				>
					<input
						v-model="day"
						type="date"
						class="min-h-tap min-w-0 flex-1 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
						aria-label="Reminder: day"
					>
					<input
						v-model="clock"
						type="time"
						class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
						aria-label="Reminder: time"
					>
				</div>
				<div
					v-else
					class="flex flex-wrap gap-2"
				>
					<input
						v-model.number="amount"
						type="number"
						min="0"
						step="1"
						inputmode="numeric"
						class="min-h-tap w-20 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
						aria-label="How long"
					>
					<select
						v-model="unit"
						class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
						aria-label="Unit"
					>
						<option value="minutes">
							minutes
						</option>
						<option value="hours">
							hours
						</option>
						<option value="days">
							days
						</option>
					</select>
					<select
						v-model="after"
						class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
						aria-label="Before or after"
					>
						<option :value="false">
							before
						</option>
						<option :value="true">
							after
						</option>
					</select>
				</div>
				<p
					v-if="problem"
					class="text-sm text-danger"
					role="alert"
				>
					{{ problem }}
				</p>
				<CButton
					type="submit"
					class="self-start"
				>
					Add
				</CButton>
			</form>
		</details>
	</div>
</template>

<script setup lang="ts">
import {computed, ref, useId, useTemplateRef, watch} from 'vue'
import type {TaskReminder} from '@/client/generated/types.gen'
import CButton from '@/components/ui/CButton.vue'
import CChip from '@/components/ui/CChip.vue'
import {type Day, dayLabel, isDay, timeIn} from '@/tasks/days'
import {type Anchor, anchors, minutesOf, reminderOf, remindingOf, sayFrom, type Unit} from '@/tasks/edit'
import {instantOf} from '@/tasks/task'

/**
 * A task's reminders: at a set time, or so long before or after one of
 * its dates. One is taken away and another added; there is nothing to
 * change about one.
 */
const props = defineProps<{
	reminders: readonly TaskReminder[]
	/** The person's time zone: where a set time is read. */
	zone: string
	today: Day
	/** The dates the task has: a reminder can count from these. */
	dated: readonly Anchor[]
	mayWrite: boolean
}>()

const emit = defineEmits<{save: [reminders: TaskReminder[]]}>()

const id = useId()
const details = useTemplateRef<HTMLDetailsElement>('details')

const said = computed(() => props.reminders.map(reminder => {
	const reminding = remindingOf(reminder, props.zone)
	if (reminding.kind === 'from') {
		return sayFrom(reminding)
	}
	const instant = instantOf(reminder.reminder)
	return instant && reminding.when.day ? `${dayLabel(reminding.when.day, props.today)} ${timeIn(instant, props.zone)}` : 'At no time'
}))

const offered = computed(() => anchors.filter(anchor => props.dated.includes(anchor.value)))

const kind = ref<'at' | Anchor>('at')
const day = ref('')
const clock = ref('09:00')
const amount = ref(1)
const unit = ref<Unit>('hours')
const after = ref(false)
const problem = ref('')

// A date the reminder counted from was taken away: back to a set time.
watch(offered, now => {
	if (kind.value !== 'at' && !now.some(anchor => anchor.value === kind.value)) {
		kind.value = 'at'
	}
})

function remove(index: number): void {
	emit('save', props.reminders.filter((_each, at) => at !== index))
}

function add(): void {
	problem.value = ''
	let made: TaskReminder | null
	if (kind.value === 'at') {
		if (!isDay(day.value)) {
			problem.value = 'Choose a day.'
			return
		}
		made = reminderOf({kind: 'at', when: {day: day.value, minutes: minutesOf(clock.value) ?? 9 * 60}}, props.zone)
	} else {
		if (!Number.isFinite(amount.value) || amount.value < 0) {
			problem.value = 'Say how long.'
			return
		}
		made = reminderOf({kind: 'from', anchor: kind.value, amount: amount.value, unit: unit.value, after: after.value}, props.zone)
	}
	if (!made) {
		return
	}
	emit('save', [...props.reminders, made])
	day.value = ''
	if (details.value) {
		details.value.open = false
	}
}
</script>
