import {parseDate} from '@upstream/modules/quickAddMagic/dateParser'
import {getItemsFromPrefix} from '@upstream/modules/quickAddMagic/prefixParser'
import {cleanupItemText} from '@upstream/modules/quickAddMagic/textCleanup'
import {prefixesOf, type Style} from '@/quickadd/style'
import {priorityOf} from '@/tasks/edit'
import type {Level} from '@/tasks/task'
import type {Day} from '@/tasks/days'

// What a line of text says about the task it is to become: "Milk tomorrow
// at 5pm #Groceries" is a task called Milk, due tomorrow at five, in
// Groceries. The words are found by upstream's parser, part by part, in
// the order upstream's own quick add asks them in. It is put together
// here and not there, because each part can be left as plain words: one
// that the person took back, a list that doesn't exist.
//
// Upstream's words for repeating ("every week") are left for the repeat
// rules: here they stay in the title.

/**
 * A day, and a time on it when one was said: minutes after midnight. Both
 * are as they would be written down, wherever they are meant. "In two
 * hours" is not that: it is a moment (`instant`), the same everywhere,
 * and its day and time are whatever the clocks show then where it is read.
 */
export interface ReadDue {
	day: Day
	minutes: number | null
	instant: Date | null
}

export interface Read {
	title: string
	due: ReadDue | null
	/** The list's name, as it was typed. */
	list: string | null
	/** As the server counts it: 0 (none), then 2 (medium) to 4 (urgent). */
	priority: number | null
	labels: string[]
	people: string[]
}

/** The parts that were found and taken back: they stay words of the title. */
export interface Skipped {
	due: boolean
	list: boolean
	priority: boolean
	labels: readonly string[]
	people: readonly string[]
}

export const NOTHING_SKIPPED: Skipped = {due: false, list: false, priority: false, labels: [], people: []}

/** What there is to point at: a list or a person that isn't there stays words. */
export interface Known {
	list: (name: string) => boolean
	person: (name: string) => boolean
}

export function sameName(a: string, b: string): boolean {
	return a.toLowerCase() === b.toLowerCase()
}

// Upstream's parser gives a date and doesn't say whether a time was meant.
// These are its three ways to say one: "at 5pm", "tonight", "in 2 hours".
const AT = / (at|@) [0-9]/gi
const TONIGHT = /(^| )tonight(?![a-z0-9_])/gi
const FROM_NOW = /(^| )in \S+ (minutes?|hours?)(?=$| )/gi

const times = (said: RegExp, text: string) => text.match(said)?.length ?? 0

const two = (number: number) => String(number).padStart(2, '0')

function dueFrom(text: string, now: Date): {due: ReadDue, rest: string} | null {
	// A copy: upstream's parser changes the date it is given.
	const {date, newText} = parseDate(text, new Date(now))
	if (date === null || Number.isNaN(date.getTime())) {
		return null
	}
	// The parser counts in this device's clock. What it found is read as it
	// would be written down: a day and a time, wherever they are meant.
	// A way to say a time counts when the parser took it out of the line: in
	// "Practice in 5 minutes tomorrow" it reads "tomorrow" and leaves the
	// rest. Counted, because a line can say it twice and the parser takes one.
	const took = (said: RegExp) => times(said, text) > times(said, newText)
	const clock = took(AT) || took(TONIGHT)
	// So long from now, and no time of day said besides: a moment.
	const fromNow = !clock && took(FROM_NOW)
	return {
		due: {
			day: `${date.getFullYear()}-${two(date.getMonth() + 1)}-${two(date.getDate())}`,
			minutes: clock || fromNow ? date.getHours() * 60 + date.getMinutes() : null,
			instant: fromNow ? date : null,
		},
		rest: newText,
	}
}

const NOTHING: Omit<Read, 'title'> = {due: null, list: null, priority: null, labels: [], people: []}

/** The level a number after "!" says: one of 1 to 4, written as that and nothing more. */
function levelSaid(written: string): Level | null {
	return /^[1-4]$/.test(written) ? Number(written) as Level : null
}

/** Whether a line is in quotes: then it is a title and nothing else. */
function quoted(whole: string): boolean {
	return whole.length >= 2 && ['"', '\''].some(quote => whole.startsWith(quote) && whole.endsWith(quote))
}

const kept = (names: readonly string[]) => (name: string) => !names.some(each => sameName(each, name))
// Upstream's parser takes "Errands" and "errands" for two: here they are one, the first.
const once = (name: string, index: number, all: string[]) => all.findIndex(each => sameName(each, name)) === index

/** The first two parts of a line: its labels, and the list it names. */
function labelsAndList(whole: string, style: Style, knownList: Known['list'], skipped: Skipped) {
	const prefixes = prefixesOf(style)!
	const labels = getItemsFromPrefix(whole, prefixes.label).filter(kept(skipped.labels)).filter(once)
	// Every spelling of a label is taken out of the title: upstream's cleanup doesn't mind case.
	let text = cleanupItemText(whole, labels, prefixes.label)
	const named = getItemsFromPrefix(text, prefixes.project)[0]
	const list = named !== undefined && !skipped.list && knownList(named) ? named : null
	if (list !== null) {
		text = cleanupItemText(text, [list], prefixes.project)
	}
	return {prefixes, labels, list, text}
}

/**
 * The list a line names, and nothing else of it: for what has to be known
 * before the rest can be read (who the list's tasks can be given to).
 */
export function listOf(line: string, style: Style, knownList: Known['list'], skipped: Skipped = NOTHING_SKIPPED): string | null {
	const whole = line.trim()
	return quoted(whole) ? null : labelsAndList(whole, style, knownList, skipped).list
}

/**
 * Reads a line. `now` is the moment "today" and "in two hours" count
 * from, by this device's clock.
 */
export function read(line: string, style: Style, known: Known, skipped: Skipped = NOTHING_SKIPPED, now: Date = new Date()): Read {
	const whole = line.trim()
	if (quoted(whole)) {
		return {...NOTHING, title: whole.slice(1, -1)}
	}
	const {prefixes, labels, list, text: afterList} = labelsAndList(whole, style, known.list, skipped)
	let text = afterList

	// "!1" to "!4" are P1 to P4, the way a priority is shown everywhere
	// else here, and not the server's numbers, which count the other way.
	// Any other number is no level, and stays as words: the first that is one counts.
	const level = skipped.priority ? null : getItemsFromPrefix(text, prefixes.priority).map(levelSaid).find(each => each !== null) ?? null
	const priority = level === null ? null : priorityOf(level)
	if (level !== null) {
		text = cleanupItemText(text, [String(level)], prefixes.priority)
	}

	const people = getItemsFromPrefix(text, prefixes.assignee).filter(kept(skipped.people)).filter(known.person).filter(once)
	text = cleanupItemText(text, people, prefixes.assignee)

	const dated = skipped.due ? null : dueFrom(text, now)
	if (dated !== null) {
		text = dated.rest
	}

	// Upstream's parser leaves the spaces around what it takes out.
	const title = text.replace(/\s+/g, ' ').trim()
	// Nothing left to call it: the line is its own title, with nothing read from it.
	return title === '' ? {...NOTHING, title: whole} : {title, due: dated?.due ?? null, list, priority, labels, people}
}
