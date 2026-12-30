<template>
	<div class="flex min-h-0 flex-col rounded-card border border-border bg-surface">
		<!-- The week's days: choosing one shows what is due on it, and on a narrow screen its column alone. -->
		<div
			class="grid grid-cols-7 border-b border-border"
			:class="whole ? 'pl-12' : ''"
			role="group"
			aria-label="Days of the week"
		>
			<button
				v-for="day in week"
				:key="day"
				type="button"
				class="flex min-h-tap flex-col items-center justify-center rounded-control py-1 text-sm hover:bg-primary-soft"
				:class="day === selected ? 'bg-primary-soft font-semibold text-primary-text' : 'text-muted'"
				:aria-pressed="day === selected"
				:aria-current="day === today ? 'date' : undefined"
				:aria-label="dayHeading(day, today)"
				:data-day-button="day"
				@click="emit('select', day)"
			>
				<span aria-hidden="true">{{ weekdayName(day).slice(0, 3) }}</span>
				<span
					class="flex size-7 items-center justify-center rounded-full"
					:class="day === today ? 'bg-primary text-on-primary' : ''"
					aria-hidden="true"
				>{{ Number(day.slice(8)) }}</span>
			</button>
		</div>

		<!-- All-day events, above the hours. Their days are the dates as they are, in no time zone. -->
		<ul
			v-if="bars.length"
			class="grid gap-x-1 gap-y-0.5 border-b border-border py-1 pr-1"
			:class="whole ? 'pl-12' : 'pl-1'"
			:style="{gridTemplateColumns: `repeat(${days.length}, minmax(0, 1fr))`}"
			aria-label="All-day events"
			data-all-day
		>
			<li
				v-for="bar in bars"
				:key="bar.entry.key"
				class="min-w-0"
				:style="{gridColumn: `${bar.from + 1} / span ${bar.days}`}"
				:data-entry="bar.entry.key"
				:data-from="days[bar.from]"
				:data-days="bar.days"
			>
				<EntryLink
					:entry="bar.entry"
					:label="said(bar.entry, days[bar.from]!)"
					class="block truncate border-l-4 px-1.5 py-0.5 text-sm"
					:class="[bar.before ? '' : 'rounded-l-control', bar.after ? '' : 'rounded-r-control', bar.entry.colour ? '' : 'border-primary bg-primary-soft']"
					:style="tint(bar.entry)"
				>
					{{ bar.entry.title || 'Busy' }}
				</EntryLink>
			</li>
		</ul>

		<!-- The hours. It starts at the morning, and scrolls. -->
		<div
			ref="hours"
			class="relative flex max-h-[calc(100dvh-18rem)] min-h-64 overflow-y-auto"
			tabindex="0"
			role="group"
			aria-label="Hours of the day"
		>
			<div
				class="relative h-[72rem] w-12 shrink-0 text-xs text-muted"
				aria-hidden="true"
			>
				<span
					v-for="hour in 23"
					:key="hour"
					class="absolute right-1.5 -translate-y-1/2"
					:style="{top: `${hour / 24 * 100}%`}"
				>{{ hourLabel(hour) }}</span>
			</div>
			<div
				class="grid h-[72rem] min-w-0 flex-1 bg-[repeating-linear-gradient(to_bottom,transparent_0,transparent_calc(3rem-1px),var(--color-border)_calc(3rem-1px),var(--color-border)_3rem)]"
				:style="{gridTemplateColumns: `repeat(${days.length}, minmax(0, 1fr))`}"
			>
				<section
					v-for="column in columns"
					:key="column.day"
					class="relative min-w-0 border-l border-border"
					:class="column.day === selected && whole ? 'bg-primary-soft/40' : ''"
					:aria-label="dayHeading(column.day, today)"
					:data-day="column.day"
					@dragover="onDragOver($event, column.day)"
					@dragleave="onDragLeave"
					@drop="onDrop"
				>
					<!-- Where the task that is dragged would start, were it let go now. -->
					<div
						v-if="landing?.day === column.day"
						class="pointer-events-none absolute inset-x-0 z-20 overflow-hidden rounded-control border-2 border-dashed border-primary bg-primary-soft px-1 text-xs font-medium leading-tight text-primary-text"
						:style="{top: `${landing.minutes / DAY * 100}%`, height: `${Math.min(Math.max(dropping ?? 0, SHORTEST), DAY - landing.minutes) / DAY * 100}%`}"
						aria-hidden="true"
						data-landing
					>
						{{ timeIn(instantAt(landing.day, landing.minutes, zone), zone) }}
					</div>
					<!-- Now, on today. -->
					<div
						v-if="column.day === today"
						class="pointer-events-none absolute inset-x-0 z-10 border-t-2 border-danger"
						:style="{top: `${nowAt / DAY * 100}%`}"
						aria-hidden="true"
						data-now
					/>
					<ol>
						<li
							v-for="block in column.blocks"
							:key="block.entry.key"
							class="absolute p-px"
							:style="{
								top: `${block.from / DAY * 100}%`,
								height: `${(block.to - block.from) / DAY * 100}%`,
								left: `${block.column / block.columns * 100}%`,
								width: `${100 / block.columns}%`,
							}"
							:data-entry="block.entry.key"
							:data-from="block.from"
							:data-to="block.to"
							:draggable="mayDrag(block)"
							:class="[mayDrag(block) ? 'cursor-grab' : '', held === block.entry.key ? 'opacity-50' : '']"
							@dragstart="onDragStart($event, block)"
							@dragend="onDragEnd"
						>
							<EntryLink
								:entry="block.entry"
								:label="said(block.entry, column.day)"
								class="block h-full overflow-hidden border-l-4 px-1 text-xs leading-tight"
								:class="[block.before ? '' : 'rounded-t-control', block.after ? '' : 'rounded-b-control', block.entry.colour ? '' : 'border-primary bg-primary-soft']"
								:style="tint(block.entry)"
							>
								<span
									class="block truncate font-medium"
									data-title
								>{{ block.entry.title || 'Busy' }}</span>
								<span class="block truncate text-muted">{{ timeIn(block.entry.start, zone) }}</span>
							</EntryLink>
						</li>
					</ol>
				</section>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import {computed, onMounted, ref, useTemplateRef, watch} from 'vue'
