<template>
	<!-- Not for a task that takes longer than a time is found for: taking a shorter one would cut it short. -->
	<div
		v-if="ready && (minutes ?? 0) <= MAX_MINUTES"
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
				No time is free {{ found.untilDue ? 'before this is due' : 'in the days ahead' }}.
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
import {findTimes, type FoundTime, type FoundTimes, MAX_MINUTES, MIN_MINUTES, useAi} from '@/client/queries/ai'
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
	/** The time zone the task's dates are meant in: the times show, and are taken, in it. */
	zone: string
	/** The time zone the person is in: their night and their hours go by it. */
	here: string
	today: Day
	/** How long the task takes, where it says: the times found are that long. */
	minutes?: number
}>()

// Taken: when the time starts and when it ends, so that all of it is the task's.
const emit = defineEmits<{take: [from: When, to: When]}>()

const {ready} = useAi()
const looking = ref(false)
const problem = ref('')
const found = ref<FoundTimes | null>(null)

// Looking takes a while, keeps the model busy, and is one at a time for a
// person on the server: given up when the panel closes or shows another task.
let asking: AbortController | undefined
function giveUp(): void {
	asking?.abort()
	asking = undefined
	looking.value = false
}
onBeforeUnmount(giveUp)

// Another task's times are not this one's.
watch(() => props.task, () => {
	giveUp()
	found.value = null
	problem.value = ''
})

async function look(): Promise<void> {
	if (looking.value) {
		return
	}
	const mine = new AbortController()
	asking = mine
	looking.value = true
	problem.value = ''
	found.value = null
	try {
		const times = await findTimes(props.task, props.here, props.minutes === undefined ? undefined : Math.max(MIN_MINUTES, props.minutes), mine.signal)
		if (asking === mine) {
			found.value = times
		}
	} catch (error) {
		if (asking === mine) {
			problem.value = sayProblem(error, 'No time could be looked for.')
		}
	} finally {
		// One given up for another task is not this task's looking.
		if (asking === mine) {
			asking = undefined
			looking.value = false
		}
	}
}

function say(time: FoundTime): string {
	return `${dayLabel(dayIn(time.start, props.zone), props.today)}, ${timeIn(time.start, props.zone)} to ${timeIn(time.end, props.zone)}`
}

/** Names as they are said: "a", "a and b", "a, b and c". */
function listNames(names: string[]): string {
	return names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`
}

const missing = computed(() => {
	const names = found.value?.missing ?? []
	const who = names.length === 1 ? `${names[0]}'s calendar` : `The calendars of ${listNames(names)}`
	return `${who} couldn't be looked at: no Google account is linked, or Google didn't answer. Their tasks and hours were counted.`
})

const notSharing = computed(() => {
	const names = found.value?.notSharing ?? []
	return `${listNames(names)} ${names.length === 1 ? 'hasn\'t' : 'haven\'t'} named you as someone who may see when they are free: nothing of theirs was looked at, and these times may not suit them. They can name you in their settings.`
})

function take(time: FoundTime): void {
	const at = (moment: Date): When => ({day: dayIn(moment, props.zone), minutes: minutesIn(moment, props.zone)})
	emit('take', at(time.start), at(time.end))
	found.value = null
}
</script>
