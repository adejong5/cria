import {addDays, type Day} from '@/tasks/days'
import {type Rule, ruleWith, type Unit, WEEK, type Weekday, weekdayOf} from '@/tasks/repeat'

// The words of a line that say how the task repeats: "every 17th",
// "every Monday and Thursday", "every other week". They are read here
// and not by upstream's parser, which knows "every 2 weeks" and no day:
// the rules here name days, as the task's panel does.

const DAY = '(?:mon(?:day)?|tue(?:s(?:day)?)?|wed(?:nesday)?|thu(?:r(?:s(?:day)?)?)?|fri(?:day)?|sat(?:urday)?|sun(?:day)?)s?'
const MONTH = '(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)'
const DATE = '([0-9]{1,2})(?:st|nd|rd|th)?'
const NTH = '(first|1st|second|2nd|third|3rd|fourth|4th|last)'
const MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec']
// The most days each month has: February's 29th is in some years.
const MONTH_DAYS = [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]
const UNITS: Record<string, Unit> = {day: 'DAILY', week: 'WEEKLY', month: 'MONTHLY', year: 'YEARLY'}
const WORDS: Record<string, Unit> = {daily: 'DAILY', weekly: 'WEEKLY', monthly: 'MONTHLY', yearly: 'YEARLY', annually: 'YEARLY'}

const dayOf = (word: string) => word.slice(0, 2).toUpperCase() as Weekday
const monthOf = (word: string) => MONTHS.indexOf(word.slice(0, 3).toLowerCase()) + 1
const nthOf = (word: string) => ({fi: 1, '1s': 1, se: 2, '2n': 2, th: 3, '3r': 3, fo: 4, '4t': 4, la: -1})[word.slice(0, 2).toLowerCase()]!

function yearly(month: number, date: number): Rule | null {
	return date >= 1 && date <= MONTH_DAYS[month - 1]! ? ruleWith('YEARLY', {inYear: {month, date}}) : null
}

// Each way to say a repeat, the ones that say more first: "every 3 days"
// is not the 3rd of a month, and "every 3rd Friday" not a Friday a week.
const WAYS: readonly {words: string, rule: (found: string[]) => Rule | null}[] = [
	{
		words: '(other |[0-9]{1,3} )?(day|week|month|year)s?',
		rule: ([count, unit]) => {
			const every = count === undefined ? 1 : /^other /i.test(count) ? 2 : Number(count)
			return every >= 1 ? ruleWith(UNITS[unit!.toLowerCase()]!, {every}) : null
		},
	},
	{words: '(?:weekday|workday)s?', rule: () => ruleWith('WEEKLY', {days: ['MO', 'TU', 'WE', 'TH', 'FR']})},
	{words: `${NTH} (${DAY})`, rule: ([nth, day]) => ruleWith('MONTHLY', {inMonth: {kind: 'weekday', nth: nthOf(nth!), day: dayOf(day!)}})},
	{words: 'last day(?: of the month)?', rule: () => ruleWith('MONTHLY', {inMonth: {kind: 'date', date: -1}})},
	{words: `(${MONTH}) ${DATE}`, rule: ([month, date]) => yearly(monthOf(month!), Number(date))},
	{words: `${DATE} (?:of )?(${MONTH})`, rule: ([date, month]) => yearly(monthOf(month!), Number(date))},
	{
		words: `(other )?(${DAY}(?:(?:, ?| and | & | )${DAY})*)`,
		rule: ([other, days]) => {
			const named = days!.split(/, ?| and | & | /i).map(dayOf)
			return ruleWith('WEEKLY', {every: other ? 2 : 1, days: WEEK.filter(day => named.includes(day))})
		},
	},
	{
		// "Every 5 minutes" is no day of a month: nothing here repeats within a day.
		words: `${DATE}(?! (?:sec|min|hour|hr))`,
		rule: ([date]) => Number(date) >= 1 && Number(date) <= 31 ? ruleWith('MONTHLY', {inMonth: {kind: 'date', date: Number(date)}}) : null,
	},
]

// "Every week starting 5 Jan": the day it starts is the day it is due, and is read as that.
const said = (words: string) => new RegExp(`(^| )(?:every|each) ${words}(?: starting| from)?(?=$| )`, 'i')
const ONE_WORD = /(^| )(daily|weekly|monthly|yearly|annually)(?=$| )/i

/** The repeat a line says, and the line without the words that said it. */
export function repeatFrom(text: string): {rule: Rule, rest: string} | null {
	const without = (found: RegExpExecArray) => text.slice(0, found.index) + text.slice(found.index + found[0].length)
	for (const way of WAYS) {
		const found = said(way.words).exec(text)
		if (found) {
			const rule = way.rule(found.slice(2))
			return rule && {rule, rest: without(found)}
		}
	}
	const word = ONE_WORD.exec(text)
	return word && {rule: ruleWith(WORDS[word[2]!.toLowerCase()]!), rest: without(word)}
}

function parted(day: Day): {month: number, date: number} {
	const [, month, date] = day.split('-').map(Number)
	return {month: month!, date: date!}
}

/** Whether a rule that names its days has a day among them. One that names none has every day. */
function onDay(rule: Rule, day: Day): boolean {
	const {month, date} = parted(day)
	const last = parted(addDays(day, 1)).date === 1
	const dated = (wanted: number) => wanted === -1 ? last : wanted === date
	if (rule.unit === 'WEEKLY') {
		return rule.days.length === 0 || rule.days.includes(weekdayOf(day))
	}
	if (rule.unit === 'MONTHLY' && rule.inMonth?.kind === 'date') {
		return dated(rule.inMonth.date)
	}
	if (rule.unit === 'MONTHLY' && rule.inMonth?.kind === 'weekday') {
		const {nth, day: weekday} = rule.inMonth
		return weekdayOf(day) === weekday && (nth === -1 ? parted(addDays(day, 7)).month !== month : Math.ceil(date / 7) === nth)
	}
	if (rule.unit === 'YEARLY' && rule.inYear) {
		return rule.inYear.month === month && dated(rule.inYear.date)
	}
	return true
}

// 29 February comes round within eight years, also over a century's end.
const FAR = 8 * 366

/**
 * The first day a rule falls on, counted from a day, that day too: a
 * task that repeats on the 17th is first due on the next 17th.
 */
export function firstOn(rule: Rule, from: Day): Day {
	let day = from
	for (let tried = 0; tried < FAR && !onDay(rule, day); tried++) {
		day = addDays(day, 1)
	}
	return onDay(rule, day) ? day : from
}