import EntryLink from '@/components/calendar/EntryLink.vue'
import {timeAt} from '@/calendar/plan'
import {allDaySpan, barsOn, type Block, blocksOn, DAY, type Entry, SHORTEST} from '@/calendar/week'
import {type Day, dateLabel, dayHeading, instantAt, minutesIn, timeIn, weekdayName} from '@/tasks/days'

/**
 * A week of entries: the days across, the hours down, all-day events in
 * a row on top. `days` are the days it has columns for: the whole week,
 * or on a narrow screen the chosen day alone. A task that is dragged from
 * beside it can be let go at a time, and one that is in it can be dragged
 * to another.
 */
const props = defineProps<{
	/** The week's seven days. */
	week: readonly Day[]
	/** The days that have a column. */
	days: readonly Day[]
	selected: Day
	today: Day
	zone: string
	/** The time now. */
	now: Date
	/** What is in the week: events, and tasks with a time. */
	entries: readonly Entry[]
	/** How many minutes the task lasts that is being dragged and can be let go here. Null: none is. */
	dropping: number | null
}>()
const emit = defineEmits<{
	select: [day: Day]
	/** The dragged task was let go at a time of a day, in minutes after midnight. */
	drop: [day: Day, minutes: number]
	/** An entry of the week is being dragged. */
	pick: [entry: Entry]
	/** It no longer is, wherever it was let go. */
	release: []
}>()

