<template>
	<div
		class="flex flex-col gap-2"
		data-repeat
	>
		<div class="flex min-w-0 flex-col gap-1">
			<label
				:for="uid + '-choice'"
				class="text-sm font-medium"
			>Repeat</label>
			<select
				:id="uid + '-choice'"
				class="min-h-tap min-w-0 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
				:value="choice"
				data-field="repeat"
				@change="choose(($event.target as HTMLSelectElement).value)"
			>
				<option value="">
					Doesn't repeat
				</option>
				<!-- What the task has and this list of choices doesn't: kept as it is until another is chosen. -->
				<option
					v-if="choice === 'kept'"
					value="kept"
				>
					A rule set elsewhere
				</option>
				<option
					v-if="choice === 'classic'"
					value="classic"
				>
					{{ old?.says }} (set in the classic app)
				</option>
				<option
					v-for="preset in presets"
					:key="preset.id"
					:value="preset.id"
				>
					{{ preset.label }}
				</option>
				<option
					v-if="due || choice === 'custom'"
					value="custom"
				>
					Custom…
				</option>
			</select>
		</div>

		<p
			v-if="says"
			class="text-sm text-muted"
			data-repeat-says
		>
			{{ says }}
		</p>
		<p
			v-if="!due"
			class="text-sm text-muted"
		>
			{{ rrule ? 'It has no due date to repeat from.' : 'A task repeats once it has a due date.' }}
		</p>
		<!-- #34: completing the task would end the repeat without a word. -->
		<p
			v-if="stalled"
			class="rounded-control border border-danger px-3 py-2 text-sm text-danger"
			role="alert"
			data-repeat-stalled
		>
			{{ STALLED }} Change the rule or the due date.
		</p>

		<form
			v-if="custom && due"
			class="flex flex-col gap-3 rounded-card border border-border p-3"
			data-repeat-custom
			@submit.prevent="setCustom"
		>
			<div class="flex flex-wrap items-center gap-2">
				<label :for="uid + '-every'">Every</label>
				<input
					:id="uid + '-every'"
					v-model.number="draft.every"
					type="number"
					min="1"
					max="999"
					required
					class="min-h-tap w-20 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
				>
				<select
					v-model="draft.unit"
					class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
					aria-label="Days, weeks, months or years"
					data-repeat-unit
				>
					<option
						v-for="unit in units"
						:key="unit.value"
						:value="unit.value"
					>
						{{ draft.every === 1 ? unit.one : unit.more }}
					</option>
				</select>
			</div>

			<fieldset
				v-if="draft.unit === 'WEEKLY'"
				class="flex flex-wrap gap-x-3 gap-y-1"
			>
				<legend class="mb-1 text-sm font-medium">
					On
				</legend>
				<label
					v-for="day in WEEK"
					:key="day"
					class="inline-flex min-h-9 cursor-pointer items-center gap-1"
				>
					<input
						v-model="draft.days"
						type="checkbox"
						:value="day"
					>
					{{ weekdayName(day).slice(0, 3) }}
				</label>
			</fieldset>

			<fieldset
				v-if="draft.unit === 'MONTHLY'"
				class="flex flex-col gap-1"
			>
				<legend class="mb-1 text-sm font-medium">
					On
				</legend>
				<label
					v-for="(option, index) in inMonths"
					:key="index"
					class="inline-flex min-h-9 cursor-pointer items-center gap-2"
				>
					<input
						type="radio"
						:name="uid + '-in-month'"
						:checked="option.inMonth === inMonth"
						@change="draft.inMonth = option.inMonth"
					>
					{{ option.label }}
				</label>
			</fieldset>

			<div class="flex flex-wrap items-center gap-2">
				<label :for="uid + '-ends'">Ends</label>
				<select
					:id="uid + '-ends'"
					v-model="draft.ends"
					class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
					data-repeat-ends
				>
					<option value="never">
						Never
					</option>
					<option value="on">
						On a day
					</option>
					<option value="after">
						After a number of times
					</option>
				</select>
				<input
					v-if="draft.ends === 'on'"
					v-model="draft.until"
					type="date"
					required
					:min="due"
					aria-label="The last day it repeats"
					class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
				>
				<input
					v-if="draft.ends === 'after'"
					v-model.number="draft.times"
					type="number"
					min="1"
					max="999"
					required
					aria-label="How many more times"
					class="min-h-tap w-20 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
				>
			</div>

			<p
				class="text-sm text-muted"
				data-repeat-draft
			>
				{{ drafted ? [sayRule(drafted, due, today), saySkips(drafted, due)].filter(Boolean).join('. ') : missing }}
			</p>
			<CButton
				type="submit"
				class="self-start"
				:disabled="!drafted"
			>
				Set
			</CButton>
		</form>

		<label
			v-if="rrule"
			class="inline-flex min-h-9 cursor-pointer items-center gap-2"
		>
			<input
				type="checkbox"
				:checked="from === 'completion'"
				data-repeat-from
				@change="emit('save', {rrule, repeat_from: ($event.target as HTMLInputElement).checked ? 'completion' : 'due'})"
			>
			Count from the day I finish it
		</label>
	</div>
