import {computed, type ComputedRef, type MaybeRefOrGetter, toValue} from 'vue'
import {useQuery} from '@tanstack/vue-query'
import {criaAiAsk, criaAiParseTask, criaAiStatus, criaAiTranscribe} from '@/client/generated/sdk.gen'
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
	}
}
