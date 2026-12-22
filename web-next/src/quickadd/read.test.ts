import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {presetsFor, rruleOf, sameRule} from '@/tasks/repeat'
import {type Known, listOf, NOTHING_SKIPPED, read, type Skipped} from './read'

// A Friday, a little after noon.
const NOW = new Date(2026, 11, 18, 12, 10)

const known: Known = {
	list: name => ['house', 'work', 'my list'].includes(name.toLowerCase()),
	person: name => name.toLowerCase() === 'sam',
}
const skip = (some: Partial<Skipped>): Skipped => ({...NOTHING_SKIPPED, ...some})
const due = (line: string) => read(line, 'todoist', known, NOTHING_SKIPPED, {now: NOW})

// Upstream's parser asks the clock itself for "today".
beforeEach(() => vi.useFakeTimers({toFake: ['Date'], now: NOW}))
afterEach(() => vi.useRealTimers())

describe('reading a line', () => {
	it('reads the guide\'s example in both sets of shortcuts', () => {
		const expected = {title: 'Pick up the dry cleaning', due: {day: '2026-12-19', minutes: 17 * 60, instant: null}, list: 'House', priority: 3, labels: ['errands'], people: [], repeat: null}
		expect(read('Pick up the dry cleaning tomorrow at 5pm *errands +House !2', 'vikunja', known, NOTHING_SKIPPED, {now: NOW})).toEqual(expected)
		expect(read('Pick up the dry cleaning tomorrow at 5pm @errands #House !2', 'todoist', known, NOTHING_SKIPPED, {now: NOW})).toEqual(expected)
	})

	it.each([
		['today', '2026-12-18'],
		['tomorrow', '2026-12-19'],
		['next week', '2026-12-25'],
		['this weekend', '2026-12-19'],
		['end of month', '2026-12-31'],
		['monday', '2026-12-21'],
		['next friday', '2026-12-18'],
		['in 3 days', '2026-12-21'],
		['in 2 weeks', '2027-01-01'],
		['jan 17', '2027-01-17'],
		['17/01', '2027-01-17'],
		['2027-01-17', '2027-01-17'],
	])('reads "%s" as a day without a time', (words, day) => {
		expect(due(`Call the plumber ${words}`)).toMatchObject({title: 'Call the plumber', due: {day, minutes: null}})
	})

	it.each([
		['tomorrow at 5pm', '2026-12-19', 17 * 60],
		['tomorrow at 17:00', '2026-12-19', 17 * 60],
		['jan 17 at 9:30', '2027-01-17', 9 * 60 + 30],
		['monday at 12am', '2026-12-21', 0],
		['at 5pm', '2026-12-18', 17 * 60],
		['tonight', '2026-12-18', 21 * 60],
	])('reads "%s" as a day with a time', (words, day, minutes) => {
		expect(due(`Call the plumber ${words}`)).toMatchObject({title: 'Call the plumber', due: {day, minutes}})
	})

	it('reads "in two hours" as a moment, the same wherever it is read', () => {
		expect(due('Call the plumber in 2 hours').due).toEqual({day: '2026-12-18', minutes: 14 * 60 + 10, instant: new Date(2026, 11, 18, 14, 10)})
		expect(due('Call the plumber in 30 minutes').due?.instant).toEqual(new Date(2026, 11, 18, 12, 40))
		// So many days from now is a day, and a time of day that is said is that time.
		expect(due('Call the plumber in 3 days').due?.instant).toBeNull()
		expect(due('Call the plumber in 2 hours at 5pm').due).toMatchObject({minutes: 17 * 60, instant: null})
	})

	it('takes a time only from the words the parser read, not from the ones it left', () => {
		expect(due('Practice speech in 5 minutes tomorrow')).toMatchObject({title: 'Practice speech in 5 minutes', due: {day: '2026-12-19', minutes: null, instant: null}})
		expect(due('Call today about tonight')).toMatchObject({title: 'Call about tonight', due: {day: '2026-12-18', minutes: null, instant: null}})
		// Said twice: the parser takes the first, and that is a time.
		expect(due('Ask sam @ 4 desks tomorrow at 5pm')).toMatchObject({title: 'Ask sam desks at 5pm', due: {day: '2026-12-19', minutes: 4 * 60}})
	})

	it('takes a label or a person written twice, in whatever case, for one', () => {
		expect(read('Plan @Errands @errands @ERRANDS +sam +Sam', 'todoist', known)).toEqual({title: 'Plan', due: null, list: null, priority: null, labels: ['Errands'], people: ['sam'], repeat: null})
	})

	it('reads lists, labels, people and priority in each set of shortcuts', () => {
		expect(read('Plan *a *b +Work @sam !1', 'vikunja', known)).toEqual({title: 'Plan', due: null, list: 'Work', priority: 4, labels: ['a', 'b'], people: ['sam'], repeat: null})
		expect(read('Plan @a @b #Work +sam !1', 'todoist', known)).toEqual({title: 'Plan', due: null, list: 'Work', priority: 4, labels: ['a', 'b'], people: ['sam'], repeat: null})
		expect(read('Plan #"My list" @\'two words\'', 'todoist', known)).toMatchObject({title: 'Plan', list: 'My list', labels: ['two words']})
	})

	it('finds the list alone the way the whole reading does', () => {
		expect(listOf('Plan @a tomorrow #Work +sam', 'todoist', known.list)).toBe('Work')
		expect(listOf('Plan #nowhere', 'todoist', known.list)).toBeNull()
		expect(listOf('"Plan #Work"', 'todoist', known.list)).toBeNull()
		expect(listOf('Plan #Work', 'todoist', known.list, skip({list: true}))).toBeNull()
		// A label's sign comes first: this is a label, as it is for the whole reading.
		expect(listOf('Plan @#Work', 'todoist', known.list)).toBe(read('Plan @#Work', 'todoist', known).list)
	})

	it('leaves a list or a person that isn\'t there as words', () => {
		expect(read('Issue #42 for +robin', 'todoist', known)).toEqual({title: 'Issue #42 for +robin', due: null, list: null, priority: null, labels: [], people: [], repeat: null})
	})

	it('leaves what was taken back as words, and still reads the rest', () => {
		const line = 'Read Tomorrow never dies tomorrow @film @later #Work +sam !2'
		expect(read(line, 'todoist', known, skip({due: true}), {now: NOW})).toMatchObject({title: 'Read Tomorrow never dies tomorrow', due: null, list: 'Work'})
		expect(read(line, 'todoist', known, skip({labels: ['FILM']}), {now: NOW})).toMatchObject({title: 'Read never dies @film', labels: ['later']})
		expect(read(line, 'todoist', known, skip({list: true, priority: true, people: ['sam']}), {now: NOW})).toMatchObject({title: 'Read never dies #Work +sam !2', list: null, priority: null, people: [], repeat: null})
	})

	it('reads nothing from a line in quotes, or one that would have no title left', () => {
		expect(read('"Buy milk tomorrow #Work"', 'todoist', known)).toEqual({title: 'Buy milk tomorrow #Work', due: null, list: null, priority: null, labels: [], people: [], repeat: null})
		expect(read(' tomorrow #Work ', 'todoist', known)).toEqual({title: 'tomorrow #Work', due: null, list: null, priority: null, labels: [], people: [], repeat: null})
	})

	it('reads "!1" to "!4" as P1 to P4, and leaves any other number as words', () => {
		const said = (line: string) => [read(line, 'todoist', known).title, read(line, 'todoist', known).priority]
		expect(said('Plan !1')).toEqual(['Plan', 4])
		expect(said('Plan !2')).toEqual(['Plan', 3])
		expect(said('Plan !3')).toEqual(['Plan', 2])
		// P4 is no priority: it is read, and says none.
		expect(said('Plan !4')).toEqual(['Plan', 0])
		expect(said('Plan !5')).toEqual(['Plan !5', null])
		expect(said('Plan !0')).toEqual(['Plan !0', null])
		// A number that is no level doesn't keep the next one from being read.
		expect(said('Plan !5 !2')).toEqual(['Plan !5', 3])
	})

	it('leaves "!0" in the title', () => {
		expect(due('Water the plants !0')).toEqual({title: 'Water the plants !0', due: null, list: null, priority: null, labels: [], people: [], repeat: null})
	})

	it('reads a repeat, due on its first day from today', () => {
		const said = (line: string) => {
			const found = due(line)
			return [found.title, found.due?.day, found.due?.minutes, found.repeat && rruleOf(found.repeat)]
		}
		// Today is Friday 18 December: the next 17th is in January.
		expect(said('Pay rent every 17th')).toEqual(['Pay rent', '2027-01-17', null, 'FREQ=MONTHLY;BYMONTHDAY=17'])
		expect(said('Pay rent every 18')).toEqual(['Pay rent', '2026-12-18', null, 'FREQ=MONTHLY;BYMONTHDAY=18'])
		expect(said('Bins every Monday and thu')).toEqual(['Bins', '2026-12-21', null, 'FREQ=WEEKLY;BYDAY=MO,TH'])
		expect(said('Standup every weekday at 9am')).toEqual(['Standup', '2026-12-18', 9 * 60, 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR'])
		expect(said('Water the plants every other week')).toEqual(['Water the plants', '2026-12-18', null, 'FREQ=WEEKLY;INTERVAL=2;BYDAY=FR'])
		expect(said('Stretch daily')).toEqual(['Stretch', '2026-12-18', null, 'FREQ=DAILY'])
		expect(said('Review every 3 months starting 5 jan')).toEqual(['Review', '2027-01-05', null, 'FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=5'])
		expect(said('Book club every last Thursday')).toEqual(['Book club', '2026-12-31', null, 'FREQ=MONTHLY;BYDAY=-1TH'])
		expect(said('Close the books every last day')).toEqual(['Close the books', '2026-12-31', null, 'FREQ=MONTHLY;BYMONTHDAY=-1'])
		expect(said('Card for Sam every 3 March')).toEqual(['Card for Sam', '2027-03-03', null, 'FREQ=YEARLY;BYMONTH=3;BYMONTHDAY=3'])
		expect(said('Leap day every feb 29')).toEqual(['Leap day', '2028-02-29', null, 'FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29'])
		// The day said is where it counts from: the first Monday from 1 January.
		expect(said('Bins every monday starting jan 1')).toEqual(['Bins', '2027-01-04', null, 'FREQ=WEEKLY;BYDAY=MO'])
	})

	it('names the day of a repeat that says none, as the task\'s panel does', () => {
		const preset = (id: string) => presetsFor('2026-12-18').find(each => each.id === id)!.rule
		expect(sameRule(due('Bins every week').repeat, preset('weekly'))).toBe(true)
		expect(sameRule(due('Bins weekly').repeat, preset('weekly'))).toBe(true)
		expect(sameRule(due('Rent every month').repeat, preset('monthly-date'))).toBe(true)
		expect(sameRule(due('Card every year').repeat, preset('yearly'))).toBe(true)
		expect(sameRule(due('Stretch every day').repeat, preset('daily'))).toBe(true)
		// On the last day of a month: the last day of each, not the 31st.
		expect(rruleOf(due('Close the books every month starting dec 31').repeat!)).toBe('FREQ=MONTHLY;BYMONTHDAY=-1')
	})

	it('reads a number as a date of the month only where it ends the repeat', () => {
		expect(due('Feed the cat every 2 or 3 days')).toMatchObject({title: 'Feed the cat every 2 or 3 days', repeat: null})
		expect(due('Call every 3 nights')).toMatchObject({title: 'Call every 3 nights', repeat: null})
		expect(due('Pay rent every 17 at 9am')).toMatchObject({title: 'Pay rent', due: {day: '2027-01-17', minutes: 9 * 60}, repeat: {inMonth: {kind: 'date', date: 17}}})
		expect(due('Pay rent every 1st')).toMatchObject({title: 'Pay rent', due: {day: '2027-01-01'}})
	})

	it('counts a repeat without a day from the day it is given', () => {
		const from = (line: string) => read(line, 'todoist', known, NOTHING_SKIPPED, {now: NOW, from: '2026-12-25'}).due?.day
		expect(from('Bins every week')).toBe('2026-12-25')
		expect(from('Bins every monday')).toBe('2026-12-28')
		// A day the line says counts before it.
		expect(from('Bins every monday tomorrow')).toBe('2026-12-21')
		// A time alone says no day.
		expect(read('Standup every weekday at 9am', 'todoist', known, NOTHING_SKIPPED, {now: NOW, from: '2026-12-25'}).due).toEqual({day: '2026-12-25', minutes: 9 * 60, instant: null})
		expect(from('Standup every monday at 9am')).toBe('2026-12-28')
		expect(from('Standup every monday tomorrow at 9am')).toBe('2026-12-21')
	})

	it('names a repeat by the day a moment is on where the person is', () => {
		// Half past eleven at night on the device; where the person is, it is already Saturday.
		const late = new Date(2026, 11, 18, 23, 30)
		const ahead = (instant: Date) => ({day: instant.getDate() === 19 ? '2026-12-20' : '2026-12-19', minutes: 90})
		const found = read('Check every week in 2 hours', 'todoist', known, NOTHING_SKIPPED, {now: late, from: '2026-12-19', zoned: ahead})
		expect(found.due).toMatchObject({day: '2026-12-20', minutes: 90})
		expect(rruleOf(found.repeat!)).toBe('FREQ=WEEKLY;BYDAY=SU')
	})

	it('leaves words that are no repeat as they are', () => {
		expect(due('Stir every 5 minutes')).toMatchObject({title: 'Stir every 5 minutes', repeat: null})
		expect(due('Party every 31 feb')).toMatchObject({repeat: null})
		expect(due('Thank everyone')).toMatchObject({title: 'Thank everyone', due: null, repeat: null})
		expect(due('Enjoy every sunny day')).toMatchObject({title: 'Enjoy every sunny day', repeat: null})
		// "From" and "starting" are taken only before a day.
		expect(due('Work every monday from home')).toMatchObject({title: 'Work from home', due: {day: '2026-12-21'}})
		expect(due('Yoga every week starting slowly')).toMatchObject({title: 'Yoga starting slowly'})
		// One word is a repeat at the end of the line or before its day or time, and a word of the title anywhere else.
		expect(due('Write the weekly report')).toMatchObject({title: 'Write the weekly report', due: null, repeat: null})
		// A word that only begins like a day or a month is neither.
		expect(due('Send the weekly next steps')).toMatchObject({title: 'Send the weekly next steps', due: null, repeat: null})
		expect(due('Discuss the weekly at risk items')).toMatchObject({title: 'Discuss the weekly at risk items', due: null, repeat: null})
		expect(due('Backup weekly next monday')).toMatchObject({title: 'Backup', due: {day: '2026-12-21'}, repeat: {unit: 'WEEKLY'}})
		// "Each" is a word of the title: only "every" says a repeat.
		expect(due('Plan meals for each day')).toMatchObject({title: 'Plan meals for each day', due: null, repeat: null})
		// Nor is a number a day or a time for being a number.
		expect(due('Prep weekly 1:1 notes')).toMatchObject({title: 'Prep weekly 1:1 notes', due: null, repeat: null})
		expect(due('Send the weekly 2 reports')).toMatchObject({title: 'Send the weekly 2 reports', repeat: null})
		expect(due('Backup weekly at 9:30')).toMatchObject({title: 'Backup', due: {minutes: 9 * 60 + 30}, repeat: {unit: 'WEEKLY'}})
		// What follows is a day or a time when the date's reader takes it for one, and only then.
		expect(due('Prep the weekly May update')).toMatchObject({title: 'Prep the weekly May update', due: null, repeat: null})
		expect(due('Draft the monthly June report')).toMatchObject({title: 'Draft the monthly June report', due: null, repeat: null})
		expect(due('Backup weekly tues')).toMatchObject({title: 'Backup weekly tues', due: null, repeat: null})
		expect(due('Pay every 17 at risk accounts')).toMatchObject({title: 'Pay every 17 at risk accounts', repeat: null})
		expect(due('Work every monday from 9 to 5')).toMatchObject({title: 'Work from 9 to 5'})
		expect(due('Check the weekly monitor')).toMatchObject({title: 'Check the weekly monitor', due: null, repeat: null})
		expect(due('Prepare the weekly decks')).toMatchObject({title: 'Prepare the weekly decks', due: null, repeat: null})
		expect(due('Sail every week from marseille')).toMatchObject({title: 'Sail from marseille'})
		expect(due('Check the monthly budget tomorrow')).toMatchObject({title: 'Check the monthly budget', due: {day: '2026-12-19'}, repeat: null})
		expect(due('Stretch daily at 7am')).toMatchObject({title: 'Stretch', due: {day: '2026-12-18', minutes: 7 * 60}, repeat: {unit: 'DAILY'}})
		expect(due('Backup weekly starting monday')).toMatchObject({title: 'Backup', due: {day: '2026-12-21'}, repeat: {unit: 'WEEKLY'}})
		// A long list of days that ends in none is refused at once, and a line longer than any typed isn't read.
		expect(due(`Bins every ${'tues,'.repeat(60)}`)).toMatchObject({repeat: null})
		expect(due(`Bins every week ${'x'.repeat(1000)}`)).toMatchObject({repeat: null})
		// No month is sure to have a fifth Friday: "Friday" is read as the day, and nothing repeats.
		expect(due('Review every 5th friday')).toMatchObject({title: 'Review every 5th', due: {day: '2026-12-18'}, repeat: null})
	})

	it('reads a repeat that was taken back, or whose date was, as words', () => {
		expect(read('Pay rent every week', 'todoist', known, skip({repeat: true}), {now: NOW})).toMatchObject({title: 'Pay rent every week', due: null, repeat: null})
		expect(read('Pay rent every week', 'todoist', known, skip({due: true}), {now: NOW})).toMatchObject({title: 'Pay rent every week', due: null, repeat: null})
		// "17th" alone would be a date: as words of a repeat taken back it is none.
		expect(read('Pay rent every 17th', 'todoist', known, skip({repeat: true}), {now: NOW})).toMatchObject({title: 'Pay rent every 17th', due: null, repeat: null})
		expect(read('Pay rent every 17th tomorrow', 'todoist', known, skip({repeat: true}), {now: NOW})).toMatchObject({title: 'Pay rent every 17th', due: {day: '2026-12-19'}, repeat: null})
	})

	it('doesn\'t take a number in the title for a date', () => {
		expect(due('Buy 2 apples and the 9/11 report for sam')).toMatchObject({title: 'Buy 2 apples and the 9/11 report for sam', due: null})
	})
})