</template>

<script setup lang="ts">
import {computed, reactive, ref, useId, watch} from 'vue'
import CButton from '@/components/ui/CButton.vue'
import type {Day} from '@/tasks/days'
import {STALLED} from '@/tasks/task'
import {type Classic, classicRepeat, type InMonth, type InYear, presetsFor, type Rule, ruleOf, ruleWith, rruleOf, sameInMonth, sameRule, sayInMonth, sayRepeat, sayRule, saySkips, type Unit, WEEK, type Weekday, weekdayName, weekdayOf} from '@/tasks/repeat'

/**
 * How a task repeats: a choice among the usual ones, named for the day
 * the task is due, or a rule made here. Whatever the task has is said in
 * words. A rule from elsewhere that this field can't hold is said too,
 * and stays as it is until another is chosen: looking changes nothing.
 */
const props = defineProps<{
	/** The task's rule; empty for none. */
	rrule: string
	/** Where the next date is counted from. */
	from: 'due' | 'completion'
	/** The day the task is due, in its own time zone; empty for none. */
	due: Day | ''
	/** The task's time zone: where the day a rule ends on is read. */
	zone: string
	today: Day
	/** The task's rule gives no next date from where the task is (isStalled). */
	stalled: boolean
	/** A repeat set in the classic app, which a rule set here replaces. */
	classic: Classic
}>()

const emit = defineEmits<{save: [repeat: {rrule: string, repeat_from: 'due' | 'completion'}]}>()

const uid = useId()

const held = computed(() => props.rrule ? ruleOf(props.rrule, props.zone) : null)
const old = computed(() => props.rrule ? null : classicRepeat(props.classic))
const presets = computed(() => props.due ? presetsFor(props.due) : [])

/** The person chose to make a rule here, and hasn't set it yet. */
const making = ref(false)
watch(() => props.rrule, () => {
	making.value = false
})

/** Which of the choices the task has. */
const choice = computed(() => {
	if (making.value) {
		return 'custom'
	}
	if (!props.rrule) {
		return old.value ? 'classic' : ''
	}
	if (!held.value) {
		return 'kept'
	}
	return presets.value.find(preset => sameRule(preset.rule, held.value))?.id ?? 'custom'
})
const custom = computed(() => choice.value === 'custom')

const says = computed(() => {
	const said = sayRepeat(props)
	if (!said) {
		return ''
	}
	if (held.value) {
		return [`${said}.`, saySkips(held.value, props.due)].filter(Boolean).join(' ')
	}
	return props.rrule ? `${said}. It stays as it is until you choose another.` : `${said}. Choose a repeat here to replace it.`
})

const units: readonly {value: Unit, one: string, more: string}[] = [
	{value: 'DAILY', one: 'day', more: 'days'},
	{value: 'WEEKLY', one: 'week', more: 'weeks'},
	{value: 'MONTHLY', one: 'month', more: 'months'},
	{value: 'YEARLY', one: 'year', more: 'years'},
]

