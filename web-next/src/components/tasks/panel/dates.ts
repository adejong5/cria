import {computed, type ComputedRef, type Ref} from 'vue'
import type {Schedule} from '@/client/generated/types.gen'
import {MAX_MINUTES, MIN_MINUTES} from '@/client/queries/ai'
import type {Fields, Timing} from '@/client/queries/task'
import {type Day, dayLabel, knownZone} from '@/tasks/days'
import {type Anchor, dateOf, type When, whenOf} from '@/tasks/edit'
import {dueOf, instantOf, type Task} from '@/tasks/task'
import {ZONES} from '@/tasks/zones'

/**
 * A task's dates as its panel shows and changes them. They are meant in
 * the task's own time zone, which is the person's until another is
 * chosen: the fields show them there. `set` sends a change.
 */
export function useTaskDates(
	task: ComputedRef<Task | undefined>,
	schedule: ComputedRef<Schedule | undefined>,
	mine: Ref<string>,
	today: Ref<Day>,
	set: (fields: Fields, timing?: Timing) => void,
) {
	const zone = computed(() => schedule.value?.timezone ? knownZone(schedule.value.timezone) : mine.value)
	const hasTime = computed(() => schedule.value?.has_time === true && instantOf(task.value?.due_date) !== null)
	const due = computed(() => whenOf(task.value?.due_date, hasTime.value, zone.value))
	const start = computed(() => whenOf(task.value?.start_date, hasTime.value, zone.value))
	const end = computed(() => whenOf(task.value?.end_date, hasTime.value, zone.value))
	/**
	 * How long the task takes, in minutes: from when it is due until it ends,
	 * for one with a time of day that ends later. Between a quarter of an hour
	 * and eight hours, which is what a time can be found for.
	 */
	const length = computed(() => {
		const from = instantOf(task.value?.due_date), to = instantOf(task.value?.end_date)
		if (!hasTime.value || !from || !to || to <= from) {
			return undefined
		}
		return Math.min(MAX_MINUTES, Math.max(MIN_MINUTES, Math.round((to.getTime() - from.getTime()) / 60000)))
	})
	/** The dates the task has: a reminder can count from these. */
	const dated = computed<Anchor[]>(() => (['due_date', 'start_date', 'end_date'] as const).filter(field => instantOf(task.value?.[field]) !== null))

	/** Whether the due date has a time is said with it: a time field left empty is none. */
	function setDue(when: When): void {
		const timed = when.day !== '' && when.minutes !== null
		// The schedule is written only when it changes: another day at the same
		// kind of time, in the same zone, is the task's date and nothing else.
		const same = timed === (schedule.value?.has_time === true) && schedule.value?.timezone === zone.value
		set({due_date: dateOf(when, zone.value)}, same ? undefined : {has_time: timed, timezone: zone.value})
	}

	/**
	 * A stretch of time for the task: due at its start, until its end. The
	 * end is what makes the task's calendar event as long as the stretch.
	 */
	function setStretch(from: When, to: When): void {
		const same = schedule.value?.has_time === true && schedule.value.timezone === zone.value
		set({due_date: dateOf(from, zone.value), end_date: dateOf(to, zone.value)}, same ? undefined : {has_time: true, timezone: zone.value})
	}

	/** The start or the end: at a time when the due date has one. */
	function setOther(field: 'start_date' | 'end_date', when: When): void {
		set({[field]: dateOf(when, zone.value)})
	}

	/** Another time zone: the dates stay what the fields say, there. */
	function setZone(to: string): void {
		const fields: Fields = {}
		if (due.value.day) {
			fields.due_date = dateOf(due.value, to)
		}
		if (start.value.day) {
			fields.start_date = dateOf(start.value, to)
		}
		if (end.value.day) {
			fields.end_date = dateOf(end.value, to)
		}
		set(fields, {has_time: hasTime.value, timezone: to})
	}

	// The task's zone and the person's are among the choices, whatever the browser's own list has.
	const zones = computed(() => [zone.value, mine.value].every(each => ZONES.includes(each))
		? ZONES
		: [...new Set([zone.value, mine.value, ...ZONES])].sort())

	/** A time meant somewhere else, said where the person is. */
	const dueHint = computed(() => {
		if (!task.value || !due.value.day || zone.value === mine.value) {
			return ''
		}
		const there = zone.value.replaceAll('_', ' ')
		const here = dueOf(task.value, schedule.value, mine.value)
		return hasTime.value && here
			? `In ${there} time. Where you are, that is ${dayLabel(here.day, today.value)} ${here.time}.`
			: `A day in ${there}.`
	})

	return {zone, hasTime, due, start, end, length, dated, setDue, setStretch, setOther, setZone, zones, dueHint}
}
