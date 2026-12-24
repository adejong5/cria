<template>
	<SettingsSection
		v-if="ready && (hours.data.value || hours.isError.value)"
		name="hours"
		title="Hours kept free of tasks"
		:saved="said"
		:failed="problem"
	>
		<p
			v-if="!hours.data.value"
			class="flex flex-wrap items-center gap-3 text-danger"
			role="alert"
			data-hours-failed
		>
			{{ sayProblem(hours.error.value, 'Your hours couldn\'t be loaded.') }}
			<CButton
				:busy="hours.isFetching.value"
				@click="hours.refetch()"
			>
				Try again
			</CButton>
		</p>
		<template v-else>
			<p class="text-sm text-muted">
				"Find a time" on a task suggests no time in these hours.
			</p>
			<div class="flex flex-wrap gap-4">
				<label
					v-for="each in TIMES"
					:key="each.field"
					class="flex flex-col gap-1 text-sm font-medium"
				>
					{{ each.label }}
					<input
						type="time"
						class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base font-normal text-text"
						:value="clockOf(hours.data.value[each.field])"
						:data-hours="each.field"
						@change="setTime(each.field, $event.target as HTMLInputElement)"
					>
				</label>
			</div>
			<fieldset class="flex flex-col gap-1">
				<legend class="mb-1 text-sm font-medium">
					Days I work
				</legend>
				<div class="flex flex-wrap gap-x-4">
					<label
						v-for="day in DAYS"
						:key="day.n"
						class="flex min-h-tap cursor-pointer items-center gap-2"
					>
						<input
							type="checkbox"
							class="size-5"
							:checked="hours.data.value.work_days.includes(day.n)"
							:data-hours-day="day.n"
							@change="setDay(day.n, ($event.target as HTMLInputElement).checked)"
						>
						{{ day.label }}
					</label>
				</div>
				<p class="text-sm text-muted">
					With no day chosen, no working hours are kept free. Sleep and wake the same time: no sleeping hours.
				</p>
			</fieldset>
			<label class="flex flex-col gap-1 text-sm font-medium">
				People who may see when I am free
				<input
					type="text"
					class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base font-normal text-text"
					autocapitalize="none"
					autocomplete="off"
					spellcheck="false"
					placeholder="Usernames, with commas between them"
					:value="hours.data.value.shared_with.join(', ')"
					data-hours-shared
					@change="setShared($event.target as HTMLInputElement)"
				>
				<span class="font-normal text-muted">
					They can use Find a time for a task that is given to you, and ask Cria when you and they are both free. Either way they see times when you are free, by your calendars, your tasks with a time and these hours, and never what you are doing at another time. You aren't told when they look. For anyone else, nothing of yours is looked at. Write each username exactly: Cria doesn't say whether a name is someone's.
				</span>
			</label>
			<p
				v-if="kept"
				class="flex flex-wrap items-center gap-3 text-sm text-muted"
				data-hours-zone
			>
				These hours are in {{ kept }} time.
				<CButton
					v-if="kept !== zone"
					@click="save({timezone: zone})"
				>
					Use {{ zone }} time
				</CButton>
			</p>
		</template>
	</SettingsSection>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {sayProblem} from '@/client/problem'
import {type Hours, useAi, useHours, useSaveHours} from '@/client/queries/ai'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import CButton from '@/components/ui/CButton.vue'
import {useAttempt} from '@/settings/attempt'
import {clockOf, minutesOf} from '@/tasks/edit'
import {useNow} from '@/tasks/now'

// When the person sleeps and works, which "Find a time" keeps free. Each
// change is saved as it is made. Only where the server finds times: where
// it has a language model.

type Time = 'sleep_from' | 'sleep_to' | 'work_from' | 'work_to'

const TIMES: readonly {field: Time, label: string}[] = [
	{field: 'sleep_from', label: 'I go to sleep at'},
	{field: 'sleep_to', label: 'I get up at'},
	{field: 'work_from', label: 'Work starts at'},
	{field: 'work_to', label: 'Work ends at'},
]

/** Monday first, as the app's weeks are. */
const DAYS: readonly {n: number, label: string}[] = [
	{n: 1, label: 'Mon'}, {n: 2, label: 'Tue'}, {n: 3, label: 'Wed'}, {n: 4, label: 'Thu'},
	{n: 5, label: 'Fri'}, {n: 6, label: 'Sat'}, {n: 0, label: 'Sun'},
]

const {ready} = useAi()
// Not asked for where the section doesn't show.
const hours = useHours(ready)
const saving = useSaveHours()
const {zone} = useNow()
const {attempt, said, problem} = useAttempt()

/** The time zone the saved hours are in: empty for hours that were never saved. */
const kept = computed(() => hours.data.value?.timezone ?? '')

/**
 * Saves the hours with a change. They stay in the time zone they are in:
 * a change made on a journey doesn't move a person's night. Hours that
 * were never saved are in the time zone the person is in now.
 */
function save(change: Partial<Hours>): Promise<boolean> {
	// As they show now: with a change that is still being saved.
	const now = hours.data.value
	if (!now) {
		return Promise.resolve(false)
	}
	return attempt('Your hours are saved.', 'That couldn\'t be saved. Try again.', () => saving.mutateAsync({...now, ...change, timezone: change.timezone ?? (now.timezone || zone.value)}))
}

async function setTime(field: Time, input: HTMLInputElement): Promise<void> {
	const minutes = minutesOf(input.value)
	// A cleared field is not a time, and one that wasn't saved is not in effect: the one before shows again.
	if (minutes === null || !await save({[field]: minutes})) {
		input.value = clockOf(hours.data.value?.[field] ?? 0)
	}
}

async function setShared(input: HTMLInputElement): Promise<void> {
	const names = [...new Set(input.value.split(/[\s,;]+/).map(name => name.replace(/^@/, '')).filter(Boolean))]
	// One that wasn't saved is not in effect: what was there shows again.
	if (!await save({shared_with: names})) {
		input.value = (hours.data.value?.shared_with ?? []).join(', ')
	}
}

async function setDay(day: number, works: boolean): Promise<void> {
	const days = (hours.data.value?.work_days ?? []).filter(each => each !== day)
	await save({work_days: works ? [...days, day] : days})
}
</script>