/** When in a month a rule made here can be: as the due date says, and as the task's rule has it. */
const inMonths = computed(() => {
	const all: InMonth[] = presets.value.flatMap(preset => preset.rule.inMonth ?? [])
	const has = held.value?.inMonth
	if (has && !all.some(each => sameInMonth(each, has))) {
		all.push(has)
	}
	return all.map(inMonth => ({inMonth, label: `On ${sayInMonth(inMonth)}`}))
})

// The rule being made. It starts from the task's, or the classic one, or a week.
const draft = reactive({
	unit: 'WEEKLY' as Unit,
	every: 1,
	days: [] as Weekday[],
	/** When in a month: one of `inMonths`, as long as it is among them (see `inMonth`). */
	inMonth: null as InMonth | null,
	/** When in a year: what the rule this started from has. None: the date the task is due. */
	inYear: null as InYear | null,
	ends: 'never' as 'never' | 'on' | 'after',
	until: '',
	times: 5,
})

function start(): void {
	const from: Rule = held.value ?? old.value?.rule ?? ruleWith('WEEKLY')
	draft.unit = from.unit
	draft.every = from.every
	draft.days = from.days.length || !props.due ? [...from.days] : [weekdayOf(props.due)]
	draft.inMonth = from.inMonth
	draft.inYear = from.inYear
	draft.ends = from.ends.kind
	draft.until = from.ends.kind === 'on' ? from.ends.day : ''
	draft.times = from.ends.kind === 'after' ? from.ends.times : 5
}
// The form shows the task's rule whenever it is one made here.
watch([custom, () => props.rrule], ([shown]) => {
	if (shown) {
		start()
	}
}, {immediate: true})

// What was chosen for a month, while it is still offered: the offers go by
// the due date, which can change under an open form. Otherwise the first.
const inMonth = computed(() => (inMonths.value.find(each => sameInMonth(each.inMonth, draft.inMonth)) ?? inMonths.value[0])?.inMonth ?? null)

/** What the form still needs before it says a rule; empty when it says one. */
const missing = computed(() => {
	if (!(Number.isInteger(draft.every) && draft.every >= 1)) {
		return 'Say how often with a whole number, 1 or more.'
	}
	if (draft.unit === 'WEEKLY' && draft.days.length === 0) {
		return 'Choose at least one day.'
	}
	if (draft.ends === 'on' && !/^\d{4}-\d{2}-\d{2}$/.test(draft.until)) {
		return 'Choose the day it ends on.'
	}
	if (draft.ends === 'after' && !(Number.isInteger(draft.times) && draft.times >= 1)) {
		return 'Say how many more times with a whole number, 1 or more.'
	}
	return ''
})

/** The rule the form says, or null while it says none (see `missing`). */
const drafted = computed<Rule | null>(() => {
	if (missing.value) {
		return null
	}
	let ends: Rule['ends'] = {kind: 'never'}
	if (draft.ends === 'on') {
		ends = {kind: 'on', day: draft.until}
	}
	if (draft.ends === 'after') {
		ends = {kind: 'after', times: draft.times}
	}
	return {
		unit: draft.unit,
		every: draft.every,
		days: draft.unit === 'WEEKLY' ? WEEK.filter(day => draft.days.includes(day)) : [],
		inMonth: draft.unit === 'MONTHLY' ? inMonth.value : null,
		inYear: draft.unit === 'YEARLY' ? draft.inYear ?? presets.value.find(preset => preset.id === 'yearly')?.rule.inYear ?? null : null,
		ends,
	}
})

/** Where a rule set here counts from: as the task does now. A classic repeat that counted from the day the task was done still does. */
const countsFrom = computed(() => old.value?.fromDone ? 'completion' as const : props.from)

function choose(value: string): void {
	if (value === 'custom') {
		making.value = true
		return
	}
	making.value = false
	if (value === '') {
		// Nothing left to count from the day it is finished.
		emit('save', {rrule: '', repeat_from: 'due'})
		return
	}
	const preset = presets.value.find(each => each.id === value)
	if (preset) {
		emit('save', {rrule: rruleOf(preset.rule), repeat_from: countsFrom.value})
	}
}

function setCustom(): void {
	if (drafted.value) {
		emit('save', {rrule: rruleOf(drafted.value), repeat_from: countsFrom.value})
		making.value = false
	}
}
</script>