const whole = computed(() => props.days.length > 1)
const bars = computed(() => barsOn(props.entries, props.days))
const columns = computed(() => props.days.map(day => ({day, blocks: blocksOn(props.entries, day, props.zone)})))
const nowAt = computed(() => minutesIn(props.now, props.zone))

// An hour as the person's language writes it: 9 AM, 09. Read off a clock in UTC, which has every hour once.
const hourFormat = new Intl.DateTimeFormat(undefined, {hour: 'numeric', timeZone: 'UTC'})
const hourLabel = (hour: number) => hourFormat.format(Date.UTC(2000, 0, 1, hour)).replace(/\s/g, ' ')

/** An entry in its calendar's colour: a bar of it, and a wash of it behind the text. */
function tint(entry: Entry): Record<string, string> | undefined {
	return entry.colour
		? {borderColor: entry.colour, background: `color-mix(in srgb, ${entry.colour} 18%, var(--color-surface))`}
		: undefined
}

/** An entry as it is read out. `day` is the day it is drawn on here. */
function said(entry: Entry, day: Day): string {
	const title = entry.title || 'Busy'
	let when: string
	if (entry.allDay) {
		const span = allDaySpan(entry)
		when = span.first === span.last
			? `all day ${dateLabel(span.first, props.today)}`
			: `all day from ${dateLabel(span.first, props.today)} to ${dateLabel(span.last, props.today)}`
	} else {
		when = `${dateLabel(day, props.today)}, ${timeIn(entry.start, props.zone)} to ${timeIn(entry.end, props.zone)}`
	}
	return [title, when, entry.location, entry.calendar].filter(Boolean).join(', ')
}

// Where the dragged task would start. Of anything else that is dragged over the week, nothing is made.
const landing = ref<{day: Day, minutes: number} | null>(null)
watch(() => props.dropping, () => {
	landing.value = null
})

// The entry that is dragged, and how many minutes under its start it was taken hold of: it starts that much above the pointer.
const held = ref<string | null>(null)
let grabbed = 0

/** Not by the part that goes on from the day before: its start isn't there. */
function mayDrag(block: Block): boolean {
	return block.entry.movable === true && !block.before
}

function onDragStart(event: DragEvent, block: Block): void {
	if (!mayDrag(block)) {
		return
	}
	const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
	grabbed = Math.max(0, (event.clientY - box.top) / (box.height || 1) * (block.to - block.from))
	held.value = block.entry.key
	// Some browsers drag nothing that has no data. Not as text: a field it is let go over would take it.
	event.dataTransfer?.setData('application/x-cria-task', String(block.entry.task))
	if (event.dataTransfer) {
		event.dataTransfer.effectAllowed = 'move'
	}
	emit('pick', block.entry)
}

function onDragEnd(): void {
	grabbed = 0
	held.value = null
	emit('release')
}

function onDragOver(event: DragEvent, day: Day): void {
	if (props.dropping === null) {
		return
	}
	// Saying so is what allows the drop.
	event.preventDefault()
	const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
	const minutes = timeAt((event.clientY - box.top) / (box.height || 1) - grabbed / DAY)
	// The browser says "over" many times a second: the week is drawn again only when the time changes.
	if (landing.value?.day !== day || landing.value.minutes !== minutes) {
		landing.value = {day, minutes}
	}
}

function onDragLeave(event: DragEvent): void {
	// Not when it is only over something else in the same column.
	if (!(event.relatedTarget instanceof Node && (event.currentTarget as HTMLElement).contains(event.relatedTarget))) {
		landing.value = null
	}
}

function onDrop(event: DragEvent): void {
	const at = landing.value
	if (props.dropping === null || !at) {
		return
	}
	event.preventDefault()
	landing.value = null
	emit('drop', at.day, at.minutes)
}

// The day starts at seven: the night is above, a scroll away.
const hours = useTemplateRef<HTMLElement>('hours')
onMounted(() => {
	const element = hours.value
	if (element) {
		element.scrollTop = element.scrollHeight * 7 / 24
	}
})
</script>
