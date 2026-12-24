import {computed, type ComputedRef, type MaybeRefOrGetter, toValue} from 'vue'
import {useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {criaAiAsk, criaAiHoursRead, criaAiHoursUpdate, criaAiParseTask, criaAiSchedule, criaAiStatus, criaAiTranscribe} from '@/client/generated/sdk.gen'
import type {CriaHours} from '@/client/generated/types.gen'
import {ApiProblem} from '@/client/problem'
import {type Day, isDay} from '@/tasks/days'
import {minutesOf} from '@/tasks/edit'
import {type Rule, ruleOf} from '@/tasks/repeat'

/**
 * What the server has of AI, which its features are shown by: `ready`, a
 * language model that answers, and `speech`, a way to write down what
 * someone says. Asked once it is `wanted`, and then once in a while. A
 * server that can't be asked has neither.
 */
export function useAi(wanted: MaybeRefOrGetter<boolean> = true): {ready: ComputedRef<boolean>, speech: ComputedRef<boolean>, known: ComputedRef<boolean>} {
	const status = useQuery({
		queryKey: ['ai'],
		queryFn: async () => (await criaAiStatus()).data,
		enabled: computed(() => toValue(wanted)),
		staleTime: 60_000,
		retry: false,
	})
	return {
		ready: computed(() => status.data.value?.ready === true),
		speech: computed(() => status.data.value?.speech === true),
		// Whether the server has said: until then, nothing is known to be missing.
		known: computed(() => status.data.value !== undefined || status.isError.value),
	}
}

/** Has the server write down what is said in a clip. Empty when nothing was heard. Takes some seconds. */
export async function transcribe(clip: Blob): Promise<string> {
	return (await criaAiTranscribe({body: {clip}})).data.text ?? ''
}

/** A task a sentence was read as by the language model: to look at, not saved. */
export interface Sentence {
	title: string
	/** The titles of the further tasks, for a sentence that names several things: each is a task with the rest of this one. */
	more: string[]
	notes: string
	/** The list the sentence names, or null when it names none. */
	list: number | null
	due: {day: Day, minutes: number | null} | null
	/** How it repeats, as the server takes a rule. Only with a day it is due. */
	repeat: string
	/** The same, for saying it in words: null for a rule the app has no words for. */
	rule: Rule | null
	/** Seconds before it is due, for each reminder. Only with a day it is due. */
	reminders: number[]
	people: {id: number, username: string, name: string}[]
	/** As the server counts it, or null when nothing was said. */
	priority: number | null
	labels: {id: number, title: string}[]
	/** What the model said that didn't hold and was left out, in words: "the list". */
	leftOut: string[]
}

const FIELDS: Record<string, string> = {
	title: 'the title',
	more_titles: 'some of the tasks',
	list_id: 'the list',
	due_date: 'the day',
	due_time: 'the time',
	repeat: 'the repeat',
	reminders: 'a reminder',
	assignees: 'who it is for',
	labels: 'a label',
}

/**
 * Has the server's language model read a sentence as a task. `list` is
 * the list it goes to when the sentence names none, and `zone` where the
 * person is: "today" and "at 8" are theirs. Takes some seconds.
 */
export async function readSentence(text: string, list: number | undefined, zone: string): Promise<Sentence> {
	const read = (await criaAiParseTask({body: {text, ...(list !== undefined && list > 0 ? {list_id: list} : {}), timezone: zone}})).data
	const day = isDay(read.due_date) ? read.due_date : null
	const repeat = day ? read.repeat ?? '' : ''
	return {
		title: read.title ?? '',
		more: read.more_titles ?? [],
		notes: read.notes ?? '',
		list: read.list_id ? read.list_id : null,
		due: day ? {day, minutes: minutesOf(read.due_time ?? '')} : null,
		repeat,
		rule: repeat ? ruleOf(repeat, read.timezone ?? zone) : null,
		reminders: day ? read.reminders ?? [] : [],
		people: (read.assignees ?? []).flatMap(each => each.id === undefined ? [] : [{id: each.id, username: each.username ?? '', name: each.name ?? ''}]),
		priority: read.priority ? read.priority : null,
		labels: (read.labels ?? []).flatMap(each => each.id === undefined ? [] : [{id: each.id, title: each.title ?? ''}]),
		leftOut: (read.left_out ?? []).map(field => FIELDS[field] ?? field),
	}
}

/** A task an answer is about. */
export interface AnswerTask {
	id: number
	title: string
	/** The name of the list it is in. */
	list: string
	done: boolean
	due: {day: Day, minutes: number | null} | null
}

/** What the language model answered to a question, and the tasks that is about. */
export interface Reply {
	text: string
	tasks: AnswerTask[]
	/** The times it suggests for something: ones the server found free. None for most answers. */
	times: {start: Date, end: Date}[]
	/** What the times are for, as a title for a task that keeps one. Empty when the model said nothing. */
	timesFor: string
}

/**
 * Has the server's language model answer a question about the person's
 * tasks. It looks them up as the person, and changes nothing. `zone` is
 * where the person is: "today" and "last week" are theirs. Takes a
 * while: the model is asked several times.
 */
export async function askQuestion(question: string, zone: string, signal?: AbortSignal): Promise<Reply> {
	const answer = (await criaAiAsk({body: {question, timezone: zone}, signal})).data
	return {
		text: answer.answer ?? '',
		tasks: (answer.tasks ?? []).flatMap(each => each.id === undefined ? [] : [{
			id: each.id,
			title: each.title ?? '',
			list: each.list ?? '',
			done: each.done === true,
			due: isDay(each.due_date) ? {day: each.due_date, minutes: minutesOf(each.due_time ?? '')} : null,
		}]),
		times: (answer.times ?? []).flatMap(each => {
			const start = new Date(each.start ?? ''), end = new Date(each.end ?? '')
			return Number.isNaN(start.getTime()) || Number.isNaN(end.getTime()) || end <= start ? [] : [{start, end}]
		}),
		timesFor: answer.times_for ?? '',
	}
}

/** A time everyone a task is given to is free, and why the model picked it. */
export interface FoundTime {
	start: Date
	end: Date
	reason: string
}

/**
 * The times found for a task, whose calendar couldn't be looked at, and
 * who doesn't let others see when they are free (usernames).
 */
export interface FoundTimes {
	times: FoundTime[]
	missing: string[]
	notSharing: string[]
	/** Whether times were looked for only until the task is due, and not in the days ahead. */
	untilDue: boolean
}

/** The shortest and the longest a time is found for, in minutes: findtime.MinMinutes and findtime.MaxMinutes on the server. */
export const MIN_MINUTES = 15
export const MAX_MINUTES = 480

/** The server's code for a question the model made nothing of: asked another way, it may be answered. */
export const NOT_WORKED_OUT = 90071

/** The server's code for "a time is being found for you already", and how long until it is asked again. */
const FIND_BUSY = 90077
const AGAIN_AFTER = 400

/**
 * Has the server find times for a task: when everyone it is given to
 * is free, of which the model picks up to three. Nothing is changed.
 * It takes a while: calendars are read, and the model is asked.
 */
export async function findTimes(task: number, zone: string, minutes?: number, signal?: AbortSignal): Promise<FoundTimes> {
	const ask = async () => (await criaAiSchedule({body: {task_id: task, timezone: zone, ...(minutes === undefined ? {} : {minutes})}, signal})).data
	const found = await ask().catch(async (error: unknown) => {
		// A search that was given up a moment ago (for another task) can
		// still be ending on the server: asked once more, a moment later.
		if (!(error instanceof ApiProblem) || error.code !== FIND_BUSY || signal?.aborted) {
			throw error
		}
		await new Promise(resolve => setTimeout(resolve, AGAIN_AFTER))
		return ask()
	})
	return {
		times: (found.slots ?? []).flatMap(each => {
			const start = new Date(each.start ?? ''), end = new Date(each.end ?? '')
			return Number.isNaN(start.getTime()) || Number.isNaN(end.getTime()) ? [] : [{start, end, reason: each.reason ?? ''}]
		}),
		missing: found.calendars_missing ?? [],
		notSharing: found.not_sharing ?? [],
		untilDue: found.until_due ?? false,
	}
}

/**
 * The hours a person keeps free of tasks: minutes after midnight, and the
 * days they work (0: Sunday). shared_with: the usernames of those who may
 * have a time found for a task that is given to this person. The fields
 * are the API's, each with a value.
 */
export type Hours = {[Field in Exclude<keyof CriaHours, '$schema'>]-?: NonNullable<CriaHours[Field]>}

const hoursKey = ['ai', 'hours'] as const

function hoursOf(read: CriaHours): Hours {
	return {
		sleep_from: read.sleep_from ?? 0,
		sleep_to: read.sleep_to ?? 0,
		work_from: read.work_from ?? 0,
		work_to: read.work_to ?? 0,
		work_days: read.work_days ?? [],
		timezone: read.timezone ?? '',
		shared_with: read.shared_with ?? [],
	}
}

/** The person's own hours. Not read while wanted is false. */
export function useHours(wanted: MaybeRefOrGetter<boolean> = true) {
	return useQuery({
		queryKey: hoursKey,
		enabled: () => toValue(wanted),
		queryFn: async () => hoursOf((await criaAiHoursRead()).data),
	})
}

/**
 * Saves the person's hours, in place of what they had. They are sent
 * whole, so they show at once: a second change made before the first is
 * saved is a change to that one, and doesn't undo it. Saves go one after
 * another, and what the server has is read again when one fails.
 */
export function useSaveHours() {
	const queries = useQueryClient()
	const saving = ['ai', 'hours', 'save'] as const
	return useMutation({
		mutationKey: saving,
		scope: {id: 'ai-hours'},
		mutationFn: async (hours: Hours) => hoursOf((await criaAiHoursUpdate({body: hours})).data),
		onMutate: async hours => {
			await queries.cancelQueries({queryKey: hoursKey})
			const before = queries.getQueryData<Hours>(hoursKey)
			queries.setQueryData(hoursKey, hours)
			return {before}
		},
		// As the server has them: its order, its spelling of names. Not
		// while a later change waits, which shows already and would be undone.
		// This save still counts as under way here.
		onSuccess: saved => {
			if (queries.isMutating({mutationKey: saving}) <= 1) {
				queries.setQueryData(hoursKey, saved)
			}
		},
		// What was there shows again, and is asked for anew. Not while a
		// later change waits: it is all of the hours as they show, this
		// change with them, and what it shows is not to be undone under it.
		onError: (_, __, context) => {
			if (queries.isMutating({mutationKey: saving}) > 1) {
				return
			}
			if (context?.before !== undefined) {
				queries.setQueryData(hoursKey, context.before)
			}
			return queries.invalidateQueries({queryKey: hoursKey})
		},
	})
}
