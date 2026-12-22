<template>
	<div
		v-if="ready"
		class="flex flex-col gap-2"
		data-find
	>
		<CButton
			class="self-start"
			look="quiet"
			:busy="looking"
			data-find="ask"
			@click="look"
		>
			Find a time
		</CButton>
		<p
			v-if="looking"
			class="text-sm text-muted"
			role="status"
		>
			Looking for a time that is free…
		</p>
		<p
			v-else-if="problem"
			class="text-sm text-danger"
			role="alert"
		>
			{{ problem }}
		</p>
		<template v-else-if="found">
			<p
				v-if="!found.times.length"
				class="text-sm text-muted"
				role="status"
				data-find="none"
			>
				No time is free {{ dueDay ? 'before this is due' : 'in the days ahead' }}.
			</p>
			<ul
				v-else
				class="flex flex-col gap-1"
				aria-label="Times that are free"
			>
				<li
					v-for="time in found.times"
					:key="time.start.getTime()"
				>
					<button
						type="button"
						class="flex min-h-tap w-full cursor-pointer flex-col justify-center rounded-control border border-border px-3 py-1.5 text-start hover:bg-primary-soft"
						data-find="time"
						@click="take(time)"
					>
						<span>{{ say(time) }}</span>
						<!-- As text, whatever the model wrote. -->
						<span
							v-if="time.reason"
							class="text-sm text-muted"
						>{{ time.reason }}</span>
					</button>
				</li>
			</ul>
			<p
				v-if="found.missing.length"
				class="text-sm text-muted"
				data-find="missing"
			>
				{{ missing }}
			</p>
			<p
				v-if="found.notSharing.length"
				class="text-sm text-muted"
				data-find="private"
			>
				{{ notSharing }}
			</p>
			<p
				v-if="found.times.length"
				class="text-sm text-muted"
			>
				The times are free by the calendars, tasks and hours Cria knows of. Which to show first was picked by AI.
			</p>
		</template>
	</div>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, ref, watch} from 'vue'
import {sayProblem} from '@/client/problem'
import {findTimes, type FoundTime, type FoundTimes, useAi} from '@/client/queries/ai'
import CButton from '@/components/ui/CButton.vue'
import {type Day, dayIn, dayLabel, minutesIn, timeIn} from '@/tasks/days'
import type {When} from '@/tasks/edit'

/**
 * Finds a time for a task, in its panel: when everyone it is given to is
 * free. The server works the times out, and its language model says
 * which suit the task. Taking one sets when the task is due; nothing is
 * changed before that. Not shown where the server has no model.
 */
const props = defineProps<{
	task: number
	/** The time zone the task's dates are meant in. */
	zone: string
	today: Day
	/** The day the task is due, or empty. */
	dueDay: string
}>()

const emit = defineEmits<{take: [when: When]}>()

const {ready} = useAi()
const looking = ref(false)
const problem = ref('')
const found = ref<FoundTimes | null>(null)

// Looking takes a while, and keeps the model busy: given up when the panel closes.
const leaving = new AbortController()
onBeforeUnmount(() => leaving.abort())

// Another task's times are not this one's.
watch(() => props.task, () => {
	found.value = null
	problem.value = ''
})

async function look(): Promise<void> {
	if (looking.value) {
		return
	}
	const task = props.task
	looking.value = true
	problem.value = ''
	found.value = null
	try {
		const times = await findTimes(task, props.zone, leaving.signal)
		if (task === props.task) {
			found.value = times
		}
	} catch (error) {
		if (task === props.task) {
			problem.value = sayProblem(error, 'No time could be looked for.')
		}
	} finally {
		looking.value = false
	}
}

function say(time: FoundTime): string {
	return `${dayLabel(dayIn(time.start, props.zone), props.today)}, ${timeIn(time.start, props.zone)} to ${timeIn(time.end, props.zone)}`
}

const missing = computed(() => {
	const names = found.value?.missing ?? []
	const who = names.length === 1 ? `${names[0]}'s calendar` : `The calendars of ${names.slice(0, -1).join(', ')} and ${names.at(-1)}`
	return `${who} couldn't be looked at: no Google account is linked, or Google didn't answer. Their tasks and hours were counted.`
})

const notSharing = computed(() => {
	const names = found.value?.notSharing ?? []
	const who = names.length === 1 ? names[0] : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`
	return `${who} ${names.length === 1 ? 'hasn\'t' : 'haven\'t'} let others find a time for them: nothing of theirs was looked at, and these times may not suit them. It is turned on in their settings.`
})

function take(time: FoundTime): void {
	emit('take', {day: dayIn(time.start, props.zone), minutes: minutesIn(time.start, props.zone)})
	found.value = null
}
</script>
